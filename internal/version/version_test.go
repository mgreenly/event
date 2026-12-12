package version_test

import (
	"regexp"
	"testing"

	"github.com/mgreenly/event/internal/version"
)

// R-7MZ4-94S0: Version is an exported string constant.
func TestVersionIsStringConstant(t *testing.T) {
	const v string = version.Version
	if v != version.Version {
		t.Fatalf("constant copy %q differs from version.Version %q", v, version.Version)
	}
}

// R-V9QP-IGD5: Version has the shape v<major>.<minor>.<patch>[-<suffix>].
func TestVersionShape(t *testing.T) {
	shape := regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$`)
	if !shape.MatchString(version.Version) {
		t.Fatalf("version.Version %q does not have the declared shape", version.Version)
	}
}
