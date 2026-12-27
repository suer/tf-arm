package analyzer

import "github.com/suer/tf-arm/internal/parser"

type ARM64Analysis struct {
	ResourceType      string
	ResourceName      string
	FullAddress       string
	CurrentArch       string
	ARM64Compatible   bool
	AlreadyUsingARM64 bool
	RecommendedArch   string
	Notes             string
	Supported         bool
	// Undetermined means that the configuration alone does not reveal the
	// architecture. Notes has the reason.
	Undetermined bool
	Location     string
}

type Analyzer interface {
	Analyze(resource parser.TerraformResource) ARM64Analysis
	SupportedType() string
}

func AnalyzeResource(resource parser.TerraformResource) ARM64Analysis {
	var analyzer Analyzer

	switch resource.Type {
	case "aws_instance":
		analyzer = &EC2Analyzer{}
	case "aws_launch_template":
		analyzer = &LaunchTemplateAnalyzer{}
	case "aws_ecs_task_definition":
		analyzer = &ECSAnalyzer{}
	case "aws_ecs_service":
		analyzer = &FargateAnalyzer{}
	case "aws_lambda_function":
		analyzer = &LambdaAnalyzer{}
	case "aws_codebuild_project":
		analyzer = &CodeBuildAnalyzer{}
	case "aws_db_instance":
		analyzer = &RDSAnalyzer{}
	case "aws_rds_cluster":
		analyzer = &AuroraAnalyzer{}
	case "aws_elasticache_cluster":
		analyzer = &ElastiCacheAnalyzer{}
	case "aws_memorydb_cluster":
		analyzer = &MemoryDBAnalyzer{}
	case "aws_eks_node_group":
		analyzer = &EKSAnalyzer{}
	case "aws_emr_cluster":
		analyzer = &EMRAnalyzer{}
	case "aws_emrserverless_application":
		analyzer = &EMRServerlessAnalyzer{}
	case "aws_opensearch_domain":
		analyzer = &OpenSearchAnalyzer{}
	case "aws_msk_cluster":
		analyzer = &MSKAnalyzer{}
	case "aws_sagemaker_endpoint_configuration":
		analyzer = &SageMakerAnalyzer{}
	case "aws_gamelift_fleet":
		analyzer = &GameLiftAnalyzer{}
	default:
		return ARM64Analysis{
			ResourceType:    resource.Type,
			ResourceName:    resource.Name,
			FullAddress:     resource.GetFullAddress(),
			ARM64Compatible: false,
			Notes:           "Resource type not supported for ARM64 compatibility check",
			Supported:       false,
		}
	}

	analysis := analyzer.Analyze(resource)
	analysis.FullAddress = resource.GetFullAddress()
	analysis.Supported = true
	analysis.Location = resource.Location

	if !analysis.AlreadyUsingARM64 {
		for _, instance := range resource.Instances {
			if reason := undeterminedReason(resource.Type, instance.Attributes); reason != "" {
				analysis.Undetermined = true
				analysis.Notes = reason
				break
			}
		}
	}
	if analysis.Undetermined {
		analysis.CurrentArch = "Unknown"
		analysis.RecommendedArch = ""
		analysis.ARM64Compatible = false
	}
	return analysis
}

// AnalyzeInstances analyzes each instance of the resource, and combines them
// into one result when they do not differ.
func AnalyzeInstances(resource parser.TerraformResource) []ARM64Analysis {
	if len(resource.Instances) <= 1 {
		return []ARM64Analysis{AnalyzeResource(resource)}
	}

	combined := AnalyzeResource(resource)
	analyses := make([]ARM64Analysis, 0, len(resource.Instances))
	differ := false
	for _, instance := range resource.Instances {
		single := resource
		single.Instances = []parser.ResourceInstance{instance}
		analysis := AnalyzeResource(single)
		differ = differ || analysis != combined
		analysis.FullAddress += instance.Key
		analyses = append(analyses, analysis)
	}
	if !differ {
		return []ARM64Analysis{combined}
	}
	return analyses
}
