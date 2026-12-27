package analyzer

import (
	"fmt"

	"github.com/suer/tf-arm/internal/parser"
)

type CodeBuildAnalyzer struct{}

func (a *CodeBuildAnalyzer) SupportedType() string {
	return "aws_codebuild_project"
}

func (a *CodeBuildAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType:    resource.Type,
		ResourceName:    resource.Name,
		ARM64Compatible: true,
	}

	for _, instance := range resource.Instances {
		environmentType, ok := lookupPath(instance.Attributes, []string{"environment", "type"}).(string)
		if !ok {
			continue
		}
		if isARM64EnvironmentType(environmentType) {
			analysis.CurrentArch = "ARM64"
			analysis.AlreadyUsingARM64 = true
			analysis.RecommendedArch = "ARM64"
			analysis.Notes = "Already using ARM64 environment type"
		} else if alternative, exists := getX86ToARM64EnvironmentMap()[environmentType]; exists {
			analysis.CurrentArch = "X86_64"
			analysis.RecommendedArch = alternative.environmentType
			analysis.Notes = fmt.Sprintf("Can change environment.type to %s, with an ARM64 image such as %s", alternative.environmentType, alternative.image)
			if lookupPath(instance.Attributes, []string{"environment", "fleet", "fleet_arn"}) != nil {
				analysis.Notes += ". The compute fleet has to be ARM64 as well"
			}
		} else {
			analysis.CurrentArch = "X86_64"
			analysis.ARM64Compatible = false
			analysis.Notes = fmt.Sprintf("No ARM64 equivalent of environment type %s", environmentType)
		}
	}
	return analysis
}

func isARM64EnvironmentType(environmentType string) bool {
	switch environmentType {
	case "ARM_CONTAINER", "ARM_LAMBDA_CONTAINER", "ARM_LAMBDA_MICROVM", "ARM_EC2", "MAC_ARM":
		return true
	}
	return false
}

type arm64Environment struct {
	environmentType string
	image           string
}

// The ARM64 environment types accept every on-demand compute_type of their
// x86 counterparts, so compute_type does not have to change.
// https://docs.aws.amazon.com/codebuild/latest/userguide/build-env-ref-compute-types.html
func getX86ToARM64EnvironmentMap() map[string]arm64Environment {
	return map[string]arm64Environment{
		"LINUX_CONTAINER":        {"ARM_CONTAINER", "aws/codebuild/amazonlinux-aarch64-standard:4.0"},
		"LINUX_LAMBDA_CONTAINER": {"ARM_LAMBDA_CONTAINER", "aws/codebuild/amazonlinux-aarch64-lambda-standard:python3.14"},
		"LINUX_EC2":              {"ARM_EC2", "aws/codebuild/ami/amazonlinux-arm-base:latest"},
	}
}
