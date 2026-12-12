package types

import (
	"slices"
	"strings"
)

// registry holds the compiled-in types, sorted by name. Each type's source
// file adds its value with register when the package is initialized.
var registry []Type

// register adds t to the registry, keeping it sorted by name. A name
// registered twice is a programming error.
func register(t Type) {
	i, found := slices.BinarySearchFunc(registry, t.Name, func(e Type, name string) int {
		return strings.Compare(e.Name, name)
	})
	if found {
		panic("types: type registered twice: " + t.Name)
	}
	registry = slices.Insert(registry, i, clone(t))
}

// clone returns a copy of t that shares no slice with it.
func clone(t Type) Type {
	t.Fields = slices.Clone(t.Fields)
	return t
}

// All returns the compiled-in types sorted by name. The caller owns the
// result: changing it changes nothing the package returns later.
func All() []Type {
	out := make([]Type, len(registry))
	for i, t := range registry {
		out[i] = clone(t)
	}
	return out
}

// Lookup returns the type with exactly the given name, and whether it exists.
func Lookup(name string) (Type, bool) {
	for _, t := range registry {
		if t.Name == name {
			return clone(t), true
		}
	}
	return Type{}, false
}
