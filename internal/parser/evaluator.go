package parser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

type evaluator struct {
	loader    *configLoader
	rootDir   string
	dataDir   string
	inputs    map[string]cty.Value
	installed map[string]string
	functions map[string]function.Function
	warnings  []string
	errs      []error
	fill      fillMode
	// unset maps the cause reported for each variable without a value to the
	// assumption that an estimate makes about it.
	unset map[string]string
}

// result is an evaluated value. causes explains why the value is not wholly
// known, and is empty when it is.
type result struct {
	value  cty.Value
	causes []string
}

func unknownResult(causes ...string) result {
	return result{value: cty.DynamicVal, causes: causes}
}

type module struct {
	eval       *evaluator
	config     *moduleConfig
	dir        string
	path       string
	address    string
	parent     *module
	call       *block
	callScope  *scope
	results    map[memoKey]result
	evaluating map[memoKey]bool
	calls      map[string]*expansion
}

// scope is where an expression is evaluated: a module, plus the instance of
// the enclosing block when it uses count or for_each.
type scope struct {
	mod    *module
	count  cty.Value
	key    cty.Value
	value  cty.Value
	causes []string
}

type expansionKind int

const (
	single expansionKind = iota
	counted
	forEach
	undetermined
)

type expansion struct {
	kind      expansionKind
	instances []expandedInstance
	causes    []string
}

type expandedInstance struct {
	key    string
	suffix string
	scope  *scope
	mod    *module
}

func (e *evaluator) warn(format string, args ...any) {
	warning := fmt.Sprintf(format, args...)
	if !slices.Contains(e.warnings, warning) {
		e.warnings = append(e.warnings, warning)
	}
}

func (e *evaluator) newModule(config *moduleConfig, dir string) *module {
	return &module{
		eval:       e,
		config:     config,
		dir:        dir,
		results:    map[memoKey]result{},
		evaluating: map[memoKey]bool{},
		calls:      map[string]*expansion{},
	}
}

func (m *module) memoize(ref string, evaluate func() result) result {
	key := memoKey{ref, m.eval.fill}
	if r, ok := m.results[key]; ok {
		return r
	}
	if m.evaluating[key] {
		return unknownResult(ref + " refers to itself")
	}
	m.evaluating[key] = true
	defer delete(m.evaluating, key)
	r := evaluate()
	m.results[key] = r
	return r
}

func (m *module) variable(name string) result {
	ref := "var." + name
	return m.memoize(ref, func() result {
		variable, declared := m.config.variables[name]
		if !declared {
			return unknownResult(ref + " is not declared")
		}

		ty, defaults := variableType(variable)
		r := result{value: cty.NilVal}
		if m.parent == nil {
			if value, ok := m.eval.inputs[name]; ok {
				r.value = value
			}
		} else if attr := m.call.attribute(name); attr != nil {
			r = m.callScope.evaluate(attr.Expr)
		}

		if r.value != cty.NilVal && r.value.IsNull() {
			if nullable := variable.attribute("nullable"); nullable != nil {
				if value, diags := nullable.Expr.Value(nil); !diags.HasErrors() && value.RawEquals(cty.False) {
					r.value = cty.NilVal
				}
			}
		}
		if r.value == cty.NilVal {
			attr := variable.attribute("default")
			switch {
			case attr != nil:
				value, diags := attr.Expr.Value(nil)
				if diags.HasErrors() {
					return unknownResult(diagsText(diags))
				}
				r.value = value
			case m.eval.fill == fillNone:
				cause := ref + " has no value"
				m.eval.unset[cause] = ref + " = " + placeholderText(ty)
				return unknownResult(cause)
			default:
				r.value = placeholder(ty, m.eval.fill)
			}
		}

		value, err := convertInput(r.value, ty, defaults)
		if err != nil {
			return unknownResult(fmt.Sprintf("%s: %v", ref, err))
		}
		r.value = value
		return r
	})
}

func (m *module) local(name string) result {
	ref := "local." + name
	return m.memoize(ref, func() result {
		attr, declared := m.config.locals[name]
		if !declared {
			return unknownResult(ref + " is not declared")
		}
		return (&scope{mod: m}).evaluate(attr.Expr)
	})
}

func (m *module) output(name string) result {
	return m.memoize("output."+name, func() result {
		output, declared := m.config.outputs[name]
		if !declared {
			return unknownResult(fmt.Sprintf("%s has no output %q", m.address, name))
		}
		attr := output.attribute("value")
		if attr == nil {
			return unknownResult(fmt.Sprintf("output %q has no value", name))
		}
		return (&scope{mod: m}).evaluate(attr.Expr)
	})
}

func (s *scope) evaluate(expr hcl.Expression) result {
	ctx, causes := s.context(expr.Variables())
	value, diags := expr.Value(ctx)
	if diags.HasErrors() {
		return unknownResult(append(causes, diagsText(diags))...)
	}
	if value.IsWhollyKnown() {
		return result{value: value}
	}
	return result{value: value, causes: causes}
}

// context resolves only what the traversals refer to, so that unrelated
// values can neither fail nor form a cycle.
func (s *scope) context(traversals []hcl.Traversal) (*hcl.EvalContext, []string) {
	var causes []string
	addCauses := func(more ...string) {
		for _, cause := range more {
			if !slices.Contains(causes, cause) {
				causes = append(causes, cause)
			}
		}
	}

	roots := map[string]map[string]cty.Value{"var": {}, "local": {}, "module": {}}
	moduleOutputs := map[string][]string{}
	variables := map[string]cty.Value{}

	for _, traversal := range traversals {
		root := traversal.RootName()
		name, rest := attributeStep(traversal[1:])

		switch root {
		case "var", "local":
			if name == "" {
				continue
			}
			resolve := s.mod.variable
			if root == "local" {
				resolve = s.mod.local
			}
			r := resolve(name)
			roots[root][name] = r.value
			addCauses(r.causes...)
		case "module":
			if name == "" {
				continue
			}
			if len(rest) > 0 {
				if _, isIndex := rest[0].(hcl.TraverseIndex); isIndex {
					rest = rest[1:]
				}
			}
			if output, _ := attributeStep(rest); output != "" {
				moduleOutputs[name] = append(moduleOutputs[name], output)
			} else if call, ok := s.mod.config.modules[name]; ok {
				moduleOutputs[name] = append(moduleOutputs[name], s.mod.outputNames(call)...)
			} else {
				moduleOutputs[name] = append(moduleOutputs[name], "")
			}
		case "path":
			variables[root] = s.mod.pathValue()
		case "terraform":
			if name, ok := s.mod.eval.workspace(); ok {
				variables[root] = cty.ObjectVal(map[string]cty.Value{"workspace": cty.StringVal(name)})
			} else {
				variables[root] = cty.DynamicVal
				addCauses("terraform.workspace is unknown because no workspace is selected; set TF_WORKSPACE")
			}
		case "each":
			variables[root] = cty.DynamicVal
			if s.key != cty.NilVal {
				variables[root] = cty.ObjectVal(map[string]cty.Value{"key": s.key, "value": s.value})
			}
			addCauses(s.causes...)
		case "count":
			variables[root] = cty.DynamicVal
			if s.count != cty.NilVal {
				variables[root] = cty.ObjectVal(map[string]cty.Value{"index": s.count})
			}
			addCauses(s.causes...)
		default:
			variables[root] = cty.DynamicVal
			addCauses(reference(traversal) + " is only known to Terraform at plan or apply time")
		}
	}

	for name, outputs := range moduleOutputs {
		r := s.mod.moduleValue(name, outputs)
		roots["module"][name] = r.value
		addCauses(r.causes...)
	}
	for root, attrs := range roots {
		variables[root] = cty.ObjectVal(attrs)
	}
	return &hcl.EvalContext{Variables: variables, Functions: s.mod.eval.functions}, causes
}

func (m *module) pathValue() cty.Value {
	path := m.dir
	if rel, err := filepath.Rel(m.eval.rootDir, m.dir); err == nil {
		path = filepath.ToSlash(rel)
	}
	return cty.ObjectVal(map[string]cty.Value{
		"module": cty.StringVal(path),
		"root":   cty.StringVal("."),
		"cwd":    cty.StringVal(filepath.ToSlash(resolvePath(m.eval.rootDir, "."))),
	})
}

func (m *module) outputNames(call *block) []string {
	var names []string
	for _, instance := range m.expandCall(call).instances {
		if instance.mod == nil {
			continue
		}
		for name := range instance.mod.config.outputs {
			names = append(names, name)
		}
		break
	}
	slices.Sort(names)
	return names
}

func (m *module) moduleValue(name string, outputs []string) result {
	call, declared := m.config.modules[name]
	if !declared {
		return unknownResult("module." + name + " is not declared")
	}
	expanded := m.expandCall(call)
	if expanded.kind == undetermined {
		return unknownResult(expanded.causes...)
	}

	var causes []string
	values := make([]cty.Value, len(expanded.instances))
	keyed := map[string]cty.Value{}
	for i, instance := range expanded.instances {
		if instance.mod == nil {
			return unknownResult("module." + name + " is not available locally")
		}
		attrs := map[string]cty.Value{}
		for _, output := range outputs {
			r := instance.mod.output(output)
			attrs[output] = r.value
			causes = append(causes, r.causes...)
		}
		values[i] = cty.ObjectVal(attrs)
		keyed[instance.key] = values[i]
	}

	switch expanded.kind {
	case counted:
		return result{value: cty.TupleVal(values), causes: causes}
	case forEach:
		return result{value: cty.ObjectVal(keyed), causes: causes}
	default:
		return result{value: values[0], causes: causes}
	}
}

// expand evaluates count or for_each. When they cannot be determined, a single
// instance is returned so that the block is still analyzed. Placeholders are
// never used here because they would make up the number of instances.
func (s *scope) expand(b *block) *expansion {
	defer s.mod.eval.withFill(fillNone)()

	if attr := b.attribute("count"); attr != nil {
		r := s.evaluate(attr.Expr)
		var count int
		if err := decodeCount(r.value, &count); err != nil {
			return s.undeterminedExpansion("count", r.causes)
		}
		result := &expansion{kind: counted}
		for i := range count {
			result.instances = append(result.instances, expandedInstance{
				suffix: fmt.Sprintf("[%d]", i),
				scope:  &scope{mod: s.mod, count: cty.NumberIntVal(int64(i))},
			})
		}
		return result
	}

	if attr := b.attribute("for_each"); attr != nil {
		r := s.evaluate(attr.Expr)
		value := r.value
		ty := value.Type()
		iterable := value.IsKnown() && !value.IsNull() && (ty.IsMapType() || ty.IsObjectType() || ty.IsSetType())
		if !iterable || (ty.IsSetType() && !value.IsWhollyKnown()) {
			return s.undeterminedExpansion("for_each", r.causes)
		}
		result := &expansion{kind: forEach}
		for it := value.ElementIterator(); it.Next(); {
			k, v := it.Element()
			if ty.IsSetType() {
				k = v
			}
			if k.IsNull() || k.Type() != cty.String {
				return s.undeterminedExpansion("for_each", r.causes)
			}
			result.instances = append(result.instances, expandedInstance{
				key:    k.AsString(),
				suffix: fmt.Sprintf("[%q]", k.AsString()),
				scope:  &scope{mod: s.mod, key: k, value: v, causes: r.causes},
			})
		}
		return result
	}

	return &expansion{kind: single, instances: []expandedInstance{{scope: &scope{mod: s.mod}}}}
}

func (s *scope) undeterminedExpansion(argument string, causes []string) *expansion {
	if len(causes) == 0 {
		causes = []string{argument + " is not valid"}
	}
	return &expansion{
		kind:      undetermined,
		instances: []expandedInstance{{scope: &scope{mod: s.mod, causes: causes}}},
		causes:    causes,
	}
}

func decodeCount(value cty.Value, count *int) error {
	if !value.IsKnown() || value.IsNull() {
		return errors.New("count is not known")
	}
	number, err := convertInput(value, cty.Number, nil)
	if err != nil {
		return err
	}
	n, accuracy := number.AsBigFloat().Int64()
	if accuracy != 0 || n < 0 {
		return errors.New("count is not a whole number")
	}
	*count = int(n)
	return nil
}

func (m *module) expandCall(call *block) *expansion {
	name := call.labels[0]
	if expanded, ok := m.calls[name]; ok {
		return expanded
	}
	defer m.eval.withFill(fillNone)()
	ref := "module." + name
	key := memoKey{ref, fillNone}
	if m.evaluating[key] {
		return &expansion{kind: undetermined, causes: []string{ref + " refers to itself"}}
	}
	m.evaluating[key] = true
	defer delete(m.evaluating, key)

	expanded := (&scope{mod: m}).expand(call)
	m.calls[name] = expanded
	if len(expanded.instances) == 0 {
		return expanded
	}

	config, dir, reason := m.loadCall(call)
	if config == nil {
		if reason != "" {
			m.eval.warn("%s was not analyzed: %s", joinAddress(m.address, ref), reason)
		}
		return expanded
	}
	for i := range expanded.instances {
		instance := &expanded.instances[i]
		child := m.eval.newModule(config, dir)
		child.path = joinAddress(m.path, name)
		child.address = joinAddress(m.address, ref+instance.suffix)
		child.parent = m
		child.call = call
		child.callScope = instance.scope
		instance.mod = child
	}
	return expanded
}

func (m *module) loadCall(call *block) (config *moduleConfig, dir, reason string) {
	attr := call.attribute("source")
	if attr == nil {
		return nil, "", "source is not set"
	}
	r := (&scope{mod: m}).evaluate(attr.Expr)
	if !r.value.IsKnown() || r.value.IsNull() || r.value.Type() != cty.String {
		return nil, "", "source could not be determined"
	}
	source := r.value.AsString()

	if strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") {
		dir = filepath.Join(m.dir, source)
	} else {
		installed, ok := m.eval.installed[joinAddress(m.path, call.labels[0])]
		if !ok {
			return nil, "", fmt.Sprintf("source %q is not downloaded; run \"terraform get\" first", source)
		}
		dir = installed
	}

	for ancestor := m; ancestor != nil; ancestor = ancestor.parent {
		if ancestor.dir == dir {
			return nil, "", fmt.Sprintf("%s calls itself", dir)
		}
	}

	config, err := m.eval.loader.loadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNoConfiguration) {
		return nil, "", fmt.Sprintf("no Terraform configuration found in %s", dir)
	}
	if err != nil {
		m.eval.errs = append(m.eval.errs, err)
		return nil, "", ""
	}
	return config, dir, ""
}

// installedModules reads where "terraform init" or "terraform get" placed
// remote modules.
func installedModules(rootDir, dataDir string) (map[string]string, error) {
	path := filepath.Join(dataDir, "modules", "modules.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Modules []struct {
			Key string
			Dir string
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	dirs := map[string]string{}
	for _, m := range manifest.Modules {
		dir := m.Dir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(rootDir, dir)
		}
		dirs[m.Key] = dir
	}
	return dirs, nil
}

func joinAddress(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func attributeStep(steps hcl.Traversal) (string, hcl.Traversal) {
	if len(steps) == 0 {
		return "", nil
	}
	switch step := steps[0].(type) {
	case hcl.TraverseAttr:
		return step.Name, steps[1:]
	case hcl.TraverseIndex:
		if step.Key.Type() == cty.String && hclsyntax.ValidIdentifier(step.Key.AsString()) {
			return step.Key.AsString(), steps[1:]
		}
	}
	return "", nil
}

func reference(traversal hcl.Traversal) string {
	parts := []string{traversal.RootName()}
	for _, step := range traversal[1:] {
		if attr, ok := step.(hcl.TraverseAttr); ok {
			parts = append(parts, attr.Name)
		}
	}
	return strings.Join(parts, ".")
}

func diagsText(diags hcl.Diagnostics) string {
	for _, diag := range diags {
		if diag.Severity == hcl.DiagError {
			return strings.Join(strings.Fields(diag.Summary+": "+diag.Detail), " ")
		}
	}
	return ""
}
