package analyzer

import (
	"strings"

	"github.com/suer/tf-arm/internal/parser"
)

type EKSAnalyzer struct{}

func (a *EKSAnalyzer) SupportedType() string {
	return "aws_eks_node_group"
}

func (a *EKSAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: true,
		CurrentArch:     "X86_64",
	}

	for _, instance := range resource.Instances {
		amiType, _ := instance.Attributes["ami_type"].(string)
		instanceType, _ := lookupPath(instance.Attributes, []string{"instance_types"}).(string)

		if strings.Contains(amiType, "ARM_64") {
			analysis.CurrentArch = "ARM64"
			analysis.RecommendedArch = "ARM64"
			analysis.AlreadyUsingARM64 = true
			analysis.Notes = "Already using ARM64 AMI type"
			continue
		}

		alternative := getX86ToArm64Map()[instanceType]
		if instanceType == "" {
			analysis.Notes = "Can specify ARM64 instance types for EKS node group"
		} else if architectureOf(instanceType) == architectureX86 && alternative == "" {
			analysis.Notes = "Can use ARM64 instance types for EKS node group"
		} else {
			setInstanceTypeResult(&analysis, "instance type", instanceType, alternative)
		}
		if amiType != "" && !analysis.AlreadyUsingARM64 && !analysis.Undetermined {
			analysis.Notes += " | Consider using an ARM_64 AMI type"
		}
	}
	return analysis
}

type FargateAnalyzer struct{}

func (a *FargateAnalyzer) SupportedType() string {
	return "aws_ecs_service"
}

func (a *FargateAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: true,
		CurrentArch:     "X86_64 (default)",
		RecommendedArch: "ARM64",
	}

	for _, instance := range resource.Instances {
		if launchType, exists := instance.Attributes["launch_type"]; exists {
			if launchType == "FARGATE" {
				analysis.Notes = "Fargate supports ARM64. Check task definition cpu_architecture"
			} else {
				analysis.Notes = "Not using Fargate launch type"
				analysis.ARM64Compatible = false
			}
		} else {
			// Check if using capacity provider strategy for Fargate
			if capacityProviderStrategy, exists := instance.Attributes["capacity_provider_strategy"]; exists {
				strategies, ok := capacityProviderStrategy.([]any)
				if !ok {
					continue
				}
				for _, strategy := range strategies {
					strategyMap, ok := strategy.(map[string]any)
					if !ok {
						continue
					}
					if provider, exists := strategyMap["capacity_provider"]; exists {
						if provider == "FARGATE" || provider == "FARGATE_SPOT" {
							analysis.Notes = "Using Fargate capacity provider. Check task definition cpu_architecture"
							return analysis
						}
					}
				}
			}
			analysis.Undetermined = true
			analysis.Notes = "Service configuration unclear for ARM64 compatibility"
		}
	}
	return analysis
}
