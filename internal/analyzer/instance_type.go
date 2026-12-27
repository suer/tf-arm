package analyzer

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type architecture int

const (
	architectureUnknown architecture = iota
	architectureARM64
	architectureX86
)

// The letter after the generation number is the processor: g for Graviton, i for
// Intel and a for AMD.
// https://docs.aws.amazon.com/ec2/latest/instancetypes/instance-type-names.html
var (
	gravitonFamily   = regexp.MustCompile(`^[a-z]+[0-9]+g[a-z]*$`)
	intelOrAMDFamily = regexp.MustCompile(`^[a-z]+[0-9]+[ia][a-z]*(-[a-z0-9]+)?$`)
	appleFamily      = regexp.MustCompile(`^(mac2(-[a-z0-9]+)?|mac-m[a-z0-9]+)$`)
	highMemoryFamily = regexp.MustCompile(`^u-[0-9]+tb1$`)
)

// ARM64 families whose name does not tell the processor. AWS documents or1 as
// Graviton, but does not document the processor of or2, om2 and oi2.
var otherARM64Families = []string{"a1", "p6e-gb200", "p7-verarubin", "p7n-verarubin", "or1"}

// x86 families whose name does not tell the processor. A family that is not
// listed is reported as undetermined instead of being taken for x86.
var otherX86Families = []string{
	"c1", "c3", "c4", "c5", "c5d", "c5n", "cc2", "cr1",
	"d2", "d3", "d3en", "dl1", "dl2q",
	"f1", "f2",
	"g2", "g3", "g3s", "g4dn", "g5", "g6", "g6e", "g6f", "g7", "g7e", "gr6", "gr6f",
	"h1", "hs1",
	"i2", "i3", "i3en", "inf1", "inf2",
	"m1", "m2", "m3", "m4", "m5", "m5d", "m5dn", "m5n", "m5zn", "mac1",
	"p2", "p3", "p3dn", "p4d", "p4de", "p5", "p5e", "p5en", "p6-b200", "p6-b300", "p7-rubin",
	"r3", "r4", "r5", "r5b", "r5d", "r5dn", "r5n",
	"t1", "t2", "t3", "trn1", "trn1n", "trn2", "trn2u", "trn3",
	"vt1", "x1", "x1e", "x2m", "z1d",
}

// splitInstanceType splits names such as m7g.large, db.m7g.large and
// m7g.large.search into the family and the size.
func splitInstanceType(instanceType string) (family, size string) {
	for _, prefix := range []string{"db.", "cache.", "ml.", "kafka.", "express."} {
		instanceType = strings.TrimPrefix(instanceType, prefix)
	}
	family, size, _ = strings.Cut(strings.TrimSuffix(instanceType, ".search"), ".")
	return family, size
}

func architectureOf(instanceType string) architecture {
	family, size := splitInstanceType(instanceType)
	switch {
	case size == "":
		return architectureUnknown
	case gravitonFamily.MatchString(family), appleFamily.MatchString(family), slices.Contains(otherARM64Families, family):
		return architectureARM64
	case intelOrAMDFamily.MatchString(family), highMemoryFamily.MatchString(family), slices.Contains(otherX86Families, family):
		return architectureX86
	}
	return architectureUnknown
}

// setInstanceTypeResult fills in the analysis of an instance type. The kind is
// what the service calls it, such as "instance class", and the alternative is
// the ARM64 instance type to migrate to, or an empty string.
func setInstanceTypeResult(analysis *ARM64Analysis, kind, instanceType, alternative string) {
	switch architectureOf(instanceType) {
	case architectureARM64:
		analysis.CurrentArch = "ARM64"
		analysis.RecommendedArch = "ARM64"
		analysis.ARM64Compatible = true
		analysis.AlreadyUsingARM64 = true
		analysis.Notes = "Already using ARM64 " + kind
	case architectureUnknown:
		analysis.CurrentArch = "Unknown"
		analysis.Undetermined = true
		analysis.Notes = fmt.Sprintf("Cannot tell the architecture of %s %q", kind, instanceType)
	case architectureX86:
		analysis.CurrentArch = "X86_64"
		if alternative == "" {
			analysis.Notes = fmt.Sprintf("No ARM64 compatible %s available", kind)
			return
		}
		analysis.ARM64Compatible = true
		analysis.RecommendedArch = alternative
		analysis.Notes = fmt.Sprintf("Can migrate to ARM64 %s %s", kind, alternative)

		_, size := splitInstanceType(instanceType)
		if _, newSize := splitInstanceType(alternative); newSize != size {
			sameSize := strings.Replace(alternative, "."+newSize, "."+size, 1)
			analysis.Notes += fmt.Sprintf(", which is smaller because %s does not exist", sameSize)
		}
	}
}
