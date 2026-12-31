package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suer/tf-arm/internal/analyzer"
	"github.com/suer/tf-arm/internal/parser"
)

func TestCanMigrateToARM64(t *testing.T) {
	tests := []struct {
		name     string
		analysis analyzer.ARM64Analysis
		expected bool
	}{
		{
			name: "can migrate - ARM64 compatible but not using ARM64",
			analysis: analyzer.ARM64Analysis{
				ARM64Compatible:   true,
				AlreadyUsingARM64: false,
			},
			expected: true,
		},
		{
			name: "cannot migrate - already using ARM64",
			analysis: analyzer.ARM64Analysis{
				ARM64Compatible:   true,
				AlreadyUsingARM64: true,
			},
			expected: false,
		},
		{
			name: "cannot migrate - not ARM64 compatible",
			analysis: analyzer.ARM64Analysis{
				ARM64Compatible:   false,
				AlreadyUsingARM64: false,
			},
			expected: false,
		},
		{
			name: "cannot migrate - not compatible and already using ARM64",
			analysis: analyzer.ARM64Analysis{
				ARM64Compatible:   false,
				AlreadyUsingARM64: true,
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := canMigrateToARM64(tt.analysis)
			if result != tt.expected {
				t.Errorf("canMigrateToARM64() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestCalculateMigrateablePercent(t *testing.T) {
	tests := []struct {
		name                 string
		migrateableCount     int
		arm64CompatibleCount int
		expected             float64
	}{
		{
			name:                 "normal calculation",
			migrateableCount:     4,
			arm64CompatibleCount: 6,
			expected:             66.0,
		},
		{
			name:                 "all migrateable",
			migrateableCount:     5,
			arm64CompatibleCount: 5,
			expected:             100.0,
		},
		{
			name:                 "none migrateable",
			migrateableCount:     0,
			arm64CompatibleCount: 3,
			expected:             0.0,
		},
		{
			name:                 "zero ARM64 compatible",
			migrateableCount:     0,
			arm64CompatibleCount: 0,
			expected:             0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calculateMigrateablePercent(tt.migrateableCount, tt.arm64CompatibleCount)
			if int(result) != int(tt.expected) {
				t.Errorf("calculateMigrateablePercent() = %v (int: %d), want %v (int: %d)", result, int(result), tt.expected, int(tt.expected))
			}
		})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(content), 0644); err != nil {
		t.Fatalf("Failed to write configuration: %v", err)
	}
	return dir
}

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	oldStdout := os.Stdout
	defer func() { os.Stdout = oldStdout }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	output := make(chan string)
	go func() {
		data, _ := io.ReadAll(r)
		output <- string(data)
	}()
	run()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return <-output
}

const testConfig = `
variable "unset" {}

resource "aws_instance" "example" {
  instance_type = "t3.micro"
}

resource "aws_instance" "arm_example" {
  instance_type = "t4g.micro"
}

resource "aws_instance" "unknown_example" {
  instance_type = var.unset
}

resource "aws_vpc" "main" {}
`

func TestAnalyzeDirectory_JSONOutput(t *testing.T) {
	dir := writeConfig(t, testConfig)
	var migrateable int
	var err error
	output := captureStdout(t, func() {
		migrateable, err = analyzeDirectory(dir, "json", parser.Options{})
	})
	if err != nil {
		t.Fatalf("analyzeDirectory() error = %v", err)
	}
	if migrateable != 1 {
		t.Errorf("Expected 1 migrateable resource, got %d", migrateable)
	}

	var got JSONOutput
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("Failed to parse JSON output: %v", err)
	}
	if s := got.Summary; s.TotalAnalyzed != 3 || s.ARM64Compatible != 2 || s.Migrateable != 1 || s.Undetermined != 1 || s.CompatibilityRate != 100 {
		t.Errorf("Unexpected summary: %+v", s)
	}
	if len(got.Resources) != 3 {
		t.Errorf("Expected 3 resources, got %d", len(got.Resources))
	}
}

func TestAnalyzeDirectory_TextOutput(t *testing.T) {
	dir := writeConfig(t, testConfig)
	output := captureStdout(t, func() {
		if _, err := analyzeDirectory(dir, "text", parser.Options{}); err != nil {
			t.Errorf("analyzeDirectory() error = %v", err)
		}
	})

	for _, expected := range []string{
		"tf-arm: Terraform ARM64 Analyzer",
		"Analyzing Terraform configuration: " + dir,
		"Found 4 resources",
		"Resource: aws_instance.example",
		"main.tf:4",
		"ARM64 Compatible: undetermined",
		"Cannot determine instance_type: var.unset (var.unset has no value)",
		"Undetermined resources: 1",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, but it didn't. Output: %s", expected, output)
		}
	}
}

func TestAnalyzeDirectory_Error(t *testing.T) {
	if _, err := analyzeDirectory(t.TempDir(), "text", parser.Options{}); err == nil {
		t.Error("Expected an error for a directory without configuration files")
	}
}
