package reporter

import (
	"fmt"
	"strings"

	"github.com/suer/tf-arm/internal/analyzer"
)

type Reporter struct{}

func New() *Reporter {
	return &Reporter{}
}

func (r *Reporter) PrintAnalysis(analysis analyzer.ARM64Analysis) {
	fmt.Printf("Resource: %s\n", analysis.FullAddress)
	if analysis.Location != "" {
		fmt.Printf("  Location: %s\n", analysis.Location)
	}
	fmt.Printf("  Current Architecture: %s\n", analysis.CurrentArch)
	if analysis.Undetermined {
		fmt.Println("  ARM64 Compatible: undetermined")
	} else if analysis.Estimated {
		fmt.Printf("  ARM64 Compatible: %v (estimated)\n", analysis.ARM64Compatible)
	} else {
		fmt.Printf("  ARM64 Compatible: %v\n", analysis.ARM64Compatible)
	}
	if analysis.ARM64Compatible && analysis.RecommendedArch != "" {
		fmt.Printf("  Recommended: %s\n", analysis.RecommendedArch)
	}
	fmt.Printf("  Notes: %s\n", analysis.Notes)
	fmt.Println()
}

func (r *Reporter) PrintSummary(totalAnalyzed, arm64Compatible, nonArm64Compatible, undetermined, estimated int) {
	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("Analysis Summary:\n")
	fmt.Printf("  Total analyzed resources: %d\n", totalAnalyzed)
	fmt.Printf("  ARM64 compatible resources: %d\n", arm64Compatible)
	fmt.Printf("  Resources already using ARM64: %d\n", arm64Compatible-nonArm64Compatible)
	fmt.Printf("  Resources that can migrate to ARM64: %d\n", nonArm64Compatible)
	fmt.Printf("  Undetermined resources: %d\n", undetermined)
	if estimated > 0 {
		fmt.Printf("  Estimated resources (included above): %d\n", estimated)
	}
	if arm64Compatible > 0 {
		fmt.Printf("  Percentage of ARM64-capable resources using ARM64: %.1f%%\n", float64(arm64Compatible-nonArm64Compatible)/float64(arm64Compatible)*100)
	}
}

func (r *Reporter) PrintHeader(resourceCount int) {
	fmt.Printf("Found %d resources\n", resourceCount)
	fmt.Println(strings.Repeat("=", 80))
}

func (r *Reporter) PrintWarnings(warnings []string) {
	if len(warnings) == 0 {
		return
	}
	fmt.Println("Warnings:")
	for _, warning := range warnings {
		fmt.Printf("  %s\n", warning)
	}
	fmt.Println()
}
