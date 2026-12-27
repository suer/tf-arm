resource "aws_instance" "arm64_web_server" {
  instance_type = "t4g.medium"
  ami           = "ami-0abcdef1234567890"

  tags = {
    Name = "ARM64 Web Server"
  }
}

resource "aws_db_instance" "arm64_database" {
  engine            = "mysql"
  engine_version    = "8.0"
  instance_class    = "db.t4g.micro"
  allocated_storage = 20
  db_name           = "arm64db"
  username          = "admin"
}

resource "aws_elasticache_cluster" "arm64_cache" {
  cluster_id      = "arm64-cache"
  engine          = "redis"
  node_type       = "cache.t4g.micro"
  num_cache_nodes = 1
}

resource "aws_lambda_function" "arm64_lambda" {
  function_name = "arm64-lambda-function"
  runtime       = "python3.9"
  handler       = "index.handler"
  architectures = ["arm64"]
  filename      = "function.zip"
}

resource "aws_eks_node_group" "arm64_worker_nodes" {
  cluster_name    = "arm64-eks-cluster"
  node_group_name = "arm64-workers"
  instance_types  = ["m6g.large"]
  ami_type        = "AL2_ARM_64"

  scaling_config {
    desired_size = 2
    max_size     = 4
    min_size     = 1
  }
}

resource "aws_opensearch_domain" "arm64_search" {
  domain_name = "arm64-search"

  cluster_config {
    instance_type  = "t4g.small.search"
    instance_count = 1
  }
}

resource "aws_sagemaker_endpoint_configuration" "arm64_ml_endpoint" {
  name = "arm64-ml-endpoint-config"

  production_variants {
    variant_name           = "AllTraffic"
    model_name             = "arm64-model"
    instance_type          = "ml.m6g.large"
    initial_instance_count = 1
  }
}

resource "aws_instance" "graviton3_server" {
  instance_type = "m7g.large"
  ami           = "ami-0abcdef1234567890"

  tags = {
    Name = "Graviton3 Server"
  }
}

resource "aws_instance" "graviton4_server" {
  instance_type = "c8g.xlarge"
  ami           = "ami-0abcdef1234567890"

  tags = {
    Name = "Graviton4 Server"
  }
}

resource "aws_db_instance" "graviton3_db" {
  engine            = "postgres"
  engine_version    = "14"
  instance_class    = "db.r7g.large"
  allocated_storage = 20
  db_name           = "graviton3db"
  username          = "admin"
}

resource "aws_elasticache_cluster" "graviton3_cache" {
  cluster_id      = "graviton3-cache"
  engine          = "redis"
  node_type       = "cache.r7g.large"
  num_cache_nodes = 1
}
