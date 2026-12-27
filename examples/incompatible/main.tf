resource "aws_instance" "incompatible_server" {
  instance_type = "x1.large"
  ami           = "ami-0abcdef1234567890"
}

resource "aws_instance" "compatible_server" {
  instance_type = "t3.medium"
  ami           = "ami-0abcdef1234567890"
}
