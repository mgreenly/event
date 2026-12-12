package types

import (
	"regexp"
	"strings"
	"testing"
)

// describeSubjects is every registered type and a caller-constructed one.
func describeSubjects() []Type {
	return append(All(), callerType(), Type{
		Name:    "test.empty",
		Doc:     "A made-up type with no fields.",
		Example: `{}`,
	})
}

// lines splits a description into its lines.
func lines(s string) []string {
	return strings.Split(s, "\n")
}

func TestDescribeHasDoc(t *testing.T) {
	// R-C2O6-RN2U
	// R-CCFD-TT0E
	for _, ty := range describeSubjects() {
		if d := ty.Describe(); !strings.Contains(d, ty.Doc) {
			t.Errorf("%s.Describe() = %q, does not contain Doc %q", ty.Name, d, ty.Doc)
		}
	}
}

func TestDescribeFieldLines(t *testing.T) {
	// R-G333-SGO3
	// R-CCFD-TT0E
	for _, ty := range describeSubjects() {
		d := ty.Describe()
		for _, f := range ty.Fields {
			want, notWant := OptionalLabel, RequiredLabel
			if f.Required {
				want, notWant = RequiredLabel, OptionalLabel
			}
			found := false
			for _, l := range lines(d) {
				if strings.Contains(l, f.Name) && strings.Contains(l, string(f.Kind)) && strings.Contains(l, f.Doc) &&
					strings.Contains(l, want) && !strings.Contains(l, notWant) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s.Describe() = %q has no line for field %q", ty.Name, d, f.Name)
			}
		}
	}
}

func TestDescribeExampleLine(t *testing.T) {
	// R-C8RO-OHSB
	// R-CCFD-TT0E
	for _, ty := range describeSubjects() {
		d := ty.Describe()
		found := false
		for _, l := range lines(d) {
			if strings.TrimLeft(l, " \t") == ty.Example {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s.Describe() = %q has no line that is the example %q", ty.Name, d, ty.Example)
		}
	}
}

func TestDescribeCommandLine(t *testing.T) {
	// R-C9ZL-29J0
	// R-CCFD-TT0E
	for _, ty := range describeSubjects() {
		re := regexp.MustCompile(`^event add ` + regexp.QuoteMeta(ty.Name) + ` [A-Za-z0-9._-]+ '` + regexp.QuoteMeta(ty.Example) + `'$`)
		d := ty.Describe()
		found := false
		for _, l := range lines(d) {
			if re.MatchString(strings.TrimLeft(l, " \t")) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s.Describe() = %q has no example command line", ty.Name, d)
		}
	}
}

func TestDescribeEndsWithLineFeed(t *testing.T) {
	// R-CB7H-G19P
	// R-CCFD-TT0E
	for _, ty := range describeSubjects() {
		if d := ty.Describe(); !strings.HasSuffix(d, "\n") {
			t.Errorf("%s.Describe() = %q does not end with a line feed", ty.Name, d)
		}
	}
}
