resource "aws_db_instance" "database" {
  instance_class = "db.t3.micro"
  engine         = "mysql"
}
