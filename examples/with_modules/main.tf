resource "aws_instance" "web_server" {
  instance_type = "t3.medium"
  ami           = "ami-0abcdef1234567890"
}

module "web_tier" {
  source = "./modules/web_tier"
}

module "database" {
  source = "./modules/database"
}
