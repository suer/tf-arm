package analyzer

import "github.com/suer/tf-arm/internal/parser"

type EMRAnalyzer struct{}

func (a *EMRAnalyzer) SupportedType() string {
	return "aws_emr_cluster"
}

func (a *EMRAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if instanceGroups, exists := instance.Attributes["master_instance_group"]; exists {
			instanceGroupList, ok := instanceGroups.([]any)
			if !ok {
				continue
			}
			if len(instanceGroupList) > 0 {
				instanceGroup, ok := instanceGroupList[0].(map[string]any)
				if !ok {
					continue
				}
				if instanceType, exists := instanceGroup["instance_type"]; exists {
					instanceTypeStr, ok := instanceType.(string)
					if !ok {
						continue
					}

					setInstanceTypeResult(&analysis, "instance type", instanceTypeStr, getEMRX86ToArm64Map()[instanceTypeStr])
				}
			}
		}
	}
	return analysis
}

type EMRServerlessAnalyzer struct{}

func (a *EMRServerlessAnalyzer) SupportedType() string {
	return "aws_emrserverless_application"
}

func (a *EMRServerlessAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: true,
		CurrentArch:     "X86_64 (default)",
		RecommendedArch: "ARM64",
		Notes:           "EMR Serverless supports ARM64 architecture for cost optimization",
	}

	for _, instance := range resource.Instances {
		if architecture, exists := instance.Attributes["architecture"]; exists {
			if architecture == "ARM64" {
				analysis.CurrentArch = "ARM64"
				analysis.AlreadyUsingARM64 = true
				analysis.Notes = "Already using ARM64 architecture"
			}
		}
	}
	return analysis
}

func getEMRX86ToArm64Map() map[string]string {
	return map[string]string{
		// M5 -> M7g (Graviton3 - better performance than M6g)
		"m5.xlarge":   "m7g.xlarge",
		"m5.2xlarge":  "m7g.2xlarge",
		"m5.4xlarge":  "m7g.4xlarge",
		"m5.8xlarge":  "m7g.8xlarge",
		"m5.12xlarge": "m7g.12xlarge",
		"m5.16xlarge": "m7g.16xlarge",
		// C5 -> C7g (Graviton3 - better performance than C6g)
		"c5.xlarge":   "c7g.xlarge",
		"c5.2xlarge":  "c7g.2xlarge",
		"c5.4xlarge":  "c7g.4xlarge",
		"c5.9xlarge":  "c7g.8xlarge",
		"c5.12xlarge": "c7g.12xlarge",
		"c5.18xlarge": "c7g.16xlarge",
		// R5 -> R7g (Graviton3 - better performance than R6g)
		"r5.xlarge":   "r7g.xlarge",
		"r5.2xlarge":  "r7g.2xlarge",
		"r5.4xlarge":  "r7g.4xlarge",
		"r5.8xlarge":  "r7g.8xlarge",
		"r5.12xlarge": "r7g.12xlarge",
		"r5.16xlarge": "r7g.16xlarge",
	}
}
