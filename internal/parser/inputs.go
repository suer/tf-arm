package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// loadInputs collects root module variables in Terraform's order of
// precedence: environment, terraform.tfvars, *.auto.tfvars, then flags.
func (e *evaluator) loadInputs(config *moduleConfig, opts Options) (map[string]cty.Value, error) {
	inputs := map[string]cty.Value{}

	for name, variable := range config.variables {
		if raw, ok := os.LookupEnv("TF_VAR_" + name); ok {
			value, err := parseRawValue(variable, name, raw)
			if err != nil {
				return nil, fmt.Errorf("TF_VAR_%s: %w", name, err)
			}
			inputs[name] = value
		}
	}

	var files []string
	for _, name := range []string{"terraform.tfvars", "terraform.tfvars.json"} {
		path := filepath.Join(e.rootDir, name)
		if _, err := os.Stat(path); err == nil {
			files = append(files, path)
		}
	}
	entries, err := os.ReadDir(e.rootDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".auto.tfvars") || strings.HasSuffix(name, ".auto.tfvars.json") {
			files = append(files, filepath.Join(e.rootDir, name))
		}
	}
	files = append(files, opts.VarFiles...)

	for _, path := range files {
		file, err := e.loader.parseFile(path)
		if err != nil {
			return nil, err
		}
		attrs, diags := file.Body.JustAttributes()
		if diags.HasErrors() {
			return nil, diagsError(diags)
		}
		for name, attr := range attrs {
			value, diags := attr.Expr.Value(nil)
			if diags.HasErrors() {
				return nil, diagsError(diags)
			}
			inputs[name] = value
		}
	}

	for _, assignment := range opts.Vars {
		name, raw, ok := strings.Cut(assignment, "=")
		if !ok {
			return nil, fmt.Errorf("invalid variable %q: expected name=value", assignment)
		}
		variable, declared := config.variables[name]
		if !declared {
			return nil, fmt.Errorf("variable %q is not declared in %s", name, e.rootDir)
		}
		value, err := parseRawValue(variable, name, raw)
		if err != nil {
			return nil, fmt.Errorf("variable %q: %w", name, err)
		}
		inputs[name] = value
	}

	for name, value := range inputs {
		variable, declared := config.variables[name]
		if !declared {
			continue
		}
		ty, defaults := variableType(variable)
		if _, err := convertInput(value, ty, defaults); err != nil {
			return nil, fmt.Errorf("invalid value for variable %q: %w", name, err)
		}
	}
	return inputs, nil
}

func parseRawValue(variable *block, name, raw string) (cty.Value, error) {
	ty, _ := variableType(variable)
	if ty.IsPrimitiveType() || ty == cty.DynamicPseudoType {
		return cty.StringVal(raw), nil
	}
	expr, diags := hclsyntax.ParseExpression([]byte(raw), "<"+name+">", hcl.InitialPos)
	if diags.HasErrors() {
		return cty.NilVal, diagsError(diags)
	}
	value, diags := expr.Value(nil)
	if diags.HasErrors() {
		return cty.NilVal, diagsError(diags)
	}
	return value, nil
}

func variableType(variable *block) (cty.Type, *typeexpr.Defaults) {
	attr := variable.attribute("type")
	if attr == nil {
		return cty.DynamicPseudoType, nil
	}
	ty, defaults, diags := typeexpr.TypeConstraintWithDefaults(attr.Expr)
	if diags.HasErrors() {
		return cty.DynamicPseudoType, nil
	}
	return ty, defaults
}

func convertInput(value cty.Value, ty cty.Type, defaults *typeexpr.Defaults) (cty.Value, error) {
	if defaults != nil {
		value = defaults.Apply(value)
	}
	return convert.Convert(value, ty)
}

// workspace returns the selected workspace, or false if this working
// directory has never been initialized and so the workspace is not known.
func (e *evaluator) workspace() (string, bool) {
	if name := os.Getenv("TF_WORKSPACE"); name != "" {
		return name, true
	}
	if data, err := os.ReadFile(filepath.Join(e.dataDir, "environment")); err == nil {
		if name := strings.TrimSpace(string(data)); name != "" {
			return name, true
		}
	}
	if _, err := os.Stat(e.dataDir); err == nil {
		return "default", true
	}
	return "", false
}
