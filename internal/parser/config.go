package parser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
)

var errNoConfiguration = errors.New("no Terraform configuration files (*.tf, *.tf.json) found")

// block is a configuration block. bodies has more than one element when
// override files are present, and later bodies take precedence.
type block struct {
	labels []string
	bodies []hcl.Body
	rng    hcl.Range
}

// attribute returns the effective definition of an attribute.
func (b *block) attribute(name string) *hcl.Attribute {
	schema := &hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: name}}}
	for _, body := range slices.Backward(b.bodies) {
		content, _, _ := body.PartialContent(schema)
		if content == nil {
			continue
		}
		if attr, ok := content.Attributes[name]; ok {
			return attr
		}
	}
	return nil
}

type moduleConfig struct {
	variables map[string]*block
	outputs   map[string]*block
	modules   map[string]*block
	resources map[string]*block
	locals    map[string]*hcl.Attribute
}

func (c *moduleConfig) blocks(blockType string) map[string]*block {
	switch blockType {
	case "variable":
		return c.variables
	case "output":
		return c.outputs
	case "module":
		return c.modules
	case "resource":
		return c.resources
	}
	return nil
}

var fileSchema = &hcl.BodySchema{
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "variable", LabelNames: []string{"name"}},
		{Type: "output", LabelNames: []string{"name"}},
		{Type: "module", LabelNames: []string{"name"}},
		{Type: "resource", LabelNames: []string{"type", "name"}},
		{Type: "locals"},
	},
}

type configLoader struct {
	hcl   *hclparse.Parser
	cache map[string]*moduleConfig
}

func newConfigLoader() *configLoader {
	return &configLoader{hcl: hclparse.NewParser(), cache: map[string]*moduleConfig{}}
}

func (l *configLoader) parseFile(path string) (*hcl.File, error) {
	var file *hcl.File
	var diags hcl.Diagnostics
	if strings.HasSuffix(path, ".json") {
		file, diags = l.hcl.ParseJSONFile(path)
	} else {
		file, diags = l.hcl.ParseHCLFile(path)
	}
	if diags.HasErrors() {
		return nil, diagsError(diags)
	}
	return file, nil
}

func (l *configLoader) source(rng hcl.Range) string {
	file, ok := l.hcl.Files()[rng.Filename]
	if !ok || !rng.CanSliceBytes(file.Bytes) {
		return ""
	}
	return strings.Join(strings.Fields(string(rng.SliceBytes(file.Bytes))), " ")
}

func (l *configLoader) loadDir(dir string) (*moduleConfig, error) {
	if config, ok := l.cache[dir]; ok {
		return config, nil
	}

	primary, overrides, err := configFiles(dir)
	if err != nil {
		return nil, err
	}

	config := &moduleConfig{
		variables: map[string]*block{},
		outputs:   map[string]*block{},
		modules:   map[string]*block{},
		resources: map[string]*block{},
		locals:    map[string]*hcl.Attribute{},
	}
	for _, path := range primary {
		if err := l.addFile(config, path, false); err != nil {
			return nil, err
		}
	}
	for _, path := range overrides {
		if err := l.addFile(config, path, true); err != nil {
			return nil, err
		}
	}

	l.cache[dir] = config
	return config, nil
}

func (l *configLoader) addFile(config *moduleConfig, path string, override bool) error {
	file, err := l.parseFile(path)
	if err != nil {
		return err
	}
	content, _, diags := file.Body.PartialContent(fileSchema)
	if diags.HasErrors() {
		return diagsError(diags)
	}

	for _, b := range content.Blocks {
		if b.Type == "locals" {
			attrs, diags := b.Body.JustAttributes()
			if diags.HasErrors() {
				return diagsError(diags)
			}
			for name, attr := range attrs {
				if _, exists := config.locals[name]; exists && !override {
					return fmt.Errorf("%s: duplicate local value %q", formatRange(attr.Range), name)
				}
				config.locals[name] = attr
			}
			continue
		}

		blocks := config.blocks(b.Type)
		key := strings.Join(b.Labels, ".")
		existing, exists := blocks[key]
		switch {
		case exists && override:
			existing.bodies = append(existing.bodies, b.Body)
		case exists:
			return fmt.Errorf("%s: duplicate %s %q", formatRange(b.DefRange), b.Type, key)
		default:
			blocks[key] = &block{labels: b.Labels, bodies: []hcl.Body{b.Body}, rng: b.DefRange}
		}
	}
	return nil
}

func configFiles(dir string) (primary, overrides []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		base, ok := strings.CutSuffix(name, ".tf.json")
		if !ok {
			base, ok = strings.CutSuffix(name, ".tf")
		}
		if !ok {
			continue
		}
		path := filepath.Join(dir, name)
		if base == "override" || strings.HasSuffix(base, "_override") {
			overrides = append(overrides, path)
		} else {
			primary = append(primary, path)
		}
	}
	if len(primary)+len(overrides) == 0 {
		return nil, nil, fmt.Errorf("%s: %w", dir, errNoConfiguration)
	}
	return primary, overrides, nil
}

func formatRange(rng hcl.Range) string {
	return fmt.Sprintf("%s:%d", rng.Filename, rng.Start.Line)
}

func diagsError(diags hcl.Diagnostics) error {
	var errs []error
	for _, diag := range diags {
		if diag.Severity == hcl.DiagError {
			errs = append(errs, diag)
		}
	}
	return errors.Join(errs...)
}
