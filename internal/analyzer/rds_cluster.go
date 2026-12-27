package analyzer

import (
	"slices"
	"strings"

	"github.com/suer/tf-arm/internal/parser"
)

const serverlessInstanceClass = "db.serverless"

// RDSClusterAnalyzer handles Multi-AZ DB clusters, whose instance class is set
// on the cluster itself.
type RDSClusterAnalyzer struct{}

func (a *RDSClusterAnalyzer) SupportedType() string {
	return "aws_rds_cluster"
}

func (a *RDSClusterAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	return analyzeClusterInstanceClass(resource, "db_cluster_instance_class")
}

type RDSClusterInstanceAnalyzer struct{}

func (a *RDSClusterInstanceAnalyzer) SupportedType() string {
	return "aws_rds_cluster_instance"
}

func (a *RDSClusterInstanceAnalyzer) Analyze(resource parser.TerraformResource) ARM64Analysis {
	return analyzeClusterInstanceClass(resource, "instance_class")
}

// hasNoInstanceClass reports whether the resource is an Aurora cluster, which
// has no processor of its own: its aws_rds_cluster_instance resources do.
func hasNoInstanceClass(cluster parser.TerraformResource) bool {
	return slices.ContainsFunc(cluster.Instances, func(instance parser.ResourceInstance) bool {
		return instance.Attributes["db_cluster_instance_class"] == nil
	})
}

func analyzeClusterInstanceClass(resource parser.TerraformResource, attribute string) ARM64Analysis {
	analysis := ARM64Analysis{
		ResourceType: resource.Type,
		ResourceName: resource.Name,
		CurrentArch:  "X86_64",
	}

	for _, instance := range resource.Instances {
		instanceClass, ok := instance.Attributes[attribute].(string)
		if !ok {
			continue
		}

		if instanceClass == serverlessInstanceClass {
			analysis.Undetermined = true
			analysis.Notes = "AWS chooses the processor of db.serverless, and it cannot be configured"
			continue
		}

		alternative := clusterARM64Alternative(instanceClass)
		setInstanceTypeResult(&analysis, "instance class", instanceClass, alternative)
		if analysis.CurrentArch == "X86_64" && alternative == "" {
			analysis.Notes = "No ARM64 instance class of the same size available"
		}
	}
	return analysis
}

// clusterARM64Alternative returns the ARM64 instance class of the same size, or
// an empty string. Clusters support fewer instance classes than aws_db_instance:
// https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/Concepts.DBInstanceClass.SupportAurora.html
// https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/multi-az-db-clusters-concepts.html
func clusterARM64Alternative(instanceClass string) string {
	family, size, _ := strings.Cut(strings.TrimPrefix(instanceClass, "db."), ".")

	var candidates []string
	switch family {
	case "t2", "t3":
		candidates = []string{"t4g"}
	case "r4", "r5", "r6i", "r7i":
		candidates = []string{"r7g", "r8g"}
	case "r8i", "r8a":
		candidates = []string{"r8g"}
	case "m5d", "m6id", "m6idn":
		candidates = []string{"m8gd"}
	case "r5d", "r6id", "r6idn":
		candidates = []string{"r8gd"}
	}

	upTo16xlarge := []string{"large", "xlarge", "2xlarge", "4xlarge", "8xlarge", "12xlarge", "16xlarge"}
	upTo48xlarge := append(slices.Clone(upTo16xlarge), "24xlarge", "48xlarge")
	sizes := map[string][]string{
		"t4g":  {"medium", "large"},
		"r7g":  upTo16xlarge,
		"r8g":  upTo48xlarge,
		"m8gd": upTo48xlarge,
		"r8gd": upTo48xlarge,
	}
	for _, candidate := range candidates {
		if slices.Contains(sizes[candidate], size) {
			return "db." + candidate + "." + size
		}
	}
	return ""
}
