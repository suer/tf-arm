resource "aws_instance" "graviton3_server" {
  instance_type = "m7g.medium"
  ami           = "ami-0abcdef1234567890"
}

resource "aws_instance" "graviton4_server" {
  instance_type = "c8g.large"
  ami           = "ami-0abcdef1234567890"
}

resource "aws_db_instance" "graviton3_db" {
  instance_class = "db.m7g.large"
  engine         = "mysql"
}

resource "aws_db_instance" "graviton3_memory_db" {
  instance_class = "db.r7g.xlarge"
  engine         = "postgres"
}

resource "aws_elasticache_cluster" "graviton3_cache" {
  node_type = "cache.m7g.large"
  engine    = "redis"
}

resource "aws_msk_cluster" "graviton3_kafka" {
  broker_node_group_info {
    instance_type = "kafka.m7g.large"
  }
}

resource "aws_sagemaker_endpoint_configuration" "graviton3_ml" {
  production_variants {
    instance_type = "ml.c7g.large"
  }
}

resource "aws_emr_cluster" "graviton3_emr" {
  master_instance_group {
    instance_type = "c7g.xlarge"
  }

  core_instance_group {
    instance_type = "m7g.large"
  }
}

resource "aws_gamelift_fleet" "graviton3_gaming" {
  ec2_instance_type = "c7g.large"
}
