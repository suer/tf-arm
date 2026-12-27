package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/suer/tf-arm/internal/analyzer"
	"github.com/suer/tf-arm/internal/parser"
	"github.com/suer/tf-arm/internal/reporter"
)

var version = "dev"
var showVersion bool
var outputFormat string
var exitCode int
var varFiles []string
var vars []string

type JSONOutput struct {
	Summary struct {
		TotalAnalyzed      int     `json:"total_analyzed"`
		ARM64Compatible    int     `json:"arm64_compatible"`
		Migrateable        int     `json:"migrateable"`
		Undetermined       int     `json:"undetermined"`
		Estimated          int     `json:"estimated"`
		CompatibilityRate  float64 `json:"compatibility_rate"`
		MigrateablePercent float64 `json:"migrateable_percent"`
	} `json:"summary"`
	Resources []analyzer.ARM64Analysis `json:"resources"`
	Warnings  []string                 `json:"warnings,omitempty"`
}

var rootCmd = &cobra.Command{
	Use:   "tf-arm [directory]",
	Short: "Terraform ARM64 Analyzer",
	Long: `tf-arm analyzes Terraform configuration files to identify AWS resources
that can be migrated to ARM64 architecture for cost optimization.

It reads the *.tf files of the root module in the given directory (default: the
current directory) and the modules it calls. No state file, credentials or
"terraform plan" are needed.

Supported AWS Services:
  - Amazon EC2 (aws_instance, aws_launch_template)
  - AWS Lambda (aws_lambda_function)
  - Amazon ECS (aws_ecs_task_definition, aws_ecs_service)
  - Amazon RDS (aws_db_instance, aws_rds_cluster, aws_rds_cluster_instance)
  - Amazon ElastiCache (aws_elasticache_cluster)
  - Amazon MemoryDB (aws_memorydb_cluster)
  - Amazon EKS (aws_eks_node_group)
  - Amazon EMR (aws_emr_cluster, aws_emrserverless_application)
  - Amazon OpenSearch (aws_opensearch_domain)
  - Amazon MSK (aws_msk_cluster)
  - AWS CodeBuild (aws_codebuild_project)
  - Amazon SageMaker (aws_sagemaker_endpoint_configuration)
  - Amazon GameLift (aws_gamelift_fleet)`,
	Args: cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if showVersion {
			fmt.Printf("tf-arm version %s\n", version)
			return
		}

		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}
		migrateableCount, err := analyzeDirectory(dir, outputFormat, parser.Options{VarFiles: varFiles, Vars: vars})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if exitCode != 0 && migrateableCount > 0 {
			os.Exit(exitCode)
		}
	},
}

func init() {
	rootCmd.Flags().BoolVarP(&showVersion, "version", "v", false, "Show version information")
	rootCmd.Flags().StringVarP(&outputFormat, "format", "f", "text", "Output format (text or json)")
	rootCmd.Flags().StringArrayVar(&varFiles, "var-file", nil, "Load variable values from a .tfvars file (can be repeated)")
	rootCmd.Flags().StringArrayVar(&vars, "var", nil, "Set a variable as name=value (can be repeated)")
	rootCmd.Flags().IntVar(&exitCode, "exit-code", 0, "Exit with specified code when ARM64 compatible resources are found")
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func canMigrateToARM64(analysis analyzer.ARM64Analysis) bool {
	return analysis.ARM64Compatible && !analysis.AlreadyUsingARM64
}

func calculateMigrateablePercent(migrateableCount, arm64CompatibleCount int) float64 {
	if arm64CompatibleCount == 0 {
		return 0
	}
	return float64(migrateableCount) / float64(arm64CompatibleCount) * 100
}

func analyzeDirectory(dir, format string, opts parser.Options) (migrateableCount int, err error) {
	opts.Attributes = analyzer.UsedAttributes()
	config, err := parser.ParseDirectory(dir, opts)
	if err != nil {
		return 0, fmt.Errorf("failed to read Terraform configuration: %w", err)
	}

	var arm64CompatibleCount int
	var undeterminedCount int
	var estimatedCount int
	analyses := []analyzer.ARM64Analysis{}

	for _, resource := range config.Resources {
		for _, analysis := range analyzer.AnalyzeInstances(resource) {
			if !analysis.Supported {
				continue
			}
			analyses = append(analyses, analysis)

			if analysis.Undetermined {
				undeterminedCount++
			}
			if analysis.Estimated {
				estimatedCount++
			}
			if analysis.ARM64Compatible {
				arm64CompatibleCount++
			}
			if canMigrateToARM64(analysis) {
				migrateableCount++
			}
		}
	}

	if format == "json" {
		output := JSONOutput{
			Resources: analyses,
			Warnings:  config.Warnings,
		}
		output.Summary.TotalAnalyzed = len(analyses)
		output.Summary.ARM64Compatible = arm64CompatibleCount
		output.Summary.Migrateable = migrateableCount
		output.Summary.Undetermined = undeterminedCount
		output.Summary.Estimated = estimatedCount
		if determined := len(analyses) - undeterminedCount; determined > 0 {
			output.Summary.CompatibilityRate = float64(arm64CompatibleCount) / float64(determined) * 100
		}
		output.Summary.MigrateablePercent = calculateMigrateablePercent(migrateableCount, arm64CompatibleCount)

		jsonData, err := json.Marshal(output)
		if err != nil {
			return 0, fmt.Errorf("failed to marshal JSON: %w", err)
		}
		fmt.Println(string(jsonData))
		return migrateableCount, nil
	}

	fmt.Println("tf-arm: Terraform ARM64 Analyzer")
	fmt.Printf("Analyzing Terraform configuration: %s\n", dir)
	fmt.Println("")

	rep := reporter.New()
	rep.PrintHeader(len(config.Resources))
	for _, analysis := range analyses {
		rep.PrintAnalysis(analysis)
	}
	rep.PrintWarnings(config.Warnings)
	rep.PrintSummary(len(analyses), arm64CompatibleCount, migrateableCount, undeterminedCount, estimatedCount)
	return migrateableCount, nil
}
