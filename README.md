# tf-arm: Terraform ARM64 Analyzer

A command-line tool that analyzes Terraform code to identify AWS resources that can be migrated to ARM64 architecture for cost optimization.

It reads `*.tf` files directly, so it needs no state file, no AWS credentials and no `terraform plan`.

## Installation

### Build from Source

```bash
git clone https://github.com/suer/tf-arm
cd tf-arm
go build -o tf-arm ./cmd
```

## Usage

```bash
tf-arm [directory]
```

`directory` is a root module, the directory where you would run `terraform plan`. It defaults to the current directory.

```bash
tf-arm environments/production
```

### Options

| Option | Description |
| --- | --- |
| `--var-file <file>` | Load variable values from a `.tfvars` file (can be repeated) |
| `--var <name=value>` | Set a variable (can be repeated). Takes precedence over `--var-file` |
| `-f`, `--format <text\|json>` | Output format |
| `--exit-code <code>` | Exit with this code when there are resources that can migrate to ARM64 |

## How values are determined

tf-arm evaluates expressions the way Terraform does, as far as the code allows:

- variables: defaults, `TF_VAR_*`, `terraform.tfvars`, `*.auto.tfvars`, `--var-file` and `--var`
- `locals`, conditionals and most of Terraform's built-in functions
- `count`, `for_each` and `dynamic` blocks
- local modules, and remote modules that are already downloaded

A variable that has a default is analyzed with that default unless you pass another value. If you use one `.tfvars` file per environment, pass it with `--var-file`.

Run `terraform get` first to include remote modules. It only downloads modules and does not access the state.

### Variables without a value

A variable that has neither a default nor a value is filled with an empty placeholder: `""` for strings and untyped variables, `0` for numbers, `false` for booleans, and an empty list, map or object. Results that rely on a placeholder are marked as `estimated`:

```
Resource: aws_instance.web
  Location: main.tf:3
  Current Architecture: X86_64
  ARM64 Compatible: true (estimated)
  Recommended: t4g.micro
  Notes: Can migrate to ARM64 instance type t4g.micro (estimated, assuming var.env = "")
```

For example, `var.env == "prod" ? "m5.large" : "t3.micro"` is estimated as `t3.micro`. Pass the real value with `--var` or `--var-file` for an exact result.

Placeholders are not used where they would make up an answer:

- A value that contains the variable, such as `var.instance_type` or `"m5.${var.size}"`, stays `undetermined`.
- `count`, `for_each` and `dynamic` blocks that depend on the variable are not expanded. The resource is analyzed as a single instance, and `each.value` or the content of the `dynamic` block stays `undetermined`.

Estimated resources are included in the other totals and count for `--exit-code`.

### Undetermined resources

Some values only exist when Terraform runs, such as data sources and attributes of other resources. Resources that depend on them, or whose value is itself a variable without a value, are reported as `undetermined` together with the reason:

```
Resource: aws_instance.web
  Location: main.tf:3
  Current Architecture: Unknown
  ARM64 Compatible: undetermined
  Notes: Cannot determine instance_type: var.instance_type (var.instance_type has no value)
```

An instance type whose processor tf-arm cannot tell is `undetermined` too. The [naming convention](https://docs.aws.amazon.com/ec2/latest/instancetypes/instance-type-names.html) covers new Graviton, Intel and AMD families, but AWS does not document the processor of some others, such as `or2`, `om2` and `oi2` of OpenSearch.

Undetermined resources do not count as resources that can migrate, so they do not trigger `--exit-code`. Modules and resources that were left out, for example because their `count` is 0, are listed under `Warnings`.

### Aurora

The instance class decides the architecture, so Aurora is analyzed per `aws_rds_cluster_instance`. An `aws_rds_cluster` is only listed when it sets `db_cluster_instance_class` (Multi-AZ DB cluster).

`db.serverless` is reported as `undetermined`, because AWS chooses the processor and it cannot be configured.
