resource "aws_instance" "app_server" {
  instance_type = "m5.large"
  ami           = "ami-0abcdef1234567890"
}
