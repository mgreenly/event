# Describe requirements cannot hold for every caller-constructed Type

Filed by the `build-spec` run that closed the initial gap (base commit ee024b7), while building `internal/types` (D1).

## Requirements involved

- R-CCFD-TT0E: the requirements on `Validate` and `Describe` MUST hold for a `Type` value a caller constructs, not only for one returned by `All` or `Lookup`.
- R-C8RO-OHSB: `Describe` MUST return text with a line that, with its leading spaces and tabs removed, equals `t.Example`.
- R-C9ZL-29J0: `Describe` MUST return text with a line that, with its leading spaces and tabs removed, is `event add `, then `t.Name`, a space, a source name, a space, and `t.Example` enclosed in single quotes, and nothing after it.

## Friction

R-CCFD-TT0E extends R-C8RO-OHSB and R-C9ZL-29J0 to every caller-constructed `Type` without any guard on `Example` or `Name`. For some values no implementation can satisfy them:

- An `Example` that begins with a space or tab can never equal a line whose leading spaces and tabs have been removed (R-C8RO-OHSB).
- An `Example` that contains a line feed cannot be on one line, so both R-C8RO-OHSB and R-C9ZL-29J0 fail.
- A `Name` that contains a line feed breaks R-C9ZL-29J0.

R-G333-SGO3 already carries the guard this needs for field names and docs ("for each field ... whose Name and Doc contain no line feed and neither RequiredLabel nor OptionalLabel"); R-C8RO-OHSB and R-C9ZL-29J0 have none.

## Why it cannot be resolved in-role

The build run treats the design as read-only and may not narrow a requirement. Every implementation fails these requirements for the inputs above, so the tests prove them only for well-formed examples.

## Evidence

Confirmed by an independent verifier of commit c8c1df3: "An Example that starts with a space or tab can never equal a line with its leading spaces and tabs removed. An Example containing a line feed fits on no single line, so both requirements fail. A Name containing a line feed breaks R-C9ZL-29J0." The implementation in `internal/types` meets both requirements for every type whose `Example` has no leading space or tab and no line feed and whose `Name` has no line feed, and its tests use such types.

## Suggested resolution

Replace R-C8RO-OHSB and R-C9ZL-29J0 (new ids) with versions guarded like R-G333-SGO3, for example "for a `t` whose `Example` contains no line feed and does not begin with a space or tab, and whose `Name` contains no line feed", or narrow R-CCFD-TT0E to such types. The current implementation should satisfy the guarded text unchanged.
