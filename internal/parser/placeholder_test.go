package parser

import (
	"reflect"
	"testing"
)

func TestParseDirectory_Estimate(t *testing.T) {
	const variables = `
variable "s" { type = string }
variable "any" {}
variable "n" { type = number }
variable "b" { type = bool }
variable "l" { type = list(string) }
variable "m" { type = map(string) }
variable "o" {
  type = object({ name = string, size = optional(string, "t3.large"), nested = optional(object({ x = string })) })
}
variable "objects" { type = list(object({ name = string, type = optional(string) })) }
variable "tuple" { type = tuple([string, number]) }
`
	tests := []struct {
		name string
		expr string
		want string // empty means undetermined
		from []string
	}{
		{"string in a condition", `var.s == "prod" ? "m5.large" : "t3.micro"`, "t3.micro", []string{`var.s = ""`}},
		{"untyped in a condition", `var.any == "prod" ? "m5.large" : "t3.micro"`, "t3.micro", []string{`var.any = ""`}},
		{"bool in a condition", `var.b ? "m5.large" : "t3.micro"`, "t3.micro", []string{"var.b = false"}},
		{"list search", `contains(var.l, "x") ? "m5.large" : "t3.micro"`, "t3.micro", []string{"var.l = []"}},
		{"lookup by key with a fallback", `lookup({ prod = "m5.large" }, var.s, "t3.micro")`, "t3.micro", []string{`var.s = ""`}},
		{"lookup in an unset map", `lookup(var.m, "web", "t3.micro")`, "t3.micro", []string{"var.m = {}"}},
		{"optional object attribute", `var.o.size`, "t3.large", []string{"var.o = {}"}},
		{"several variables", `var.b && var.s == "x" ? "m5.large" : "t3.micro"`, "t3.micro", []string{"var.b = false", `var.s = ""`}},
		{"data source in the other branch", `var.b ? data.a.b.c : "t3.micro"`, "t3.micro", []string{"var.b = false"}},

		{"the value itself", `var.s`, "", nil},
		{"part of the value", `"m5.${var.s}"`, "", nil},
		{"middle of the value", `"m6${var.s}.large"`, "", nil},
		{"number in the value", `"m5.${var.n}xlarge"`, "", nil},
		{"list element", `var.l[0]`, "", nil},
		{"map element", `var.m.web`, "", nil},
		{"required object attribute", `var.o.name`, "", nil},
		{"tuple element", `var.tuple[0]`, "", nil},
		{"list of objects", `var.objects[0].name`, "", nil},
		{"fallback for an empty value", `var.s != "" ? var.s : "t3.micro"`, "", nil},
		{"map without the empty key", `{ prod = "m5.large" }[var.s]`, "", nil},
		{"transformed value", `upper(var.s)`, "", nil},
		{"data source", `var.b ? "t3.micro" : data.a.b.c`, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := parse(t, map[string]string{
				"main.tf": variables + "locals { type = " + tt.expr + " }\n" + `resource "aws_instance" "a" { instance_type = local.type }`,
			}, Options{})
			instance := config.Resources[0].Instances[0]
			value := instance.Attributes["instance_type"]
			if tt.want == "" {
				if _, ok := value.(Unknown); !ok {
					t.Errorf("instance_type = %#v, want Unknown", value)
				}
			} else if value != tt.want {
				t.Errorf("instance_type = %#v, want %q", value, tt.want)
			}
			if len(instance.Assumptions)+len(tt.from) > 0 && !reflect.DeepEqual(instance.Assumptions, tt.from) {
				t.Errorf("Assumptions = %q, want %q", instance.Assumptions, tt.from)
			}
		})
	}
}

func TestParseDirectory_EstimateKeepsKnownValues(t *testing.T) {
	config := parse(t, map[string]string{"main.tf": `
variable "unset" {}
variable "env" { default = "prod" }
resource "aws_instance" "a" { instance_type = var.env == "prod" ? "m5.large" : var.unset }`}, Options{})
	instance := config.Resources[0].Instances[0]
	if instance.Attributes["instance_type"] != "m5.large" || len(instance.Assumptions) != 0 {
		t.Errorf("got %+v", instance)
	}
}

func TestParseDirectory_EstimateDoesNotChangeInstances(t *testing.T) {
	config := parse(t, map[string]string{
		"main.tf": `
variable "n" { type = number }
variable "enabled" { type = bool }
variable "items" { type = map(string) }
variable "env" {}
resource "aws_instance" "counted" {
  count         = var.n
  instance_type = "t3.micro"
}
resource "aws_instance" "conditional" {
  count         = var.enabled ? 1 : 0
  instance_type = var.env == "prod" ? "m5.large" : "t3.micro"
}
resource "aws_instance" "keyed" {
  for_each      = var.items
  instance_type = each.value
}
resource "aws_instance" "output" {
  instance_type = var.env == "prod" ? "m5.large" : module.m[0].type
}
module "m" {
  count  = 1
  source = "./m"
  env    = var.env
}
module "optional" {
  count  = var.enabled ? 1 : 0
  source = "./m"
  env    = "prod"
}`,
		"m/main.tf": `
variable "env" {}
resource "aws_instance" "x" { instance_type = var.env == "prod" ? "r5.large" : "t3.small" }
output "type" { value = var.env == "prod" ? "r5.large" : "t3.small" }`,
	}, Options{})

	got := instanceTypes(config)
	if _, ok := got["aws_instance.keyed"].(Unknown); !ok {
		t.Errorf("each.value of an unset for_each = %#v, want Unknown", got["aws_instance.keyed"])
	}
	delete(got, "aws_instance.keyed")
	want := map[string]any{
		"aws_instance.counted":           "t3.micro",
		"aws_instance.conditional":       "t3.micro",
		"aws_instance.output":            "t3.small",
		"module.m[0].aws_instance.x":     "t3.small",
		"module.optional.aws_instance.x": "r5.large",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(config.Warnings) != 0 {
		t.Errorf("unexpected warnings: %q", config.Warnings)
	}
}

func TestParseDirectory_EstimateBlocks(t *testing.T) {
	config := parse(t, map[string]string{"main.tf": `
variable "arm" { type = bool }
variable "arch" { type = string }
resource "aws_ecs_task_definition" "a" {
  runtime_platform { cpu_architecture = var.arm ? "ARM64" : "X86_64" }
}
resource "aws_lambda_function" "null" { architectures = var.arm ? ["arm64"] : null }
resource "aws_lambda_function" "direct" { architectures = [var.arch] }`}, Options{})

	assumptions := map[string][]string{}
	for _, resource := range config.Resources {
		assumptions[resource.Name] = resource.Instances[0].Assumptions
	}
	arm := []string{"var.arm = false"}
	if !reflect.DeepEqual(assumptions["a"], arm) || !reflect.DeepEqual(assumptions["null"], arm) || len(assumptions["direct"]) != 0 {
		t.Errorf("Assumptions = %q", assumptions)
	}
	got := flatten(config)
	if _, ok := got["aws_lambda_function.direct"]["architectures"].([]any)[0].(Unknown); !ok {
		t.Errorf("architectures = %#v, want an Unknown element", got["aws_lambda_function.direct"])
	}
	if _, ok := got["aws_lambda_function.null"]["architectures"]; ok {
		t.Errorf("architectures should be unset: %#v", got["aws_lambda_function.null"])
	}
}
