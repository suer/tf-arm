package analyzer

import "github.com/suer/tf-arm/internal/parser"

type ElastiCacheAnalyzer struct{}

func (a *ElastiCacheAnalyzer) SupportedType() string {
	return "aws_elasticache_cluster"
}

func (a *ElastiCacheAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if nodeType, exists := instance.Attributes["node_type"]; exists {
			nodeTypeStr, ok := nodeType.(string)
			if !ok {
				continue
			}

			setInstanceTypeResult(&analysis, "node type", nodeTypeStr, getElastiCacheX86ToArm64Map()[nodeTypeStr])
		}
	}
	return analysis
}

type MemoryDBAnalyzer struct{}

func (a *MemoryDBAnalyzer) SupportedType() string {
	return "aws_memorydb_cluster"
}

func (a *MemoryDBAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if nodeType, exists := instance.Attributes["node_type"]; exists {
			nodeTypeStr, ok := nodeType.(string)
			if !ok {
				continue
			}

			setInstanceTypeResult(&analysis, "node type", nodeTypeStr, getMemoryDBX86ToArm64Map()[nodeTypeStr])
		}
	}
	return analysis
}

func getElastiCacheX86ToArm64Map() map[string]string {
	return map[string]string{
		// T3 -> T4g (Graviton2)
		"cache.t3.micro":    "cache.t4g.micro",
		"cache.t3.small":    "cache.t4g.small",
		"cache.t3.medium":   "cache.t4g.medium",
		// M5 -> M7g (Graviton3 - better performance than M6g)
		"cache.m5.large":    "cache.m7g.large",
		"cache.m5.xlarge":   "cache.m7g.xlarge",
		"cache.m5.2xlarge":  "cache.m7g.2xlarge",
		"cache.m5.4xlarge":  "cache.m7g.4xlarge",
		"cache.m5.8xlarge":  "cache.m7g.8xlarge",
		"cache.m5.12xlarge": "cache.m7g.12xlarge",
		"cache.m5.16xlarge": "cache.m7g.16xlarge",
		// R5 -> R7g (Graviton3 - better performance than R6g)
		"cache.r5.large":    "cache.r7g.large",
		"cache.r5.xlarge":   "cache.r7g.xlarge",
		"cache.r5.2xlarge":  "cache.r7g.2xlarge",
		"cache.r5.4xlarge":  "cache.r7g.4xlarge",
		"cache.r5.8xlarge":  "cache.r7g.8xlarge",
		"cache.r5.12xlarge": "cache.r7g.12xlarge",
		"cache.r5.16xlarge": "cache.r7g.16xlarge",
	}
}

func getMemoryDBX86ToArm64Map() map[string]string {
	return map[string]string{
		"db.t3.small":    "db.t4g.small",
		"db.t3.medium":   "db.t4g.medium",
		"db.r5.large":    "db.r6g.large",
		"db.r5.xlarge":   "db.r6g.xlarge",
		"db.r5.2xlarge":  "db.r6g.2xlarge",
		"db.r5.4xlarge":  "db.r6g.4xlarge",
		"db.r5.8xlarge":  "db.r6g.8xlarge",
		"db.r5.12xlarge": "db.r6g.12xlarge",
		"db.r5.16xlarge": "db.r6g.16xlarge",
	}
}
