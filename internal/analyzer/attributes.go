package analyzer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/suer/tf-arm/internal/parser"
)

type attributeUse struct {
	// paths are in order of priority: the first one that is set decides the
	// architecture.
	paths []string
	// required means that nothing can be concluded when no path is set.
	required bool
	// details are read for the notes only and never decide the architecture.
	details []string
}

var attributeUses = map[string]attributeUse{
	"aws_instance":                         {paths: []string{"instance_type"}, required: true},
	"aws_launch_template":                  {paths: []string{"instance_type"}, required: true},
	"aws_ecs_task_definition":              {paths: []string{"runtime_platform.cpu_architecture"}},
	"aws_ecs_service":                      {paths: []string{"launch_type", "capacity_provider_strategy.capacity_provider"}},
	"aws_lambda_function":                  {paths: []string{"architectures"}},
	"aws_codebuild_project":                {paths: []string{"environment.type"}, required: true, details: []string{"environment.fleet.fleet_arn"}},
	"aws_db_instance":                      {paths: []string{"instance_class"}, required: true},
	"aws_rds_cluster":                      {paths: []string{"db_cluster_instance_class"}},
	"aws_rds_cluster_instance":             {paths: []string{"instance_class"}, required: true},
	"aws_elasticache_cluster":              {paths: []string{"node_type"}, required: true},
	"aws_memorydb_cluster":                 {paths: []string{"node_type"}, required: true},
	"aws_eks_node_group":                   {paths: []string{"instance_types", "ami_type"}},
	"aws_emr_cluster":                      {paths: []string{"master_instance_group.instance_type"}, required: true},
	"aws_emrserverless_application":        {paths: []string{"architecture"}},
	"aws_opensearch_domain":                {paths: []string{"cluster_config.instance_type"}, required: true},
	"aws_msk_cluster":                      {paths: []string{"broker_node_group_info.instance_type"}, required: true},
	"aws_sagemaker_endpoint_configuration": {paths: []string{"production_variants.instance_type"}, required: true},
	"aws_gamelift_fleet":                   {paths: []string{"ec2_instance_type"}, required: true},
}

// UsedAttributes returns the attribute paths that the analyzers read for each
// supported resource type.
func UsedAttributes() map[string][]string {
	used := make(map[string][]string, len(attributeUses))
	for resourceType, use := range attributeUses {
		used[resourceType] = slices.Concat(use.paths, use.details)
	}
	return used
}

// undeterminedReason explains why the attributes do not reveal the
// architecture, or returns an empty string if they do.
func undeterminedReason(resourceType string, attributes map[string]any) string {
	use := attributeUses[resourceType]
	for _, path := range use.paths {
		value := lookupPath(attributes, strings.Split(path, "."))
		if unknown, ok := value.(parser.Unknown); ok {
			return fmt.Sprintf("Cannot determine %s: %s", path, unknown)
		}
		if value != nil {
			return ""
		}
	}
	if use.required {
		return fmt.Sprintf("%s is not set in the configuration", strings.Join(use.paths, " or "))
	}
	return ""
}

func lookupPath(value any, steps []string) any {
	if list, ok := value.([]any); ok && len(list) > 0 {
		return lookupPath(list[0], steps)
	}
	if len(steps) == 0 {
		return value
	}
	if attributes, ok := value.(map[string]any); ok {
		return lookupPath(attributes[steps[0]], steps[1:])
	}
	return value
}
