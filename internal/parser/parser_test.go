package parser

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var testAttributes = map[string][]string{
	"aws_instance":            {"instance_type"},
	"aws_lambda_function":     {"architectures"},
	"aws_ecs_task_definition": {"runtime_platform.cpu_architecture"},
	"aws_opensearch_domain":   {"cluster_config.instance_type"},
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func parse(t *testing.T, files map[string]string, opts Options) *Configuration {
	t.Helper()
	opts.Attributes = testAttributes
	config, err := ParseDirectory(writeFiles(t, files), opts)
	if err != nil {
		t.Fatalf("ParseDirectory() error = %v", err)
	}
	return config
}

// flatten maps each instance address to its attributes.
func flatten(config *Configuration) map[string]map[string]any {
	result := map[string]map[string]any{}
	for _, resource := range config.Resources {
		for _, instance := range resource.Instances {
			result[resource.GetFullAddress()+instance.Key] = instance.Attributes
		}
	}
	return result
}

func instanceTypes(config *Configuration) map[string]any {
	result := map[string]any{}
	for address, attributes := range flatten(config) {
		result[address] = attributes["instance_type"]
	}
	return result
}

func TestParseDirectory_InstanceType(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		opts  Options
		env   map[string]string
		want  map[string]any
	}{
		{
			name:  "literal",
			files: map[string]string{"main.tf": `resource "aws_instance" "a" { instance_type = "t3.micro" }`},
			want:  map[string]any{"aws_instance.a": "t3.micro"},
		},
		{
			name: "JSON syntax",
			files: map[string]string{
				"main.tf.json": `{"variable":{"size":{"default":"large"}},"resource":{"aws_instance":{"a":{"instance_type":"m5.${var.size}"}}}}`,
			},
			want: map[string]any{"aws_instance.a": "m5.large"},
		},
		{
			name: "locals, functions and conditionals",
			files: map[string]string{
				"main.tf": `
resource "aws_instance" "a" { instance_type = local.type }
resource "aws_instance" "b" { instance_type = lookup(local.types, "missing", "c5.large") }
resource "aws_instance" "c" { instance_type = coalesce("", "r5.large") }
resource "aws_instance" "d" { instance_type = replace("t3-micro", "/-/", ".") }`,
				"locals.tf": `
variable "env" { default = "prod" }
locals {
  types = { prod = "m5.large", dev = "t3.micro" }
  type  = var.env == "prod" ? local.types[var.env] : local.types.dev
}`,
			},
			want: map[string]any{
				"aws_instance.a": "m5.large",
				"aws_instance.b": "c5.large",
				"aws_instance.c": "r5.large",
				"aws_instance.d": "t3.micro",
			},
		},
		{
			name: "file relative to the root module",
			files: map[string]string{
				"config.yaml": "web:\n  type: t3.small\n",
				"main.tf":     `resource "aws_instance" "a" { instance_type = yamldecode(file("${path.module}/config.yaml")).web.type }`,
			},
			want: map[string]any{"aws_instance.a": "t3.small"},
		},
		{
			name: "optional object attributes",
			files: map[string]string{"main.tf": `
variable "config" {
  type    = object({ name = string, type = optional(string, "t3.large") })
  default = { name = "x" }
}
resource "aws_instance" "a" { instance_type = var.config.type }`},
			want: map[string]any{"aws_instance.a": "t3.large"},
		},
		{
			name: "variable precedence",
			files: map[string]string{
				"main.tf": `
variable "a" { default = "default" }
variable "b" { default = "default" }
variable "c" { default = "default" }
variable "d" { default = "default" }
variable "e" { default = "default" }
resource "aws_instance" "x" { instance_type = join(",", [var.a, var.b, var.c, var.d, var.e]) }`,
				"terraform.tfvars": "b = \"tfvars\"\nc = \"tfvars\"\nd = \"tfvars\"\n",
				"x.auto.tfvars":    "c = \"auto\"\nd = \"auto\"\n",
			},
			env:  map[string]string{"TF_VAR_a": "env", "TF_VAR_b": "env"},
			opts: Options{Vars: []string{"d=flag"}},
			want: map[string]any{"aws_instance.x": "env,tfvars,auto,flag,default"},
		},
		{
			name: "complex variable from a flag",
			files: map[string]string{"main.tf": `
variable "types" { type = map(string) }
resource "aws_instance" "a" { instance_type = var.types.web }`},
			opts: Options{Vars: []string{`types={web="t3.nano"}`}},
			want: map[string]any{"aws_instance.a": "t3.nano"},
		},
		{
			name: "count and for_each",
			files: map[string]string{"main.tf": `
locals { types = ["t3.micro", "t4g.micro"] }
resource "aws_instance" "counted" {
  count         = length(local.types)
  instance_type = local.types[count.index]
}
resource "aws_instance" "keyed" {
  for_each      = { web = "m5.large", db = "r5.large" }
  instance_type = each.value
}
resource "aws_instance" "set" {
  for_each      = toset(["c5.large"])
  instance_type = each.key
}`},
			want: map[string]any{
				"aws_instance.counted[0]":      "t3.micro",
				"aws_instance.counted[1]":      "t4g.micro",
				`aws_instance.keyed["web"]`:    "m5.large",
				`aws_instance.keyed["db"]`:     "r5.large",
				`aws_instance.set["c5.large"]`: "c5.large",
			},
		},
		{
			name: "undetermined for_each keeps the resource",
			files: map[string]string{"main.tf": `
resource "aws_instance" "a" {
  for_each      = data.aws_subnets.all.ids
  instance_type = "t3.micro"
}`},
			want: map[string]any{"aws_instance.a": "t3.micro"},
		},
		{
			name: "modules pass variables and outputs",
			files: map[string]string{
				"main.tf": `
module "sizes" { source = "./modules/sizes" }
module "web" {
  source   = "./modules/web"
  for_each = { blue = "large", green = "xlarge" }
  type     = "${module.sizes.family}.${each.value}"
}
resource "aws_instance" "root" { instance_type = module.web["green"].type }`,
				"modules/sizes/main.tf": `output "family" { value = "m5" }`,
				"modules/web/main.tf": `
variable "type" { type = string }
resource "aws_instance" "this" { instance_type = var.type }
output "type" { value = var.type }`,
			},
			want: map[string]any{
				"aws_instance.root":                     "m5.xlarge",
				`module.web["blue"].aws_instance.this`:  "m5.large",
				`module.web["green"].aws_instance.this`: "m5.xlarge",
			},
		},
		{
			name: "modules that refer to each other without a cycle",
			files: map[string]string{
				"main.tf": `
module "a" {
  source = "./m"
  in     = "t3.micro"
}
module "b" {
  source = "./m"
  in     = module.a.out
}`,
				"m/main.tf": `
variable "in" {}
output "out" { value = var.in }
resource "aws_instance" "x" { instance_type = var.in }`,
			},
			want: map[string]any{
				"module.a.aws_instance.x": "t3.micro",
				"module.b.aws_instance.x": "t3.micro",
			},
		},
		{
			name: "installed remote module",
			files: map[string]string{
				"main.tf": `
module "web" {
  source = "example/web/aws"
  type   = "t3.micro"
}`,
				".terraform/modules/modules.json": `{"Modules":[{"Key":"","Source":"","Dir":"."},{"Key":"web","Source":"registry.terraform.io/example/web/aws","Dir":".terraform/modules/web"}]}`,
				".terraform/modules/web/main.tf": `
variable "type" {}
resource "aws_instance" "this" { instance_type = var.type }`,
			},
			want: map[string]any{"module.web.aws_instance.this": "t3.micro"},
		},
		{
			name: "override files",
			files: map[string]string{
				"main.tf":     `resource "aws_instance" "a" { instance_type = "t3.micro" }`,
				"override.tf": `resource "aws_instance" "a" { instance_type = "t4g.micro" }`,
			},
			want: map[string]any{"aws_instance.a": "t4g.micro"},
		},
		{
			name: "selected workspace",
			files: map[string]string{
				"main.tf": `resource "aws_instance" "a" { instance_type = terraform.workspace == "prod" ? "m5.large" : "t3.micro" }`,
			},
			env:  map[string]string{"TF_WORKSPACE": "prod"},
			want: map[string]any{"aws_instance.a": "m5.large"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			got := instanceTypes(parse(t, tt.files, tt.opts))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseDirectory_Unknown(t *testing.T) {
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{"variable without a value", `variable "t" {}` + "\n" + `resource "aws_instance" "a" { instance_type = var.t }`, "var.t (var.t has no value)"},
		{"undeclared variable", `resource "aws_instance" "a" { instance_type = var.t }`, "var.t is not declared"},
		{"through a local", `variable "t" {}` + "\n" + `locals { t = "${var.t}.large" }` + "\n" + `resource "aws_instance" "a" { instance_type = local.t }`, "var.t has no value"},
		{"data source", `resource "aws_instance" "a" { instance_type = data.aws_ec2_instance_type.x.id }`, "data.aws_ec2_instance_type.x.id is only known"},
		{"circular locals", "locals {\n a = local.b\n b = local.a\n}\n" + `resource "aws_instance" "a" { instance_type = local.a }`, "local.a refers to itself"},
		{"unsupported function", `resource "aws_instance" "a" { instance_type = templatefile("x", {}) }`, "templatefile"},
		{"workspace", `resource "aws_instance" "a" { instance_type = terraform.workspace }`, "TF_WORKSPACE"},
		{"each with undetermined for_each", `resource "aws_instance" "a" {` + "\n for_each = data.x.y.z\n instance_type = each.value\n}", "data.x.y.z is only known"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := instanceTypes(parse(t, map[string]string{"main.tf": tt.config}, Options{}))["aws_instance.a"]
			unknown, ok := value.(Unknown)
			if !ok {
				t.Fatalf("instance_type = %#v, want Unknown", value)
			}
			if !strings.Contains(unknown.String(), tt.want) {
				t.Errorf("Unknown = %q, want it to contain %q", unknown, tt.want)
			}
		})
	}
}

func TestParseDirectory_Blocks(t *testing.T) {
	config := parse(t, map[string]string{"main.tf": `
variable "arch" { default = "ARM64" }
variable "unset" {}
resource "aws_ecs_task_definition" "static" {
  runtime_platform { cpu_architecture = var.arch }
}
resource "aws_ecs_task_definition" "dynamic" {
  dynamic "runtime_platform" {
    for_each = [var.arch]
    content { cpu_architecture = runtime_platform.value }
  }
}
resource "aws_ecs_task_definition" "none" {
  dynamic "runtime_platform" {
    for_each = []
    content { cpu_architecture = "ARM64" }
  }
}
resource "aws_ecs_task_definition" "unknown" {
  dynamic "runtime_platform" {
    for_each = var.unset
    content { cpu_architecture = "ARM64" }
  }
}
resource "aws_lambda_function" "partial" { architectures = [var.unset] }
resource "aws_lambda_function" "null" { architectures = null }
`}, Options{})
	got := flatten(config)

	arm := map[string]any{"runtime_platform": []any{map[string]any{"cpu_architecture": "ARM64"}}}
	for address, want := range map[string]map[string]any{
		"aws_ecs_task_definition.static":  arm,
		"aws_ecs_task_definition.dynamic": arm,
		"aws_ecs_task_definition.none":    {},
		"aws_lambda_function.null":        {},
	} {
		if !reflect.DeepEqual(got[address], want) {
			t.Errorf("%s = %v, want %v", address, got[address], want)
		}
	}

	blocks := got["aws_ecs_task_definition.unknown"]["runtime_platform"].([]any)
	unknown, ok := blocks[0].(map[string]any)["cpu_architecture"].(Unknown)
	if !ok || !strings.Contains(unknown.String(), "var.unset has no value") {
		t.Errorf("dynamic block with undetermined for_each = %#v", blocks)
	}
	if _, ok := got["aws_lambda_function.partial"]["architectures"].([]any)[0].(Unknown); !ok {
		t.Errorf("partially known list = %#v", got["aws_lambda_function.partial"])
	}
}

func TestParseDirectory_Warnings(t *testing.T) {
	config := parse(t, map[string]string{"main.tf": `
module "remote" { source = "terraform-aws-modules/ec2-instance/aws" }
module "missing" { source = "./missing" }
resource "aws_instance" "disabled" {
  count         = 0
  instance_type = "t3.micro"
}
resource "aws_instance" "uses_remote" { instance_type = module.remote.type }
`}, Options{})

	warnings := strings.Join(config.Warnings, "\n")
	for _, want := range []string{
		`module.remote was not analyzed: source "terraform-aws-modules/ec2-instance/aws" is not downloaded; run "terraform get" first`,
		"module.missing was not analyzed: no Terraform configuration found",
		"aws_instance.disabled was not analyzed: it has no instances",
	} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings do not contain %q:\n%s", want, warnings)
		}
	}
	if len(config.Warnings) != 3 {
		t.Errorf("got %d warnings, want 3:\n%s", len(config.Warnings), warnings)
	}
	if _, ok := instanceTypes(config)["aws_instance.uses_remote"].(Unknown); !ok {
		t.Error("output of a missing module should be Unknown")
	}
}

func TestParseDirectory_ResourceMetadata(t *testing.T) {
	config := parse(t, map[string]string{
		"main.tf": "\nresource \"aws_vpc\" \"main\" {}\n\ndata \"aws_ami\" \"x\" {}\n",
	}, Options{})
	if len(config.Resources) != 1 {
		t.Fatalf("got %d resources, want 1", len(config.Resources))
	}
	if got := config.Resources[0]; got.Type != "aws_vpc" || !strings.HasSuffix(got.Location, "main.tf:2") {
		t.Errorf("got %+v", got)
	}
}

func TestParseDirectory_Errors(t *testing.T) {
	valid := map[string]string{"main.tf": `variable "n" { type = number }`}
	tests := []struct {
		name  string
		files map[string]string
		path  string
		opts  Options
		want  string
	}{
		{"no configuration", map[string]string{"README.md": ""}, "", Options{}, "no Terraform configuration files"},
		{"not a directory", map[string]string{"terraform.tfstate": "{}"}, "terraform.tfstate", Options{}, "is not a directory"},
		{"missing directory", valid, "nope", Options{}, "no such file"},
		{"syntax error", map[string]string{"main.tf": `resource "aws_instance" {`}, "", Options{}, "main.tf:1"},
		{"syntax error in a module", map[string]string{"main.tf": `module "m" { source = "./m" }`, "m/main.tf": "{"}, "", Options{}, "m/main.tf:1"},
		{"duplicate resource", map[string]string{"main.tf": "resource \"a\" \"b\" {}\nresource \"a\" \"b\" {}"}, "", Options{}, "duplicate resource"},
		{"undeclared flag variable", valid, "", Options{Vars: []string{"x=1"}}, "not declared"},
		{"malformed flag", valid, "", Options{Vars: []string{"n"}}, "expected name=value"},
		{"wrong type", valid, "", Options{Vars: []string{"n=abc"}}, `invalid value for variable "n"`},
		{"missing var file", valid, "", Options{VarFiles: []string{"/nonexistent.tfvars"}}, "nonexistent.tfvars"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseDirectory(filepath.Join(writeFiles(t, tt.files), tt.path), tt.opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}
