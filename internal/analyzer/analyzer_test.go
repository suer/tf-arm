package analyzer

import (
	"strings"
	"testing"

	"github.com/suer/tf-arm/internal/parser"
)

func TestAnalyzeResource(t *testing.T) {
	tests := []struct {
		name         string
		resource     parser.TerraformResource
		expectedType string
		expected     func(ARM64Analysis) bool
	}{
		{
			name: "aws_instance resource",
			resource: parser.TerraformResource{
				Type: "aws_instance",
				Name: "example",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"instance_type": "t3.micro",
						},
					},
				},
			},
			expectedType: "aws_instance",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_instance" &&
					analysis.ResourceName == "example" &&
					analysis.Supported == true &&
					analysis.ARM64Compatible == true
			},
		},
		{
			name: "aws_instance with Graviton3 instance",
			resource: parser.TerraformResource{
				Type: "aws_instance",
				Name: "graviton3_example",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"instance_type": "m7g.large",
						},
					},
				},
			},
			expectedType: "aws_instance",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_instance" &&
					analysis.ResourceName == "graviton3_example" &&
					analysis.Supported == true &&
					analysis.ARM64Compatible == true &&
					analysis.AlreadyUsingARM64 == true
			},
		},
		{
			name: "aws_instance with Graviton4 instance",
			resource: parser.TerraformResource{
				Type: "aws_instance",
				Name: "graviton4_example",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"instance_type": "c8g.xlarge",
						},
					},
				},
			},
			expectedType: "aws_instance",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_instance" &&
					analysis.ResourceName == "graviton4_example" &&
					analysis.Supported == true &&
					analysis.ARM64Compatible == true &&
					analysis.AlreadyUsingARM64 == true
			},
		},
		{
			name: "aws_lambda_function resource",
			resource: parser.TerraformResource{
				Type: "aws_lambda_function",
				Name: "test_function",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"runtime": "python3.9",
						},
					},
				},
			},
			expectedType: "aws_lambda_function",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_lambda_function" &&
					analysis.ResourceName == "test_function" &&
					analysis.Supported == true
			},
		},
		{
			name: "unsupported resource type",
			resource: parser.TerraformResource{
				Type: "aws_unsupported_resource",
				Name: "test",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"some_attribute": "value",
						},
					},
				},
			},
			expectedType: "aws_unsupported_resource",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_unsupported_resource" &&
					analysis.ResourceName == "test" &&
					analysis.Supported == false &&
					analysis.ARM64Compatible == false &&
					analysis.Notes == "Resource type not supported for ARM64 compatibility check"
			},
		},
		{
			name: "aws_db_instance resource",
			resource: parser.TerraformResource{
				Type: "aws_db_instance",
				Name: "database",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"instance_class": "db.t3.micro",
						},
					},
				},
			},
			expectedType: "aws_db_instance",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_db_instance" &&
					analysis.ResourceName == "database" &&
					analysis.Supported == true
			},
		},
		{
			name: "aws_db_instance with Graviton3 instance",
			resource: parser.TerraformResource{
				Type: "aws_db_instance",
				Name: "graviton3_db",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"instance_class": "db.m7g.large",
						},
					},
				},
			},
			expectedType: "aws_db_instance",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_db_instance" &&
					analysis.ResourceName == "graviton3_db" &&
					analysis.Supported == true &&
					analysis.AlreadyUsingARM64 == true
			},
		},
		{
			name: "aws_ecs_task_definition resource",
			resource: parser.TerraformResource{
				Type: "aws_ecs_task_definition",
				Name: "task",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"runtime_platform": []any{map[string]any{"cpu_architecture": "ARM64"}},
						},
					},
				},
			},
			expectedType: "aws_ecs_task_definition",
			expected: func(analysis ARM64Analysis) bool {
				return analysis.ResourceType == "aws_ecs_task_definition" &&
					analysis.ResourceName == "task" &&
					analysis.Supported == true &&
					analysis.AlreadyUsingARM64 == true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeResource(tt.resource)

			if analysis.ResourceType != tt.expectedType {
				t.Errorf("AnalyzeResource() ResourceType = %v, want %v", analysis.ResourceType, tt.expectedType)
			}

			if analysis.FullAddress == "" {
				t.Error("AnalyzeResource() should set FullAddress")
			}

			if !tt.expected(analysis) {
				t.Errorf("AnalyzeResource() failed validation for %s", tt.name)
			}
		})
	}
}

func TestAnalyzeResource_AllSupportedTypes(t *testing.T) {
	supportedTypes := []string{
		"aws_instance",
		"aws_launch_template",
		"aws_ecs_task_definition",
		"aws_ecs_service",
		"aws_lambda_function",
		"aws_codebuild_project",
		"aws_db_instance",
		"aws_rds_cluster_instance",
		"aws_elasticache_cluster",
		"aws_memorydb_cluster",
		"aws_eks_node_group",
		"aws_emr_cluster",
		"aws_emrserverless_application",
		"aws_opensearch_domain",
		"aws_msk_cluster",
		"aws_sagemaker_endpoint_configuration",
		"aws_gamelift_fleet",
	}

	for _, resourceType := range supportedTypes {
		t.Run(resourceType, func(t *testing.T) {
			resource := parser.TerraformResource{
				Type: resourceType,
				Name: "test",
				Instances: []parser.ResourceInstance{
					{
						Attributes: map[string]interface{}{
							"test_attribute": "value",
						},
					},
				},
			}

			analysis := AnalyzeResource(resource)

			if !analysis.Supported {
				t.Errorf("AnalyzeResource() should support resource type %s", resourceType)
			}

			if analysis.ResourceType != resourceType {
				t.Errorf("AnalyzeResource() ResourceType = %v, want %v", analysis.ResourceType, resourceType)
			}

			if analysis.ResourceName != "test" {
				t.Errorf("AnalyzeResource() ResourceName = %v, want %v", analysis.ResourceName, "test")
			}

			if analysis.FullAddress == "" {
				t.Error("AnalyzeResource() should set FullAddress")
			}
		})
	}
}

func TestAnalyzeResource_WithModule(t *testing.T) {
	resource := parser.TerraformResource{
		Type:   "aws_instance",
		Name:   "example",
		Module: "module.web",
		Instances: []parser.ResourceInstance{
			{
				Attributes: map[string]interface{}{
					"instance_type": "t3.micro",
				},
			},
		},
	}

	analysis := AnalyzeResource(resource)

	expectedAddress := "module.web.aws_instance.example"
	if analysis.FullAddress != expectedAddress {
		t.Errorf("AnalyzeResource() FullAddress = %v, want %v", analysis.FullAddress, expectedAddress)
	}
}

func TestAnalyzeResource_Undetermined(t *testing.T) {
	unknown := parser.Unknown{Expr: "var.x", Causes: []string{"var.x has no value"}}
	tests := []struct {
		name         string
		resourceType string
		attributes   map[string]any
		undetermined bool
		using        bool
	}{
		{"unknown value", "aws_instance", map[string]any{"instance_type": unknown}, true, false},
		{"required attribute missing", "aws_instance", map[string]any{}, true, false},
		{"optional attribute missing", "aws_lambda_function", map[string]any{}, false, false},
		{"unknown list element", "aws_lambda_function", map[string]any{"architectures": []any{unknown}}, true, false},
		{"unknown nested value", "aws_msk_cluster", map[string]any{"broker_node_group_info": []any{map[string]any{"instance_type": unknown}}}, true, false},
		{"unknown block", "aws_msk_cluster", map[string]any{"broker_node_group_info": unknown}, true, false},
		{"known attribute decides first", "aws_eks_node_group", map[string]any{"instance_types": []any{"m5.large"}, "ami_type": unknown}, false, false},
		{"other attribute shows ARM64", "aws_eks_node_group", map[string]any{"instance_types": unknown, "ami_type": "AL2_ARM_64"}, false, true},
		{"ECS service without launch type", "aws_ecs_service", map[string]any{}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeResource(parser.TerraformResource{
				Type: tt.resourceType, Name: "x",
				Instances: []parser.ResourceInstance{{Attributes: tt.attributes}},
			})
			if analysis.Undetermined != tt.undetermined || analysis.AlreadyUsingARM64 != tt.using {
				t.Errorf("got %+v", analysis)
			}
			if tt.undetermined && (analysis.ARM64Compatible || analysis.Notes == "") {
				t.Errorf("undetermined resource should not be compatible and should have a reason: %+v", analysis)
			}
		})
	}
}

func TestAnalyzeResource_Estimated(t *testing.T) {
	analyze := func(instanceType any) ARM64Analysis {
		return AnalyzeResource(parser.TerraformResource{
			Type: "aws_instance", Name: "x",
			Instances: []parser.ResourceInstance{{
				Attributes:  map[string]any{"instance_type": instanceType},
				Assumptions: []string{`var.env = ""`},
			}},
		})
	}

	estimated := analyze("t3.micro")
	if !estimated.Estimated || !estimated.ARM64Compatible || !strings.HasSuffix(estimated.Notes, `(estimated, assuming var.env = "")`) {
		t.Errorf("got %+v", estimated)
	}
	if undetermined := analyze(parser.Unknown{Expr: "var.x"}); undetermined.Estimated || !undetermined.Undetermined {
		t.Errorf("undetermined resource should not be estimated: %+v", undetermined)
	}
}

func TestAnalyzeInstances(t *testing.T) {
	resource := func(types ...string) parser.TerraformResource {
		r := parser.TerraformResource{Type: "aws_instance", Name: "x"}
		for i, instanceType := range types {
			r.Instances = append(r.Instances, parser.ResourceInstance{
				Key:        []string{"[0]", "[1]"}[i],
				Attributes: map[string]any{"instance_type": instanceType},
			})
		}
		return r
	}

	same := AnalyzeInstances(resource("t3.micro", "t3.micro"))
	if len(same) != 1 || same[0].FullAddress != "aws_instance.x" {
		t.Errorf("identical instances should be combined: %+v", same)
	}

	different := AnalyzeInstances(resource("t4g.micro", "t3.micro"))
	if len(different) != 2 || different[0].FullAddress != "aws_instance.x[0]" || !different[0].AlreadyUsingARM64 || different[1].AlreadyUsingARM64 {
		t.Errorf("different instances should be separate: %+v", different)
	}
}

func TestAttributeUses_CoverSupportedTypes(t *testing.T) {
	for resourceType := range UsedAttributes() {
		if !AnalyzeResource(parser.TerraformResource{Type: resourceType}).Supported {
			t.Errorf("%s has attribute uses but no analyzer", resourceType)
		}
	}
	if len(UsedAttributes()) != 18 {
		t.Errorf("got %d resource types, want 18", len(UsedAttributes()))
	}
}
