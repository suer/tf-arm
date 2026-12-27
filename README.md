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

### Undetermined resources

Some values only exist when Terraform runs, such as data sources, attributes of other resources and variables without a value. Resources that depend on them are reported as `undetermined` together with the reason:

```
Resource: aws_instance.web
  Location: main.tf:3
  Current Architecture: Unknown
  ARM64 Compatible: undetermined
  Notes: Cannot determine instance_type: var.instance_type (var.instance_type has no value)
```

Undetermined resources do not count as resources that can migrate, so they do not trigger `--exit-code`. Modules and resources that were left out, for example because their `count` is 0, are listed under `Warnings`.
