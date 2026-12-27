package parser

import (
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"
)

// fillMode selects what stands in for variables that have no value.
type fillMode int

const (
	fillNone fillMode = iota
	fillEmpty
	// fillProbe differs from fillEmpty in everything but booleans, so comparing
	// the two reveals whether a placeholder ended up in the evaluated value.
	fillProbe
)

const probe = "zz-tf-arm-placeholder"

type memoKey struct {
	ref  string
	fill fillMode
}

// withFill switches the fill mode and returns a function that restores it.
func (e *evaluator) withFill(fill fillMode) func() {
	previous := e.fill
	e.fill = fill
	return func() { e.fill = previous }
}

// estimate evaluates an expression that is undetermined because of the given
// causes, using placeholders for variables without a value. It fails when the
// value itself depends on a placeholder, as in "m5.${var.size}".
func (s *scope) estimate(expr hcl.Expression, causes []string) (value cty.Value, assumptions []string, ok bool) {
	e := s.mod.eval
	for _, cause := range causes {
		if assumption, unset := e.unset[cause]; unset && !slices.Contains(assumptions, assumption) {
			assumptions = append(assumptions, assumption)
		}
	}
	if len(assumptions) == 0 {
		return cty.NilVal, nil, false
	}

	defer e.withFill(fillEmpty)()
	value = s.evaluate(expr).value
	e.fill = fillProbe
	if !value.IsWhollyKnown() || !value.RawEquals(s.evaluate(expr).value) {
		return cty.NilVal, nil, false
	}
	return value, assumptions, true
}

func placeholder(ty cty.Type, fill fillMode) cty.Value {
	probing := fill == fillProbe
	switch {
	case ty == cty.Bool:
		return cty.False
	case ty == cty.Number:
		if probing {
			return cty.NumberIntVal(987654321)
		}
		return cty.Zero
	case ty.IsListType() || ty.IsSetType():
		if probing {
			return cty.TupleVal([]cty.Value{placeholder(ty.ElementType(), fill)})
		}
		return cty.EmptyTupleVal
	case ty.IsMapType():
		if probing {
			return cty.ObjectVal(map[string]cty.Value{probe: placeholder(ty.ElementType(), fill)})
		}
		return cty.EmptyObjectVal
	case ty.IsTupleType():
		var elements []cty.Value
		for _, elementType := range ty.TupleElementTypes() {
			elements = append(elements, placeholder(elementType, fill))
		}
		return cty.TupleVal(elements)
	case ty.IsObjectType():
		attrs := map[string]cty.Value{}
		for name, attrType := range ty.AttributeTypes() {
			if !ty.AttributeOptional(name) {
				attrs[name] = placeholder(attrType, fill)
			}
		}
		return cty.ObjectVal(attrs)
	}
	if probing {
		return cty.StringVal(probe)
	}
	return cty.StringVal("")
}

func placeholderText(ty cty.Type) string {
	switch {
	case ty == cty.Bool:
		return "false"
	case ty == cty.Number:
		return "0"
	case ty.IsListType() || ty.IsSetType() || ty.IsTupleType():
		return "[]"
	case ty.IsMapType() || ty.IsObjectType():
		return "{}"
	}
	return `""`
}
