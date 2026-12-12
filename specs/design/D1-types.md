# D1 — types

The package `internal/types` holds the event types the program knows. A type is compiled in: it has a name, a one-line summary, a longer description, the fields its body may hold, and an example body. The registry hands the types out sorted by name and looks one up by name. Each type validates a body written for it and describes itself for a reader. The command line's use of all this, the exit codes, the `event: invalid body for <type>` line, and the output of `event types` and `event type`, is designed in D4; this document designs only what the package exports and how it behaves.

## Kinds and fields

A field has a name, a JSON kind, whether it is required, whether a string value must be non-empty, and a doc line for the reader. One kind exists today, the JSON string. A type's summary, doc and field docs are copy: the requirements say they exist, never what they say.

## How a type is added

A type is added by adding one source file to the package that registers one `Type` value; no other code changes. How that file registers the value is the implementation's choice; the contract side is that `All` and `Lookup` return what is compiled in, and that every compiled-in type meets the registry invariants below. A body shape never changes once in use, so a changed shape is a new type with a new name, and its definition is a new requirement.

## Validating a body

`Validate` either accepts a body and returns it re-written compactly, or rejects it with an error whose text is the detail line the command line prints under its own first line. The checks run in three stages and the first problem found is the one reported. First the body must be one JSON object in valid UTF-8, with nothing but whitespace after it. Then the object's members are walked in the order the writer gave them, and the first one the type does not define, or that repeats an earlier member's name, is reported. Then the type's fields are checked in the order the type defines them: a required field that is missing, or a present field whose value is not a string, or not a non-empty string when the field demands one. Member names are compared after their escape sequences are decoded, and case matters.

An accepted body is re-written by removing the whitespace between tokens and nothing else: the writer's member order, escape sequences, and string bytes are kept exactly, and nothing is HTML-escaped. The queue stores that text and the envelope carries it verbatim.

## Describing a type

`Describe` generates the full description a reader sees from the definition: the type's doc, each field with its name, kind, whether it is required or optional, and its doc, then the example body and an example `event add` command line carrying it. The layout and connecting words are copy. Two copy constants mark a field as required or optional, so a test can count them without knowing the words.

## REQUIREMENTS

- R-AVZP-DO4J: The package `github.com/mgreenly/event/internal/types` MUST export `type Kind string` and its one member `const String Kind = "string"`.
- R-AX7L-RFV8: `types` MUST export `type Field struct { Name string; Kind Kind; Required bool; NonEmpty bool; Doc string }`, where `Doc` is copy.
- R-AYFI-57LX: `types` MUST export `type Type struct { Name string; Summary string; Doc string; Fields []Field; Example string }`, where `Summary` and `Doc` are copy and `Example` is an example body.
- R-AZNE-IZCM: `types` MUST export `func All() []Type`.
- R-B0VA-WR3B: `types` MUST export `func Lookup(name string) (Type, bool)`.
- R-B237-AIU0: `types` MUST export the method `func (t Type) Validate(body string) (string, error)`.
- R-B4J0-22BE: `types` MUST export the method `func (t Type) Describe() string`.
- R-B5QW-FU23: `types` MUST export the copy constants `const RequiredLabel string` and `const OptionalLabel string`.
- R-B6YS-TLSS: `All` MUST return the types sorted strictly ascending by `Name` in byte order, so no two types share a name.
- R-B86P-7DJH: Every `Name` in the result of `All` MUST be one or more ASCII letters, digits, `.`, `_` or `-`.
- R-B9EL-L5A6: Every `Summary` in the result of `All` MUST be non-empty and contain no line feed, carriage return or tab character.
- R-BAMH-YX0V: Every `Doc` of a type in the result of `All`, and every `Doc` of each of its fields, MUST be non-empty.
- R-BBUE-CORK: Within each type in the result of `All`, every field's `Name` MUST be non-empty and different from the `Name` of every other field of that type.
- R-G4B0-68ES: Every field's `Name` and `Doc`, in every type in the result of `All`, MUST contain no line feed and neither `RequiredLabel` nor `OptionalLabel`.
- R-BD2A-QGI9: Every field of every type in the result of `All` MUST have `Kind` equal to `String`.
- R-BEA7-488Y: For every type `t` in the result of `All`, `t.Validate(t.Example)` MUST return `t.Example` unchanged and a nil error.
- R-BFI3-HZZN: Every `Example` in the result of `All` MUST NOT contain a single-quote character.
- R-BGPZ-VRQC: Changing the slice `All` returned, or the `Fields` slice of any type in it, MUST NOT change what a later call to `All` or `Lookup` returns.
- R-BHXW-9JH1: For every type `t` in the result of `All`, `Lookup(t.Name)` MUST return a value deeply equal to `t` and `true`.
- R-BJ5S-NB7Q: `Lookup` MUST return the zero `Type` and `false` for a name that is not exactly, case included, the `Name` of a type in the result of `All`, such as `file.deleted`, `File.Arrived` or the empty string.
- R-BKDP-12YF: The result of `All` MUST include a type with `Name` `file.arrived` whose `Fields` are exactly, in this order, `{Name: "path", Kind: String, Required: true, NonEmpty: true}` and `{Name: "label", Kind: String, Required: false, NonEmpty: false}`, each with its `Doc`.
- R-BLLL-EUP4: When `body` passes every check, `Validate` MUST return a nil error and `body` with every space, horizontal tab, line feed and carriage return that lies outside a string literal removed and every other byte kept unchanged and in its place.
- R-3JJP-C6MB: When `Validate` accepts a body, the characters `<`, `>`, `&`, U+2028 and U+2029, and escape sequences such as `\u003c`, `\/` and `\u00e9`, MUST appear in the returned string exactly as the writer gave them.
- R-3TAW-ECJV: For the `file.arrived` type, `Validate` MUST accept a body whose `path` names a file that does not exist, such as `{"path":"/nonexistent/scan-9999.pdf"}`, returning it compacted and a nil error.
- R-BP9A-K5X7: `Validate` MUST return an error whose `Error()` is `the body is not a JSON object` when `body` is not exactly one JSON value surrounded only by whitespace (the empty string, `not json`, and an object followed by more data are such bodies) or is a JSON value other than an object.
- R-BQH6-XXNW: `Validate` MUST return an error whose `Error()` is `the body is not a JSON object` when `body` contains a byte sequence that is not valid UTF-8, inside a string literal or not.
- R-VK4I-UQAO: For a member of the top-level object whose name, with its escape sequences decoded, is not exactly, case included, the `Name` of one of `t`'s fields, `Validate` MUST return an error whose `Error()` is `unknown field '<name>'` with the decoded name, written as a detail line writes a name, in place of `<name>`.
- R-VLCF-8I1D: For a member of the top-level object whose name, with its escape sequences decoded, equals the decoded name of an earlier member, `Validate` MUST return an error whose `Error()` is `duplicate field '<name>'` with the decoded name, written as a detail line writes a name, in place of `<name>`.
- R-VMKB-M9S2: When `Validate` writes a member name into a detail line, it MUST replace every byte below 0x20 and the byte 0x7F with a backslash, `x` and two lowercase hex digits, and keep every other byte unchanged, so the detail is always one line: for `file.arrived`, the body `{"a\nb":"x"}` gives the error `unknown field 'a\x0ab'`, with no line feed in it.
- R-BU4W-38VZ: When several members of the top-level object are unknown or repeated, `Validate` MUST report the first of them in the order the writer gave them.
- R-3KRL-PYD0: When a body is not a JSON object, `Validate` MUST report `the body is not a JSON object` whatever other problems the body has.
- R-3LZI-3Q3P: When a member of the top-level object is unknown or repeated, `Validate` MUST report that member over any problem with a field's value or absence.
- R-BWKO-USDD: For a field of `t` with `Required` true that is absent from the body, `Validate` MUST return an error whose `Error()` is `'<name>' is required` with the field's `Name` in place of `<name>`.
- R-BXSL-8K42: For a field of `t` with `Kind` `String` and `NonEmpty` false whose value in the body is not a JSON string (null, a number, a boolean, an array or an object), `Validate` MUST return an error whose `Error()` is `'<name>' must be a string` with the field's `Name` in place of `<name>`.
- R-BZ0H-MBUR: For a field of `t` with `Kind` `String` and `NonEmpty` true whose value in the body is not a JSON string or is the empty string `""`, `Validate` MUST return an error whose `Error()` is `'<name>' must be a non-empty string` with the field's `Name` in place of `<name>`.
- R-C08E-03LG: When several of `t`'s fields fail their checks, `Validate` MUST report the first failing field in the order of `t.Fields`, whatever order the writer gave the members in.
- R-C1GA-DVC5: When `Validate` returns a non-nil error, the string it returns MUST be empty.
- R-C2O6-RN2U: `Describe` MUST return text that contains `t.Doc`.
- R-G333-SGO3: For each field of `t` whose `Name` and `Doc` contain no line feed and neither `RequiredLabel` nor `OptionalLabel`, `Describe` MUST return text with a line that contains the field's `Name`, `string(Kind)` and `Doc`, together with `RequiredLabel` and not `OptionalLabel` when the field's `Required` is true, or `OptionalLabel` and not `RequiredLabel` when it is false.
- R-3PN7-91BS: `RequiredLabel` and `OptionalLabel` MUST each be non-empty.
- R-3S30-0KT6: `RequiredLabel` and `OptionalLabel` MUST be such that neither is a substring of the other.
- R-3UIS-S4AK: `string(String)` MUST contain neither `RequiredLabel` nor `OptionalLabel`.
- R-0K9C-WEK7: For a `t` whose `Example` contains no line feed and does not begin with a space or tab, and whose `Name` contains no line feed, `Describe` MUST return text with a line that, with its leading spaces and tabs removed, equals `t.Example`.
- R-0LH9-A6AW: For a `t` whose `Example` contains no line feed and does not begin with a space or tab, and whose `Name` contains no line feed, `Describe` MUST return text with a line that, with its leading spaces and tabs removed, is `event add `, then `t.Name`, a space, a source name of one or more ASCII letters, digits, `.`, `_` or `-`, a space, and `t.Example` enclosed in single quotes, and nothing after it.
- R-CB7H-G19P: `Describe` MUST return text that ends with a line feed.
- R-CCFD-TT0E: The requirements on `Validate` and `Describe` above MUST hold for a `Type` value a caller constructs, not only for one returned by `All` or `Lookup`.
