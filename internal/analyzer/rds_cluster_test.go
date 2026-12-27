package analyzer

import (
	"testing"

	"github.com/suer/tf-arm/internal/parser"
)

func analyzeAttributes(resourceType string, attributes map[string]any) ARM64Analysis {
	return AnalyzeResource(parser.TerraformResource{
		Type: resourceType, Name: "x",
		Instances: []parser.ResourceInstance{{Attributes: attributes}},
	})
}

func TestAnalyzeResource_RDSClusterInstance(t *testing.T) {
	tests := []struct {
		instanceClass string
		arch          string
		recommended   string
	}{
		{"db.t4g.medium", "ARM64", "ARM64"},
		{"db.r6gd.xlarge", "ARM64", "ARM64"},
		{"db.r8g.48xlarge", "ARM64", "ARM64"},
		{"db.x2g.large", "ARM64", "ARM64"},
		{"db.t3.medium", "X86_64", "db.t4g.medium"},
		{"db.r5.large", "X86_64", "db.r7g.large"},
		{"db.r5.24xlarge", "X86_64", "db.r8g.24xlarge"},
		{"db.r8a.large", "X86_64", "db.r8g.large"},
		{"db.r6id.24xlarge", "X86_64", "db.r8gd.24xlarge"},
		{"db.t3.small", "X86_64", ""},
		{"db.r6i.32xlarge", "X86_64", ""},
	}
	for _, tt := range tests {
		t.Run(tt.instanceClass, func(t *testing.T) {
			analysis := analyzeAttributes("aws_rds_cluster_instance", map[string]any{"instance_class": tt.instanceClass})
			if analysis.CurrentArch != tt.arch || analysis.RecommendedArch != tt.recommended ||
				analysis.ARM64Compatible != (tt.recommended != "") ||
				analysis.AlreadyUsingARM64 != (tt.arch == "ARM64") || analysis.Undetermined {
				t.Errorf("got %+v", analysis)
			}
		})
	}
}

func TestAnalyzeResource_AuroraServerless(t *testing.T) {
	analysis := analyzeAttributes("aws_rds_cluster_instance", map[string]any{"instance_class": "db.serverless"})
	if !analysis.Undetermined || analysis.ARM64Compatible || analysis.CurrentArch != "Unknown" || analysis.Notes == "" {
		t.Errorf("got %+v", analysis)
	}
}

func TestAnalyzeResource_RDSCluster(t *testing.T) {
	if aurora := analyzeAttributes("aws_rds_cluster", map[string]any{}); aurora.Supported {
		t.Errorf("Aurora cluster should be left to its instances: %+v", aurora)
	}

	multiAZ := analyzeAttributes("aws_rds_cluster", map[string]any{"db_cluster_instance_class": "db.m5d.xlarge"})
	if !multiAZ.Supported || multiAZ.RecommendedArch != "db.m8gd.xlarge" {
		t.Errorf("got %+v", multiAZ)
	}

	unknown := analyzeAttributes("aws_rds_cluster", map[string]any{"db_cluster_instance_class": parser.Unknown{Expr: "var.x"}})
	if !unknown.Supported || !unknown.Undetermined {
		t.Errorf("got %+v", unknown)
	}
}
