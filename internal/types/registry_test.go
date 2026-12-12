package types

import (
	"reflect"
	"strings"
	"testing"
)

// isName reports whether s is one or more ASCII letters, digits, '.', '_' or '-'.
func isName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

// deepCopy copies types so the copy shares no memory with the original.
func deepCopy(in []Type) []Type {
	out := make([]Type, len(in))
	for i, ty := range in {
		out[i] = ty
		out[i].Fields = append([]Field(nil), ty.Fields...)
	}
	return out
}

func TestAllSorted(t *testing.T) {
	// R-B6YS-TLSS
	all := All()
	for i := 1; i < len(all); i++ {
		if all[i-1].Name >= all[i].Name {
			t.Errorf("All()[%d].Name %q is not before All()[%d].Name %q", i-1, all[i-1].Name, i, all[i].Name)
		}
	}
}

func TestAllNames(t *testing.T) {
	// R-B86P-7DJH
	for _, ty := range All() {
		if !isName(ty.Name) {
			t.Errorf("type name %q is not a name", ty.Name)
		}
	}
}

func TestAllSummaries(t *testing.T) {
	// R-B9EL-L5A6
	for _, ty := range All() {
		if ty.Summary == "" || strings.ContainsAny(ty.Summary, "\n\r\t") {
			t.Errorf("type %q has summary %q", ty.Name, ty.Summary)
		}
	}
}

func TestAllDocs(t *testing.T) {
	// R-BAMH-YX0V
	for _, ty := range All() {
		if ty.Doc == "" {
			t.Errorf("type %q has an empty Doc", ty.Name)
		}
		for _, f := range ty.Fields {
			if f.Doc == "" {
				t.Errorf("type %q field %q has an empty Doc", ty.Name, f.Name)
			}
		}
	}
}

func TestAllFieldNames(t *testing.T) {
	// R-BBUE-CORK
	for _, ty := range All() {
		seen := map[string]bool{}
		for _, f := range ty.Fields {
			if f.Name == "" {
				t.Errorf("type %q has a field with an empty Name", ty.Name)
			}
			if seen[f.Name] {
				t.Errorf("type %q has two fields named %q", ty.Name, f.Name)
			}
			seen[f.Name] = true
		}
	}
}

func TestAllFieldText(t *testing.T) {
	// R-G4B0-68ES
	for _, ty := range All() {
		for _, f := range ty.Fields {
			for _, s := range []string{f.Name, f.Doc} {
				if strings.Contains(s, "\n") || strings.Contains(s, RequiredLabel) || strings.Contains(s, OptionalLabel) {
					t.Errorf("type %q field %q: %q has a line feed or a label", ty.Name, f.Name, s)
				}
			}
		}
	}
}

func TestAllFieldKinds(t *testing.T) {
	// R-BD2A-QGI9
	for _, ty := range All() {
		for _, f := range ty.Fields {
			if f.Kind != String {
				t.Errorf("type %q field %q has Kind %q", ty.Name, f.Name, f.Kind)
			}
		}
	}
}

func TestAllExamplesValidate(t *testing.T) {
	// R-BEA7-488Y
	for _, ty := range All() {
		got, err := ty.Validate(ty.Example)
		if err != nil || got != ty.Example {
			t.Errorf("type %q: Validate(Example) = %q, %v; want %q, nil", ty.Name, got, err, ty.Example)
		}
	}
}

func TestAllExamplesHaveNoSingleQuote(t *testing.T) {
	// R-BFI3-HZZN
	for _, ty := range All() {
		if strings.Contains(ty.Example, "'") {
			t.Errorf("type %q example %q has a single quote", ty.Name, ty.Example)
		}
	}
}

func TestAllResultIsTheCallers(t *testing.T) {
	// R-BGPZ-VRQC
	want := deepCopy(All())
	got := All()
	for i := range got {
		got[i].Name = "changed"
		got[i].Doc = "changed"
		for j := range got[i].Fields {
			got[i].Fields[j].Name = "changed"
			got[i].Fields[j].Doc = "changed"
		}
		got[i].Fields = append(got[i].Fields, Field{Name: "extra"})
	}
	if len(got) > 1 {
		got[0], got[1] = got[1], got[0]
	}

	if again := All(); !reflect.DeepEqual(again, want) {
		t.Errorf("All after changing an earlier result = %+v, want %+v", again, want)
	}
	for _, w := range want {
		ty, ok := Lookup(w.Name)
		if !ok || !reflect.DeepEqual(ty, w) {
			t.Errorf("Lookup(%q) after changing an earlier result = %+v, %v; want %+v, true", w.Name, ty, ok, w)
		}
	}

	looked := fileArrived(t)
	for j := range looked.Fields {
		looked.Fields[j].Name = "changed"
	}
	if again := All(); !reflect.DeepEqual(again, want) {
		t.Errorf("All after changing a Lookup result = %+v, want %+v", again, want)
	}
	if again := fileArrived(t); !reflect.DeepEqual(again, findType(want, "file.arrived")) {
		t.Errorf("Lookup after changing a Lookup result = %+v", again)
	}
}

// findType returns the type named name in types.
func findType(types []Type, name string) Type {
	for _, ty := range types {
		if ty.Name == name {
			return ty
		}
	}
	return Type{}
}

func TestLookupFindsEveryType(t *testing.T) {
	// R-BHXW-9JH1
	for _, want := range All() {
		got, ok := Lookup(want.Name)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("Lookup(%q) = %+v, %v; want %+v, true", want.Name, got, ok, want)
		}
	}
}

func TestLookupUnknown(t *testing.T) {
	// R-BJ5S-NB7Q
	for _, name := range []string{"file.deleted", "File.Arrived", "FILE.ARRIVED", "", "file.arrived ", " file.arrived", "file.arrive", "file.arrivedx"} {
		got, ok := Lookup(name)
		if ok || !reflect.DeepEqual(got, Type{}) {
			t.Errorf("Lookup(%q) = %+v, %v; want the zero Type, false", name, got, ok)
		}
	}
}

func TestFileArrived(t *testing.T) {
	// R-BKDP-12YF
	var found []Type
	for _, ty := range All() {
		if ty.Name == "file.arrived" {
			found = append(found, ty)
		}
	}
	if len(found) != 1 {
		t.Fatalf("All holds %d types named file.arrived, want 1", len(found))
	}
	want := []Field{
		{Name: "path", Kind: String, Required: true, NonEmpty: true, Doc: fileArrivedPathDoc},
		{Name: "label", Kind: String, Required: false, NonEmpty: false, Doc: fileArrivedLabelDoc},
	}
	if !reflect.DeepEqual(found[0].Fields, want) {
		t.Errorf("file.arrived Fields = %+v, want %+v", found[0].Fields, want)
	}
}
