package analyzer

import (
	"strings"
	"testing"
)

func TestArchitectureOf(t *testing.T) {
	tests := map[architecture][]string{
		architectureARM64: {
			"a1.medium", "t4g.micro", "x2gd.medium", "im4gn.large", "is4gen.medium", "g5g.xlarge",
			"hpc7g.4xlarge", "c8gb.large", "r8gn.metal-48xl", "i8ge.large", "t9g.nano", "x9gdz.large",
			"p6e-gb200.36xlarge", "p7-verarubin.88xlarge", "p7n-verarubin.88xlarge",
			"mac2.metal", "mac2-m2pro.metal", "mac-m4max.metal",
			"db.m6g.large", "db.r8g.xlarge", "cache.c7gn.large", "ml.r8g.medium", "ml.p6e-gb200.36xlarge",
			"kafka.m8g.large", "express.m7g.large", "r7gd.large.search", "or1.medium.search",
		},
		architectureX86: {
			"t2.micro", "t3a.nano", "m5.metal", "c7i-flex.large", "m8azn.large", "u7in-16tb.224xlarge",
			"u-6tb1.112xlarge", "g4ad.xlarge", "g5.xlarge", "g6.xlarge", "gr6.4xlarge", "gr6f.4xlarge",
			"p6-b200.48xlarge", "p7-rubin.48xlarge", "mac1.metal", "trn3.48xlarge", "inf2.xlarge",
			"db.x2m.xlarge", "cache.r5.large", "kafka.t3.small", "i3.large.search",
		},
		architectureUnknown: {
			"or2.large.search", "om2.large.search", "oi2.large.search",
			"g99.xlarge", "new1.large", "m5", "db.serverless", "",
		},
	}
	for want, instanceTypes := range tests {
		for _, instanceType := range instanceTypes {
			if got := architectureOf(instanceType); got != want {
				t.Errorf("architectureOf(%q) = %v, want %v", instanceType, got, want)
			}
		}
	}
}

func TestAlternativesMigrateFromX86ToARM64(t *testing.T) {
	for name, alternatives := range map[string]map[string]string{
		"EC2":         getX86ToArm64Map(),
		"RDS":         getRDSX86ToArm64Map(),
		"ElastiCache": getElastiCacheX86ToArm64Map(),
		"MemoryDB":    getMemoryDBX86ToArm64Map(),
		"EMR":         getEMRX86ToArm64Map(),
		"OpenSearch":  getOpenSearchX86ToArm64Map(),
		"MSK":         getMSKX86ToArm64Map(),
		"SageMaker":   getSageMakerX86ToArm64Map(),
		"GameLift":    getGameLiftX86ToArm64Map(),
	} {
		for from, to := range alternatives {
			if architectureOf(from) != architectureX86 || architectureOf(to) != architectureARM64 {
				t.Errorf("%s: %s -> %s", name, from, to)
			}
		}
	}
}

func TestAnalyzeResource_InstanceTypes(t *testing.T) {
	block := func(name, instanceType string) map[string]any {
		return map[string]any{name: []any{map[string]any{"instance_type": instanceType}}}
	}
	tests := []struct {
		resourceType string
		attributes   map[string]any
		arch         string
		recommended  string
		notes        string
	}{
		{"aws_instance", map[string]any{"instance_type": "m9g.large"}, "ARM64", "ARM64", "Already using"},
		{"aws_instance", map[string]any{"instance_type": "g99.large"}, "Unknown", "", `Cannot tell the architecture of instance type "g99.large"`},
		{"aws_instance", map[string]any{"instance_type": "c5.9xlarge"}, "X86_64", "c7g.8xlarge", "smaller because c7g.9xlarge does not exist"},
		{"aws_launch_template", map[string]any{"instance_type": "r6i.32xlarge"}, "X86_64", "r8g.24xlarge", "smaller because r8g.32xlarge does not exist"},
		{"aws_db_instance", map[string]any{"instance_class": "db.m6g.large"}, "ARM64", "ARM64", "Already using"},
		{"aws_db_instance", map[string]any{"instance_class": "db.new1.large"}, "Unknown", "", "Cannot tell"},
		{"aws_rds_cluster_instance", map[string]any{"instance_class": "db.new1.large"}, "Unknown", "", "Cannot tell"},
		{"aws_elasticache_cluster", map[string]any{"node_type": "cache.r8g.large"}, "ARM64", "ARM64", "Already using"},
		{"aws_memorydb_cluster", map[string]any{"node_type": "db.r7g.large"}, "ARM64", "ARM64", "Already using"},
		{"aws_opensearch_domain", block("cluster_config", "r7g.large.search"), "ARM64", "ARM64", "Already using"},
		{"aws_opensearch_domain", block("cluster_config", "or2.large.search"), "Unknown", "", "Cannot tell"},
		{"aws_opensearch_domain", block("cluster_config", "c5.18xlarge.search"), "X86_64", "c6g.12xlarge.search", "smaller because c6g.18xlarge.search does not exist"},
		{"aws_msk_cluster", block("broker_node_group_info", "express.m7g.large"), "ARM64", "ARM64", "Already using"},
		{"aws_emr_cluster", block("master_instance_group", "m8g.xlarge"), "ARM64", "ARM64", "Already using"},
		{"aws_sagemaker_endpoint_configuration", block("production_variants", "ml.m5.large"), "X86_64", "ml.m8g.large", "Can migrate"},
		{"aws_gamelift_fleet", map[string]any{"ec2_instance_type": "c9g.large"}, "ARM64", "ARM64", "Already using"},
	}
	for _, tt := range tests {
		analysis := analyzeAttributes(tt.resourceType, tt.attributes)
		if analysis.CurrentArch != tt.arch || analysis.RecommendedArch != tt.recommended ||
			!strings.Contains(analysis.Notes, tt.notes) || analysis.Undetermined != (tt.arch == "Unknown") {
			t.Errorf("%s %v: got %+v", tt.resourceType, tt.attributes, analysis)
		}
	}
}

func TestAnalyzeResource_EKSNodeGroup(t *testing.T) {
	tests := []struct {
		instanceType string
		amiType      string
		arch         string
		notes        string
	}{
		{"", "AL2_ARM_64", "ARM64", "Already using ARM64 AMI type"},
		{"", "AL2023_ARM_64_STANDARD", "ARM64", "Already using ARM64 AMI type"},
		{"", "BOTTLEROCKET_ARM_64_NVIDIA_FIPS", "ARM64", "Already using ARM64 AMI type"},
		{"new1.large", "BOTTLEROCKET_ARM_64", "ARM64", "Already using ARM64 AMI type"},
		{"m7g.large", "CUSTOM", "ARM64", "Already using ARM64 instance type"},
		{"m5.large", "AL2023_x86_64_STANDARD", "X86_64", "Can migrate to ARM64 instance type m7g.large | Consider using an ARM_64 AMI type"},
		{"i3.large", "", "X86_64", "Can use ARM64 instance types for EKS node group"},
		{"new1.large", "", "Unknown", `Cannot tell the architecture of instance type "new1.large"`},
		{"", "", "X86_64", "Can specify ARM64 instance types for EKS node group"},
	}
	for _, tt := range tests {
		attributes := map[string]any{}
		if tt.instanceType != "" {
			attributes["instance_types"] = []any{tt.instanceType}
		}
		if tt.amiType != "" {
			attributes["ami_type"] = tt.amiType
		}
		analysis := analyzeAttributes("aws_eks_node_group", attributes)
		if analysis.CurrentArch != tt.arch || analysis.Notes != tt.notes || analysis.AlreadyUsingARM64 != (tt.arch == "ARM64") {
			t.Errorf("%q %q: got %+v", tt.instanceType, tt.amiType, analysis)
		}
	}
}
