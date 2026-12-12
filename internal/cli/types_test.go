package cli_test

import (
	"strings"
	"testing"

	"github.com/mgreenly/event/internal/types"
)

// R-XAWO-GOUT: types prints each type's name, a tab and its summary, in
// types.All order.
func TestTypesOutput(t *testing.T) {
	var want strings.Builder
	for _, typ := range types.All() {
		want.WriteString(typ.Name + "\t" + typ.Summary + "\n")
	}
	e := newEnv(t)
	r := e.run("types")
	if r.stdout != want.String() || r.stderr != "" || r.code != 0 {
		t.Errorf("Run = %d, stdout %q, stderr %q; want %q", r.code, r.stdout, r.stderr, want.String())
	}
}

// R-XC4K-UGLI: type prints the type's Describe text, ending in one newline.
func TestTypeOutput(t *testing.T) {
	for _, typ := range types.All() {
		want := typ.Describe()
		if !strings.HasSuffix(want, "\n") {
			want += "\n"
		}
		e := newEnv(t)
		r := e.run("type", typ.Name)
		if r.stdout != want || r.stderr != "" || r.code != 0 {
			t.Errorf("type %s: Run = %d, stdout %q, stderr %q", typ.Name, r.code, r.stdout, r.stderr)
		}
	}
}
