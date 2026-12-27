package analyzer

import (
	"strings"
	"testing"

	"github.com/suer/tf-arm/internal/parser"
)

func analyzeCodeBuild(environment map[string]any) ARM64Analysis {
	return AnalyzeResource(parser.TerraformResource{
		Type: "aws_codebuild_project", Name: "x",
		Instances: []parser.ResourceInstance{{
			Attributes: map[string]any{"environment": []any{environment}},
		}},
	})
}

func TestCodeBuildAnalyzer_EnvironmentType(t *testing.T) {
	tests := []struct {
		environmentType string
		using           bool
		compatible      bool
		recommended     string
		notes           string
	}{
		{"ARM_CONTAINER", true, true, "ARM64", "Already using ARM64"},
		{"ARM_LAMBDA_CONTAINER", true, true, "ARM64", "Already using ARM64"},
		{"ARM_LAMBDA_MICROVM", true, true, "ARM64", "Already using ARM64"},
		{"ARM_EC2", true, true, "ARM64", "Already using ARM64"},
		{"MAC_ARM", true, true, "ARM64", "Already using ARM64"},
		{"LINUX_CONTAINER", false, true, "ARM_CONTAINER", "aws/codebuild/amazonlinux-aarch64-standard:"},
		{"LINUX_LAMBDA_CONTAINER", false, true, "ARM_LAMBDA_CONTAINER", "aws/codebuild/amazonlinux-aarch64-lambda-standard:"},
		{"LINUX_EC2", false, true, "ARM_EC2", "aws/codebuild/ami/amazonlinux-arm-base:"},
		{"LINUX_GPU_CONTAINER", false, false, "", "LINUX_GPU_CONTAINER"},
		{"WINDOWS_SERVER_2022_CONTAINER", false, false, "", "WINDOWS_SERVER_2022_CONTAINER"},
		{"WINDOWS_EC2", false, false, "", "WINDOWS_EC2"},
	}
	for _, tt := range tests {
		t.Run(tt.environmentType, func(t *testing.T) {
			analysis := analyzeCodeBuild(map[string]any{"type": tt.environmentType})
			if analysis.AlreadyUsingARM64 != tt.using || analysis.ARM64Compatible != tt.compatible ||
				analysis.RecommendedArch != tt.recommended || !strings.Contains(analysis.Notes, tt.notes) {
				t.Errorf("got %+v", analysis)
			}
			if strings.Contains(analysis.Notes, "fleet") {
				t.Errorf("notes should not mention a fleet: %s", analysis.Notes)
			}
		})
	}
}

func TestCodeBuildAnalyzer_Fleet(t *testing.T) {
	analysis := analyzeCodeBuild(map[string]any{
		"type":  "LINUX_CONTAINER",
		"fleet": []any{map[string]any{"fleet_arn": parser.Unknown{Expr: "aws_codebuild_fleet.x.arn"}}},
	})
	if analysis.Undetermined || !strings.Contains(analysis.Notes, "fleet has to be ARM64") {
		t.Errorf("got %+v", analysis)
	}
}

func TestCodeBuildAnalyzer_Undetermined(t *testing.T) {
	for name, environment := range map[string]map[string]any{
		"unknown type": {"type": parser.Unknown{Expr: "var.x"}},
		"missing type": {},
		"only fleet":   {"fleet": []any{map[string]any{"fleet_arn": "arn"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if analysis := analyzeCodeBuild(environment); !analysis.Undetermined {
				t.Errorf("got %+v", analysis)
			}
		})
	}
}
