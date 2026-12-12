// Package types holds the event types the program knows: their names,
// descriptions and body fields, how a body written for a type is validated,
// and how a type describes itself to a reader.
package types

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Kind is the JSON kind a field's value must have.
type Kind string

// String is the kind of a field whose value is a JSON string.
const String Kind = "string"

// Field is one member a type's body may hold.
type Field struct {
	Name     string
	Kind     Kind
	Required bool
	NonEmpty bool
	Doc      string
}

// Type is an event type: its name, its copy, the fields its body may hold,
// and an example body.
type Type struct {
	Name    string
	Summary string
	Doc     string
	Fields  []Field
	Example string
}

// RequiredLabel marks a required field in a type's description.
const RequiredLabel = "required"

// OptionalLabel marks an optional field in a type's description.
const OptionalLabel = "optional"

// The layout of a type's description. It is copy.
const (
	describeFieldsHeading  = "Fields:"
	describeFieldLine      = "  %s (%s, %s): %s\n"
	describeExampleHeading = "Example body:"
	describeCommandHeading = "Example command:"
	describeIndent         = "  "
	describeExampleSource  = "scanner"
)

// errNotObject is the detail for a body that is not one JSON object.
var errNotObject = errors.New("the body is not a JSON object")

// member is one member of a body's top-level object, in the writer's order.
type member struct {
	name string
	raw  json.RawMessage
}

// Validate accepts a body written for t and returns it without the whitespace
// between its tokens, or rejects it with an error whose text is a one-line
// detail.
func (t Type) Validate(body string) (string, error) {
	members, err := parseObject(body)
	if err != nil {
		return "", err
	}

	values := make(map[string]json.RawMessage, len(members))
	for _, m := range members {
		if !t.defines(m.name) {
			return "", fmt.Errorf("unknown field '%s'", detailName(m.name))
		}
		if _, seen := values[m.name]; seen {
			return "", fmt.Errorf("duplicate field '%s'", detailName(m.name))
		}
		values[m.name] = m.raw
	}

	for _, f := range t.Fields {
		raw, present := values[f.Name]
		if !present {
			if f.Required {
				return "", fmt.Errorf("'%s' is required", f.Name)
			}
			continue
		}
		isString := len(raw) > 0 && raw[0] == '"'
		if f.NonEmpty {
			if !isString || string(raw) == `""` {
				return "", fmt.Errorf("'%s' must be a non-empty string", f.Name)
			}
			continue
		}
		if !isString {
			return "", fmt.Errorf("'%s' must be a string", f.Name)
		}
	}

	var out bytes.Buffer
	if err := json.Compact(&out, []byte(body)); err != nil {
		return "", errNotObject
	}
	return out.String(), nil
}

// defines reports whether t has a field with the given name.
func (t Type) defines(name string) bool {
	for _, f := range t.Fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

// parseObject checks that body is one JSON object in valid UTF-8 with only
// whitespace around it, and returns its top-level members in order with
// their names decoded.
func parseObject(body string) ([]member, error) {
	if !utf8.ValidString(body) || !json.Valid([]byte(body)) {
		return nil, errNotObject
	}
	dec := json.NewDecoder(strings.NewReader(body))
	tok, err := dec.Token()
	if err != nil {
		return nil, errNotObject
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errNotObject
	}
	var members []member
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, errNotObject
		}
		name, ok := tok.(string)
		if !ok {
			return nil, errNotObject
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, errNotObject
		}
		members = append(members, member{name: name, raw: raw})
	}
	return members, nil
}

// detailName writes a member name as a detail line writes it: every byte
// below 0x20 and the byte 0x7F as \xHH, every other byte unchanged.
func detailName(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f {
			fmt.Fprintf(&b, `\x%02x`, c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Describe returns the full description of t a reader sees: its doc, its
// fields, its example body and an example command line carrying it.
func (t Type) Describe() string {
	var b strings.Builder
	b.WriteString(t.Doc)
	b.WriteString("\n\n")
	b.WriteString(describeFieldsHeading)
	b.WriteString("\n")
	for _, f := range t.Fields {
		label := OptionalLabel
		if f.Required {
			label = RequiredLabel
		}
		fmt.Fprintf(&b, describeFieldLine, f.Name, string(f.Kind), label, f.Doc)
	}
	b.WriteString("\n")
	b.WriteString(describeExampleHeading)
	b.WriteString("\n")
	b.WriteString(describeIndent)
	b.WriteString(t.Example)
	b.WriteString("\n\n")
	b.WriteString(describeCommandHeading)
	b.WriteString("\n")
	b.WriteString(describeIndent)
	b.WriteString("event add ")
	b.WriteString(t.Name)
	b.WriteString(" ")
	b.WriteString(describeExampleSource)
	b.WriteString(" '")
	b.WriteString(t.Example)
	b.WriteString("'\n")
	return b.String()
}
