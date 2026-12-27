resource "aws_instance" "legacy_web_server" {
  instance_type = "t2.micro"
  ami           = "ami-0abcdef1234567890"

  tags = {
    Name = "Legacy Web Server"
  }
}

resource "aws_db_instance" "legacy_database" {
  engine            = "mysql"
  engine_version    = "5.7"
  instance_class    = "db.t2.micro"
  allocated_storage = 20
  db_name           = "legacydb"
  username          = "admin"
}

resource "aws_elasticache_cluster" "legacy_cache" {
  cluster_id      = "legacy-cache"
  engine          = "redis"
  node_type       = "cache.t2.micro"
  num_cache_nodes = 1
}

resource "aws_opensearch_domain" "legacy_search" {
  domain_name = "legacy-search"

  cluster_config {
    instance_type  = "i3.large.search"
    instance_count = 1
  }
}

resource "aws_codebuild_project" "legacy_build" {
  name         = "legacy-build"
  service_role = "arn:aws:iam::123456789012:role/service-role/codebuild-role"

  environment {
    compute_type = "BUILD_GENERAL1_3XLARGE"
    image        = "aws/codebuild/amazonlinux2-x86_64-standard:3.0"
    type         = "LINUX_CONTAINER"
  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/repo.git"
  }
}
