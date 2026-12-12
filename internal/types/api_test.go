package types

import (
	"strings"
	"testing"
)

// callerType is a Type a caller constructs, not one the registry holds.
func callerType() Type {
	return Type{
		Name:    "test.thing-1_x",
		Summary: "a made-up type for tests",
		Doc:     "A made-up type that only tests construct.",
		Fields: []Field{
			{Name: "alpha", Kind: String, Required: true, NonEmpty: true, Doc: "the first made-up field"},
			{Name: "beta", Kind: String, Required: true, NonEmpty: false, Doc: "the second made-up field"},
			{Name: "gamma", Kind: String, Required: false, NonEmpty: false, Doc: "the third made-up field"},
		},
		Example: `{"alpha":"a","beta":"","gamma":"/nonexistent/c"}`,
	}
}

// fileArrived returns the registered file.arrived type.
func fileArrived(t *testing.T) Type {
	t.Helper()
	ty, ok := Lookup("file.arrived")
	if !ok {
		t.Fatal("Lookup(\"file.arrived\") found nothing")
	}
	return ty
}

// kindOf takes a Kind, so passing it a value proves the value's type.
func kindOf(k Kind) Kind { return k }

func TestKind(t *testing.T) {
	// R-AVZP-DO4J
	k := kindOf(String)
	if string(k) != "string" {
		t.Fatalf("String = %q, want %q", string(k), "string")
	}
	if k != Kind("string") {
		t.Fatal("String != Kind(\"string\")")
	}
}

// fieldParts takes each member of Field at its declared type.
func fieldParts(name string, kind Kind, required, nonEmpty bool, doc string) Field {
	return Field{Name: name, Kind: kind, Required: required, NonEmpty: nonEmpty, Doc: doc}
}

func TestFieldShape(t *testing.T) {
	// R-AX7L-RFV8
	f := Field{Name: "n", Kind: String, Required: true, NonEmpty: true, Doc: "d"}
	back := fieldParts(f.Name, f.Kind, f.Required, f.NonEmpty, f.Doc)
	if back != f || f.Name != "n" || f.Kind != String || !f.Required || !f.NonEmpty || f.Doc != "d" {
		t.Fatalf("Field = %+v", f)
	}
}

// typeParts takes each member of Type at its declared type.
func typeParts(name, summary, doc string, fields []Field, example string) Type {
	return Type{Name: name, Summary: summary, Doc: doc, Fields: fields, Example: example}
}

func TestTypeShape(t *testing.T) {
	// R-AYFI-57LX
	ty := Type{Name: "n", Summary: "s", Doc: "d", Fields: []Field{{Name: "f"}}, Example: "{}"}
	back := typeParts(ty.Name, ty.Summary, ty.Doc, ty.Fields, ty.Example)
	if back.Name != "n" || back.Summary != "s" || back.Doc != "d" || len(back.Fields) != 1 || back.Fields[0].Name != "f" || back.Example != "{}" {
		t.Fatalf("Type = %+v", back)
	}
}

func useAll(all func() []Type) []Type                           { return all() }
func useLookup(lookup func(string) (Type, bool), n string) bool { _, ok := lookup(n); return ok }
func useValidate(v func(Type, string) (string, error), ty Type, body string) error {
	_, err := v(ty, body)
	return err
}
func useDescribe(d func(Type) string, ty Type) string { return d(ty) }
func useLabels(required, optional string) bool        { return required != optional }

func TestSignatures(t *testing.T) {
	t.Run("All", func(t *testing.T) {
		// R-AZNE-IZCM
		if len(useAll(All)) == 0 {
			t.Fatal("All returned no types")
		}
	})
	t.Run("Lookup", func(t *testing.T) {
		// R-B0VA-WR3B
		if !useLookup(Lookup, "file.arrived") {
			t.Fatal("Lookup(\"file.arrived\") found nothing")
		}
	})
	t.Run("Validate", func(t *testing.T) {
		// R-B237-AIU0
		if err := useValidate(Type.Validate, callerType(), callerType().Example); err != nil {
			t.Fatalf("Validate: %v", err)
		}
	})
	t.Run("Describe", func(t *testing.T) {
		// R-B4J0-22BE
		if useDescribe(Type.Describe, callerType()) == "" {
			t.Fatal("Describe returned nothing")
		}
	})
	t.Run("labels", func(t *testing.T) {
		// R-B5QW-FU23
		const labels = RequiredLabel + OptionalLabel
		if labels == "" || !useLabels(RequiredLabel, OptionalLabel) {
			t.Fatal("RequiredLabel and OptionalLabel are not two string constants")
		}
	})
}

func TestLabels(t *testing.T) {
	t.Run("non-empty", func(t *testing.T) {
		// R-3PN7-91BS
		if RequiredLabel == "" {
			t.Error("RequiredLabel is empty")
		}
		if OptionalLabel == "" {
			t.Error("OptionalLabel is empty")
		}
	})
	t.Run("neither contains the other", func(t *testing.T) {
		// R-3S30-0KT6
		if strings.Contains(RequiredLabel, OptionalLabel) || strings.Contains(OptionalLabel, RequiredLabel) {
			t.Fatal("one label is a substring of the other")
		}
	})
	t.Run("kind contains neither", func(t *testing.T) {
		// R-3UIS-S4AK
		if strings.Contains(string(String), RequiredLabel) || strings.Contains(string(String), OptionalLabel) {
			t.Fatal("string(String) contains a label")
		}
	})
}
