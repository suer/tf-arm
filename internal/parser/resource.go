package parser

import (
	"fmt"
	"strings"
)

type TerraformResource struct {
	Type      string
	Name      string
	Module    string
	Location  string
	Instances []ResourceInstance
}

type ResourceInstance struct {
	// Key is the index part of the address, such as [0] or ["blue"].
	Key        string
	Attributes map[string]any
	// Assumptions lists the placeholders, such as var.env = "", that decided
	// the attributes in place of variables without a value.
	Assumptions []string
}

// GetFullAddress returns the full Terraform address for the resource
func (r *TerraformResource) GetFullAddress() string {
	if r.Module != "" {
		return fmt.Sprintf("%s.%s.%s", r.Module, r.Type, r.Name)
	}
	return fmt.Sprintf("%s.%s", r.Type, r.Name)
}

// Unknown stands in for a value that is written in the configuration but
// cannot be determined without running Terraform.
type Unknown struct {
	Expr   string
	Causes []string
}

func (u Unknown) String() string {
	if len(u.Causes) == 0 {
		return u.Expr
	}
	return fmt.Sprintf("%s (%s)", u.Expr, strings.Join(u.Causes, "; "))
}
