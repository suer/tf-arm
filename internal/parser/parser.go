// Package parser reads Terraform configuration and evaluates, without running
// Terraform, the resource attributes that the analyzers need.
package parser

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/dynblock"
	"github.com/hashicorp/hcl/v2/hcldec"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

type Options struct {
	// Attributes lists the attribute paths to evaluate for each resource type,
	// such as "instance_type" or "cluster_config.instance_type".
	Attributes map[string][]string
	VarFiles   []string
	Vars       []string
}

type Configuration struct {
	Resources []TerraformResource
	// Warnings describes parts of the configuration that were left out.
	Warnings []string
}

// ParseDirectory evaluates the root module in dir and the modules it calls.
func ParseDirectory(dir string, opts Options) (*Configuration, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory; specify a directory that contains Terraform configuration files", dir)
	}

	eval := &evaluator{loader: newConfigLoader(), rootDir: filepath.Clean(dir), unset: map[string]string{}}
	eval.functions = functions(eval.rootDir)
	eval.dataDir = filepath.Join(eval.rootDir, ".terraform")
	if dataDir := os.Getenv("TF_DATA_DIR"); dataDir != "" {
		eval.dataDir = resolvePath(eval.rootDir, dataDir)
	}

	config, err := eval.loader.loadDir(eval.rootDir)
	if err != nil {
		return nil, err
	}
	if eval.inputs, err = eval.loadInputs(config, opts); err != nil {
		return nil, err
	}
	if eval.installed, err = installedModules(eval.rootDir, eval.dataDir); err != nil {
		return nil, err
	}

	result := &Configuration{}
	eval.newModule(config, eval.rootDir).collect(result, opts.Attributes)
	if len(eval.errs) > 0 {
		return nil, errors.Join(eval.errs...)
	}
	result.Warnings = eval.warnings
	return result, nil
}

func (m *module) collect(result *Configuration, attributes map[string][]string) {
	for _, b := range sortedBlocks(m.config.resources) {
		resource := TerraformResource{
			Type:     b.labels[0],
			Name:     b.labels[1],
			Module:   m.address,
			Location: formatRange(b.rng),
		}
		if paths, ok := attributes[resource.Type]; ok {
			schema := newAttributeSchema(paths)
			expanded := (&scope{mod: m}).expand(b)
			if len(expanded.instances) == 0 {
				m.eval.warn("%s was not analyzed: it has no instances", resource.GetFullAddress())
				continue
			}
			for _, instance := range expanded.instances {
				attributes, assumptions := instance.scope.extract(b.bodies, schema)
				resource.Instances = append(resource.Instances, ResourceInstance{
					Key:         instance.suffix,
					Attributes:  attributes,
					Assumptions: assumptions,
				})
			}
		}
		result.Resources = append(result.Resources, resource)
	}

	for _, call := range sortedBlocks(m.config.modules) {
		expanded := m.expandCall(call)
		if len(expanded.instances) == 0 {
			m.eval.warn("%s was not analyzed: it has no instances", joinAddress(m.address, "module."+call.labels[0]))
		}
		for _, instance := range expanded.instances {
			if instance.mod != nil {
				instance.mod.collect(result, attributes)
			}
		}
	}
}

func sortedBlocks(blocks map[string]*block) []*block {
	sorted := make([]*block, 0, len(blocks))
	for _, b := range blocks {
		sorted = append(sorted, b)
	}
	slices.SortFunc(sorted, func(a, b *block) int {
		return cmp.Or(strings.Compare(a.rng.Filename, b.rng.Filename), cmp.Compare(a.rng.Start.Byte, b.rng.Start.Byte))
	})
	return sorted
}

type attributeSchema struct {
	attributes []string
	blocks     map[string]*attributeSchema
}

func newAttributeSchema(paths []string) *attributeSchema {
	schema := &attributeSchema{blocks: map[string]*attributeSchema{}}
	for _, path := range paths {
		node := schema
		steps := strings.Split(path, ".")
		for _, step := range steps[:len(steps)-1] {
			if node.blocks[step] == nil {
				node.blocks[step] = &attributeSchema{blocks: map[string]*attributeSchema{}}
			}
			node = node.blocks[step]
		}
		node.attributes = append(node.attributes, steps[len(steps)-1])
	}
	return schema
}

func (s *attributeSchema) body() *hcl.BodySchema {
	schema := &hcl.BodySchema{}
	for _, name := range s.attributes {
		schema.Attributes = append(schema.Attributes, hcl.AttributeSchema{Name: name})
	}
	for blockType := range s.blocks {
		schema.Blocks = append(schema.Blocks, hcl.BlockHeaderSchema{Type: blockType})
	}
	return schema
}

func (s *scope) extract(bodies []hcl.Body, schema *attributeSchema) (attributes map[string]any, assumptions []string) {
	attributes = map[string]any{}
	assumed := map[string][]string{}
	for _, body := range bodies {
		ctx, causes := s.context(forEachTraversals(dynblock.WalkExpandVariables(body), schema))
		values, bodyAssumed := s.extractBody(dynblock.Expand(body, ctx), schema, causes)
		for name, value := range values {
			attributes[name] = value
			delete(assumed, name)
		}
		maps.Copy(assumed, bodyAssumed)
	}
	for _, more := range assumed {
		assumptions = append(assumptions, more...)
	}
	slices.Sort(assumptions)
	return attributes, slices.Compact(assumptions)
}

func forEachTraversals(node dynblock.WalkVariablesNode, schema *attributeSchema) []hcl.Traversal {
	traversals, children := node.Visit(schema.body())
	for _, child := range children {
		if childSchema, ok := schema.blocks[child.BlockTypeName]; ok {
			traversals = append(traversals, forEachTraversals(child.Node, childSchema)...)
		}
	}
	return traversals
}

// extractBody also returns, for each attribute and block type, the assumptions
// that its value is based on.
func (s *scope) extractBody(body hcl.Body, schema *attributeSchema, dynamicCauses []string) (attributes map[string]any, assumed map[string][]string) {
	attributes = map[string]any{}
	assumed = map[string][]string{}
	content, _, diags := body.PartialContent(schema.body())
	if diags.HasErrors() {
		unknown := Unknown{Expr: diagsText(diags), Causes: dynamicCauses}
		for _, name := range schema.attributes {
			attributes[name] = unknown
		}
		for blockType := range schema.blocks {
			attributes[blockType] = unknown
		}
	}

	for name, attr := range content.Attributes {
		r := s.evaluate(attr.Expr)
		causes := r.causes
		if unknownBody, ok := body.(hcldec.UnknownBody); ok && unknownBody.Unknown() {
			causes = dynamicCauses
		} else if value, assumptions, ok := s.estimate(attr.Expr, causes); ok {
			r.value = value
			assumed[name] = assumptions
		}
		unknown := Unknown{Expr: s.mod.eval.loader.source(attr.Expr.Range()), Causes: causes}
		if value := toGo(r.value, unknown); value != nil {
			attributes[name] = value
		}
	}

	blocks := map[string][]any{}
	for _, b := range content.Blocks {
		values, blockAssumed := s.extractBody(b.Body, schema.blocks[b.Type], dynamicCauses)
		blocks[b.Type] = append(blocks[b.Type], values)
		for _, assumptions := range blockAssumed {
			assumed[b.Type] = append(assumed[b.Type], assumptions...)
		}
	}
	for blockType, values := range blocks {
		attributes[blockType] = values
	}
	return attributes, assumed
}

func toGo(value cty.Value, unknown Unknown) any {
	value, _ = value.Unmark()
	if !value.IsKnown() {
		return unknown
	}
	if value.IsNull() {
		return nil
	}

	ty := value.Type()
	switch {
	case ty == cty.Bool:
		return value.True()
	case ty.IsPrimitiveType():
		str, err := convert.Convert(value, cty.String)
		if err != nil {
			return unknown
		}
		return str.AsString()
	case ty.IsMapType() || ty.IsObjectType():
		result := map[string]any{}
		for key, element := range value.AsValueMap() {
			result[key] = toGo(element, unknown)
		}
		return result
	case value.CanIterateElements():
		result := []any{}
		for _, element := range value.AsValueSlice() {
			result = append(result, toGo(element, unknown))
		}
		return result
	}
	return unknown
}
