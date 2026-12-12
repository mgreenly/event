package types

import (
	"strings"
	"testing"
)

const notObject = "the body is not a JSON object"

// accepts checks that ty.Validate accepts body and returns want with a nil error.
func accepts(t *testing.T, ty Type, body, want string) {
	t.Helper()
	got, err := ty.Validate(body)
	if err != nil || got != want {
		t.Errorf("%s.Validate(%q) = %q, %v; want %q, nil", ty.Name, body, got, err, want)
	}
}

// rejects checks that ty.Validate rejects body with an error whose text is want.
func rejects(t *testing.T, ty Type, body, want string) {
	t.Helper()
	got, err := ty.Validate(body)
	if err == nil {
		t.Errorf("%s.Validate(%q) = %q, nil; want error %q", ty.Name, body, got, want)
		return
	}
	if err.Error() != want {
		t.Errorf("%s.Validate(%q) error = %q, want %q", ty.Name, body, err.Error(), want)
	}
}

func TestValidateCompacts(t *testing.T) {
	// R-BLLL-EUP4
	// R-CCFD-TT0E
	fa := fileArrived(t)
	accepts(t, fa,
		" \t\r\n{ \"path\" :\t\"/nonexistent/a b\\t  c\" ,\n\r \"label\" : \"x   y\" } \n",
		"{\"path\":\"/nonexistent/a b\\t  c\",\"label\":\"x   y\"}")
	accepts(t, fa, `{"path":"/nonexistent/scan-0001.pdf"}`, `{"path":"/nonexistent/scan-0001.pdf"}`)
	accepts(t, fa, "{\"label\" : \"\" , \"path\":\"x\"}", `{"label":"","path":"x"}`)

	ct := callerType()
	accepts(t, ct,
		"{\n  \"gamma\": \"g g\",\n  \"beta\": \"\",\n  \"alpha\": \"a\"\n}\n",
		`{"gamma":"g g","beta":"","alpha":"a"}`)
	accepts(t, ct, ct.Example, ct.Example)
}

func TestValidateKeepsEscapes(t *testing.T) {
	// R-3JJP-C6MB
	// R-CCFD-TT0E
	fa := fileArrived(t)
	body := "{ \"path\": \"/nonexistent/<a>&b c d\", \"label\": \"\\u003c\\/\\u00e9\\u2028\\\"\\\\\" }"
	want := "{\"path\":\"/nonexistent/<a>&b c d\",\"label\":\"\\u003c\\/\\u00e9\\u2028\\\"\\\\\"}"
	accepts(t, fa, body, want)
	accepts(t, fa, "{\"p\\u0061th\" : \"\\u0026\"}", "{\"p\\u0061th\":\"\\u0026\"}")

	// Raw U+2028 and U+2029, as their UTF-8 bytes, must come back as those bytes.
	rawBody := "{ \"path\" : \"/nonexistent/a\xe2\x80\xa8b\xe2\x80\xa9c\" }"
	rawWant := "{\"path\":\"/nonexistent/a\xe2\x80\xa8b\xe2\x80\xa9c\"}"
	if !strings.Contains(rawBody, "\xe2\x80\xa8") || !strings.Contains(rawBody, "\xe2\x80\xa9") {
		t.Fatalf("body %q does not hold raw U+2028 and U+2029", rawBody)
	}
	accepts(t, fa, rawBody, rawWant)

	ct := callerType()
	accepts(t, ct, "{\"alpha\": \"<&>\", \"beta\": \"\\/\\u00E9\"}", "{\"alpha\":\"<&>\",\"beta\":\"\\/\\u00E9\"}")
}

func TestValidateNonexistentPath(t *testing.T) {
	// R-3TAW-ECJV
	accepts(t, fileArrived(t), `{"path":"/nonexistent/scan-9999.pdf"}`, `{"path":"/nonexistent/scan-9999.pdf"}`)
	accepts(t, fileArrived(t), `{ "path" : "/nonexistent/scan-9999.pdf" }`, `{"path":"/nonexistent/scan-9999.pdf"}`)
}

func TestValidateNotObject(t *testing.T) {
	// R-BP9A-K5X7
	// R-CCFD-TT0E
	bodies := []string{
		"",
		"   \n",
		"not json",
		`{"path":"x"} {}`,
		`{"path":"x"}x`,
		`{"path":"x"}}`,
		`{"path":"x"`,
		`{"path":}`,
		`{"path":"x",}`,
		`[]`,
		`[{"path":"x"}]`,
		`"x"`,
		`1`,
		`null`,
		`true`,
		`{path:"x"}`,
		`{'path':'x'}`,
	}
	for _, ty := range []Type{fileArrived(t), callerType()} {
		for _, b := range bodies {
			rejects(t, ty, b, notObject)
		}
	}
}

func TestValidateInvalidUTF8(t *testing.T) {
	// R-BQH6-XXNW
	// R-CCFD-TT0E
	bodies := []string{
		"{\"path\":\"/nonexistent/\xff\"}",
		"{\"path\":\"\xc0\xaf\"}",
		"{\"pa\xfeth\":\"x\"}",
		"{\"path\":\"x\",\"label\":\"\xed\xa0\x80\"}",
		"{\"path\":\"x\"}\xc3",
		"\xef{\"path\":\"x\"}",
	}
	for _, b := range bodies {
		rejects(t, fileArrived(t), b, notObject)
	}
	rejects(t, callerType(), "{\"alpha\":\"\xff\",\"beta\":\"\"}", notObject)
}

func TestValidateUnknownField(t *testing.T) {
	// R-VK4I-UQAO
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{"path":"x","Path":"y"}`, "unknown field 'Path'")
	rejects(t, fa, `{"PATH":"x"}`, "unknown field 'PATH'")
	rejects(t, fa, "{\"P\\u0061th\":\"y\"}", "unknown field 'Path'")
	rejects(t, fa, "{\"path\":\"x\",\"l\\u0041bel\":\"y\"}", "unknown field 'lAbel'")
	rejects(t, fa, "{\"path\":\"x\",\"\\u00e9t\\u00e9\":\"y\"}", "unknown field 'été'")
	rejects(t, fa, `{"path":"x","":"y"}`, "unknown field ''")
	rejects(t, fa, `{"path":"x","nested":{"path":"y"}}`, "unknown field 'nested'")
	accepts(t, fa, "{\"p\\u0061th\":\"x\"}", "{\"p\\u0061th\":\"x\"}")
	accepts(t, fa, `{"path":"x","label":"y"}`, `{"path":"x","label":"y"}`)

	rejects(t, callerType(), `{"alpha":"a","beta":"","path":"x"}`, "unknown field 'path'")
}

func TestValidateDuplicateField(t *testing.T) {
	// R-VLCF-8I1D
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{"path":"x","path":"y"}`, "duplicate field 'path'")
	rejects(t, fa, "{\"path\":\"x\",\"p\\u0061th\":\"y\"}", "duplicate field 'path'")
	rejects(t, fa, "{\"label\":\"x\",\"path\":\"y\",\"\\u006cabel\":\"z\"}", "duplicate field 'label'")

	rejects(t, callerType(), `{"alpha":"a","beta":"","beta":""}`, "duplicate field 'beta'")
}

func TestValidateEscapesNamesInDetail(t *testing.T) {
	// R-VMKB-M9S2
	// R-CCFD-TT0E
	fa := fileArrived(t)
	cases := []struct{ body, want string }{
		{`{"a\nb":"x"}`, `unknown field 'a\x0ab'`},
		{`{"a\u0000b\tc\rd\u001fe\u007ff":"x"}`, `unknown field 'a\x00b\x09c\x0dd\x1fe\x7ff'`},
		{`{"é ~!":"x"}`, "unknown field 'é ~!'"},
		{`{"back\\slash":"x"}`, `unknown field 'back\slash'`},
	}
	for _, c := range cases {
		rejects(t, fa, c.body, c.want)
		_, err := fa.Validate(c.body)
		if err != nil && strings.ContainsAny(err.Error(), "\n\r") {
			t.Errorf("Validate(%q) error %q spans lines", c.body, err.Error())
		}
	}

	ct := Type{
		Name:    "test.control",
		Doc:     "A made-up type with a control character in a field name.",
		Fields:  []Field{{Name: "a\tb", Kind: String, Doc: "a made-up field"}},
		Example: `{"a\tb":"x"}`,
	}
	rejects(t, ct, `{"a\tb":"x","a\u0009b":"y"}`, `duplicate field 'a\x09b'`)
}

func TestValidateFirstMemberProblem(t *testing.T) {
	// R-BU4W-38VZ
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{"path":"a","zz":1,"path":"b"}`, "unknown field 'zz'")
	rejects(t, fa, `{"path":"a","path":"b","zz":1}`, "duplicate field 'path'")
	rejects(t, fa, `{"yy":1,"zz":1}`, "unknown field 'yy'")
	rejects(t, fa, `{"zz":1,"yy":1}`, "unknown field 'zz'")
	rejects(t, fa, `{"label":"a","path":"b","label":"c","path":"d"}`, "duplicate field 'label'")

	ct := callerType()
	rejects(t, ct, `{"gamma":"","delta":"","alpha":""}`, "unknown field 'delta'")
	rejects(t, ct, `{"gamma":"","gamma":"","alpha":"","alpha":""}`, "duplicate field 'gamma'")
}

func TestValidateNotObjectFirst(t *testing.T) {
	// R-3KRL-PYD0
	// R-CCFD-TT0E
	fa := fileArrived(t)
	bodies := []string{
		`{"zz":1} trailing`,
		`{"zz":1,"zz":2,`,
		`[{"zz":1}]`,
		`{"zz":1,"path":""}{}`,
		"{\"zz\":\"\xff\",\"path\":1}",
		`{"path":"x","path":"y"`,
		`{}{}`,
	}
	for _, b := range bodies {
		rejects(t, fa, b, notObject)
	}
	rejects(t, callerType(), `{"delta":1} 2`, notObject)
}

func TestValidateMemberProblemFirst(t *testing.T) {
	// R-3LZI-3Q3P
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{"path":1,"zz":2}`, "unknown field 'zz'")
	rejects(t, fa, `{"zz":2}`, "unknown field 'zz'")
	rejects(t, fa, `{"label":5,"label":6}`, "duplicate field 'label'")
	rejects(t, fa, `{"path":"","path":""}`, "duplicate field 'path'")

	ct := callerType()
	rejects(t, ct, `{"beta":1,"delta":""}`, "unknown field 'delta'")
	rejects(t, ct, `{"gamma":1,"gamma":2}`, "duplicate field 'gamma'")
}

func TestValidateRequired(t *testing.T) {
	// R-BWKO-USDD
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{}`, "'path' is required")
	rejects(t, fa, ` { } `, "'path' is required")
	rejects(t, fa, `{"label":"x"}`, "'path' is required")

	ct := callerType()
	rejects(t, ct, `{"alpha":"a"}`, "'beta' is required")
	rejects(t, ct, `{"alpha":"a","gamma":"g"}`, "'beta' is required")
	accepts(t, ct, `{"alpha":"a","beta":""}`, `{"alpha":"a","beta":""}`)
}

func TestValidateMustBeString(t *testing.T) {
	// R-BXSL-8K42
	// R-CCFD-TT0E
	values := []string{`null`, `1`, `-2.5e3`, `true`, `false`, `[]`, `["x"]`, `{}`, `{"a":"b"}`}
	fa := fileArrived(t)
	ct := callerType()
	for _, v := range values {
		rejects(t, fa, `{"path":"x","label":`+v+`}`, "'label' must be a string")
		rejects(t, ct, `{"alpha":"a","beta":`+v+`}`, "'beta' must be a string")
		rejects(t, ct, `{"alpha":"a","beta":"","gamma":`+v+`}`, "'gamma' must be a string")
	}
	accepts(t, fa, `{"path":"x","label":""}`, `{"path":"x","label":""}`)
}

func TestValidateMustBeNonEmptyString(t *testing.T) {
	// R-BZ0H-MBUR
	// R-CCFD-TT0E
	values := []string{`null`, `0`, `false`, `true`, `[]`, `{}`, `""`, ` "" `}
	fa := fileArrived(t)
	ct := callerType()
	for _, v := range values {
		rejects(t, fa, `{"path":`+v+`}`, "'path' must be a non-empty string")
		rejects(t, ct, `{"alpha":`+v+`,"beta":""}`, "'alpha' must be a non-empty string")
	}
	accepts(t, fa, `{"path":" "}`, `{"path":" "}`)
	accepts(t, fa, `{"path":"\u0000"}`, `{"path":"\u0000"}`)
}

func TestValidateFirstFieldProblem(t *testing.T) {
	// R-C08E-03LG
	// R-CCFD-TT0E
	fa := fileArrived(t)
	rejects(t, fa, `{"label":1,"path":""}`, "'path' must be a non-empty string")
	rejects(t, fa, `{"label":1}`, "'path' is required")

	ct := callerType()
	rejects(t, ct, `{"gamma":1,"beta":2,"alpha":3}`, "'alpha' must be a non-empty string")
	rejects(t, ct, `{"gamma":1,"beta":2}`, "'alpha' is required")
	rejects(t, ct, `{"gamma":1,"alpha":"a"}`, "'beta' is required")
	rejects(t, ct, `{"gamma":1,"beta":true,"alpha":"a"}`, "'beta' must be a string")
}

func TestValidateErrorReturnsEmpty(t *testing.T) {
	// R-C1GA-DVC5
	// R-CCFD-TT0E
	bodies := []string{
		"", "not json", `[]`, "{\"path\":\"\xff\"}",
		`{"zz":1}`, `{"path":"x","path":"y"}`,
		`{}`, `{"path":""}`, `{"path":"x","label":1}`,
		`{"alpha":"a"}`, `{"alpha":"","beta":""}`,
	}
	rejected := 0
	for _, ty := range []Type{fileArrived(t), callerType()} {
		for _, b := range bodies {
			got, err := ty.Validate(b)
			if err == nil {
				continue
			}
			rejected++
			if got != "" {
				t.Errorf("%s.Validate(%q) = %q, %v; want an empty string with the error", ty.Name, b, got, err)
			}
		}
	}
	if rejected < len(bodies) {
		t.Fatalf("only %d of %d validations were rejected", rejected, 2*len(bodies))
	}
}
