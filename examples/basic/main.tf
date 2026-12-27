resource "aws_instance" "web_server" {
  instance_type     = "t3.medium"
  ami               = "ami-0abcdef1234567890"
  availability_zone = "us-west-2a"
}

resource "aws_launch_template" "app_template" {
  instance_type = "m5.large"
  image_id      = "ami-0abcdef1234567890"
}

resource "aws_lambda_function" "processor" {
  function_name = "data-processor"
  runtime       = "python3.9"
}

resource "aws_ecs_task_definition" "api_task" {
  family = "api-service"
  cpu    = "256"
  memory = "512"
}
