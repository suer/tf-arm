variable "env" {
  type    = string
  default = "production"
}

variable "batch_instance_type" {
  type        = string
  description = "Has no value, so resources that use it are undetermined"
}

variable "high_availability" {
  type        = bool
  description = "Has no value, but only selects between values, so the result is estimated"
}

locals {
  instance_types = {
    production = "m5.large"
    staging    = "t3.medium"
  }

  functions = {
    api   = "arm64"
    batch = "x86_64"
  }
}

resource "aws_instance" "app" {
  instance_type = local.instance_types[var.env]
}

resource "aws_instance" "batch" {
  instance_type = var.batch_instance_type
}

resource "aws_instance" "worker" {
  instance_type = var.high_availability ? "m5.xlarge" : "t3.large"
}

resource "aws_lambda_function" "this" {
  for_each = local.functions

  function_name = each.key
  architectures = [each.value]
}

module "web" {
  source = "./modules/web"

  instance_type = var.env == "production" ? "c5.xlarge" : "t3.small"
}
