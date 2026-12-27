package analyzer

import "github.com/suer/tf-arm/internal/parser"

type RDSAnalyzer struct{}

func (a *RDSAnalyzer) SupportedType() string {
	return "aws_db_instance"
}

func (a *RDSAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if instanceClass, exists := instance.Attributes["instance_class"]; exists {
			instanceClassStr, ok := instanceClass.(string)
			if !ok {
				continue
			}

			setInstanceTypeResult(&analysis, "instance class", instanceClassStr, getRDSX86ToArm64Map()[instanceClassStr])
		}
	}
	return analysis
}

func getRDSX86ToArm64Map() map[string]string {
	return map[string]string{
		// T3 -> T4g (Graviton2)
		"db.t3.micro":    "db.t4g.micro",
		"db.t3.small":    "db.t4g.small",
		"db.t3.medium":   "db.t4g.medium",
		"db.t3.large":    "db.t4g.large",
		"db.t3.xlarge":   "db.t4g.xlarge",
		"db.t3.2xlarge":  "db.t4g.2xlarge",
		// M5 -> M7g (Graviton3 - better performance than M6g)
		"db.m5.large":    "db.m7g.large",
		"db.m5.xlarge":   "db.m7g.xlarge",
		"db.m5.2xlarge":  "db.m7g.2xlarge",
		"db.m5.4xlarge":  "db.m7g.4xlarge",
		"db.m5.8xlarge":  "db.m7g.8xlarge",
		"db.m5.12xlarge": "db.m7g.12xlarge",
		"db.m5.16xlarge": "db.m7g.16xlarge",
		// R5 -> R7g (Graviton3 - better performance than R6g)
		"db.r5.large":    "db.r7g.large",
		"db.r5.xlarge":   "db.r7g.xlarge",
		"db.r5.2xlarge":  "db.r7g.2xlarge",
		"db.r5.4xlarge":  "db.r7g.4xlarge",
		"db.r5.8xlarge":  "db.r7g.8xlarge",
		"db.r5.12xlarge": "db.r7g.12xlarge",
		"db.r5.16xlarge": "db.r7g.16xlarge",
	}
}
