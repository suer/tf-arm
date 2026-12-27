resource "aws_instance" "web_server" {
  instance_type = "t3.medium"
  ami           = "ami-0abcdef1234567890"
}

resource "aws_db_instance" "main_db" {
  instance_class = "db.t3.micro"
  engine         = "mysql"
}

resource "aws_rds_cluster" "aurora_cluster" {
  engine         = "aurora-mysql"
  engine_version = "8.0.mysql_aurora.3.02.0"
}

resource "aws_rds_cluster_instance" "aurora_instance" {
  cluster_identifier = aws_rds_cluster.aurora_cluster.id
  engine             = aws_rds_cluster.aurora_cluster.engine
  instance_class     = "db.r5.large"
}

resource "aws_rds_cluster_instance" "aurora_serverless_instance" {
  cluster_identifier = aws_rds_cluster.aurora_cluster.id
  engine             = aws_rds_cluster.aurora_cluster.engine
  instance_class     = "db.serverless"
}

resource "aws_rds_cluster" "multi_az_cluster" {
  engine                    = "postgres"
  db_cluster_instance_class = "db.m5d.xlarge"
}

resource "aws_elasticache_cluster" "redis_cache" {
  node_type = "cache.t3.micro"
  engine    = "redis"
}

resource "aws_eks_node_group" "worker_nodes" {
  instance_types = ["m5.large"]
  ami_type       = "AL2_x86_64"
}

resource "aws_emr_cluster" "data_processing" {
  master_instance_group {
    instance_type = "m5.xlarge"
  }
}

resource "aws_opensearch_domain" "search_cluster" {
  cluster_config {
    instance_type = "t3.small.search"
  }
}

resource "aws_sagemaker_endpoint_configuration" "ml_endpoint" {
  production_variants {
    instance_type = "ml.m5.large"
  }
}
