package analyzer

import "github.com/suer/tf-arm/internal/parser"

type SageMakerAnalyzer struct{}

func (a *SageMakerAnalyzer) SupportedType() string {
	return "aws_sagemaker_endpoint_configuration"
}

func (a *SageMakerAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if productionVariants, exists := instance.Attributes["production_variants"]; exists {
			variantsList, ok := productionVariants.([]any)
			if !ok {
				continue
			}
			if len(variantsList) > 0 {
				variant, ok := variantsList[0].(map[string]any)
				if !ok {
					continue
				}

				if instanceType, exists := variant["instance_type"]; exists {
					instanceTypeStr, ok := instanceType.(string)
					if !ok {
						continue
					}

					setInstanceTypeResult(&analysis, "instance type", instanceTypeStr, getSageMakerX86ToArm64Map()[instanceTypeStr])
				}
			}
		}
	}
	return analysis
}

type GameLiftAnalyzer struct{}

func (a *GameLiftAnalyzer) SupportedType() string {
	return "aws_gamelift_fleet"
}

func (a *GameLiftAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: false,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		if ec2InstanceType, exists := instance.Attributes["ec2_instance_type"]; exists {
			instanceTypeStr, ok := ec2InstanceType.(string)
			if !ok {
				continue
			}

			setInstanceTypeResult(&analysis, "instance type", instanceTypeStr, getGameLiftX86ToArm64Map()[instanceTypeStr])
		}
	}
	return analysis
}

func getSageMakerX86ToArm64Map() map[string]string {
	return map[string]string{
		// M5 -> M8g (SageMaker does not support M7g)
		"ml.m5.large":    "ml.m8g.large",
		"ml.m5.xlarge":   "ml.m8g.xlarge",
		"ml.m5.2xlarge":  "ml.m8g.2xlarge",
		"ml.m5.4xlarge":  "ml.m8g.4xlarge",
		"ml.m5.8xlarge":  "ml.m8g.8xlarge",
		"ml.m5.12xlarge": "ml.m8g.12xlarge",
		"ml.m5.16xlarge": "ml.m8g.16xlarge",
		// C5 -> C7g (Graviton3 - better performance than C6g)
		"ml.c5.large":    "ml.c7g.large",
		"ml.c5.xlarge":   "ml.c7g.xlarge",
		"ml.c5.2xlarge":  "ml.c7g.2xlarge",
		"ml.c5.4xlarge":  "ml.c7g.4xlarge",
		"ml.c5.9xlarge":  "ml.c7g.8xlarge",
		"ml.c5.18xlarge": "ml.c7g.16xlarge",
		// R5 -> R8g (SageMaker does not support R7g)
		"ml.r5.large":    "ml.r8g.large",
		"ml.r5.xlarge":   "ml.r8g.xlarge",
		"ml.r5.2xlarge":  "ml.r8g.2xlarge",
		"ml.r5.4xlarge":  "ml.r8g.4xlarge",
		"ml.r5.8xlarge":  "ml.r8g.8xlarge",
		"ml.r5.12xlarge": "ml.r8g.12xlarge",
		"ml.r5.16xlarge": "ml.r8g.16xlarge",
	}
}

func getGameLiftX86ToArm64Map() map[string]string {
	return map[string]string{
		// C5 -> C7g (Graviton3 - better performance than C6g)
		"c5.large":    "c7g.large",
		"c5.xlarge":   "c7g.xlarge",
		"c5.2xlarge":  "c7g.2xlarge",
		"c5.4xlarge":  "c7g.4xlarge",
		"c5.9xlarge":  "c7g.8xlarge",
		"c5.12xlarge": "c7g.12xlarge",
		"c5.18xlarge": "c7g.16xlarge",
		// M5 -> M7g (Graviton3 - better performance than M6g)
		"m5.large":    "m7g.large",
		"m5.xlarge":   "m7g.xlarge",
		"m5.2xlarge":  "m7g.2xlarge",
		"m5.4xlarge":  "m7g.4xlarge",
		"m5.8xlarge":  "m7g.8xlarge",
		"m5.12xlarge": "m7g.12xlarge",
		"m5.16xlarge": "m7g.16xlarge",
		// R5 -> R7g (Graviton3 - better performance than R6g)
		"r5.large":    "r7g.large",
		"r5.xlarge":   "r7g.xlarge",
		"r5.2xlarge":  "r7g.2xlarge",
		"r5.4xlarge":  "r7g.4xlarge",
		"r5.8xlarge":  "r7g.8xlarge",
		"r5.12xlarge": "r7g.12xlarge",
		"r5.16xlarge": "r7g.16xlarge",
	}
}
