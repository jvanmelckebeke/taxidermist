package schema

import (
	"maps"
	"slices"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// place is where a field spec is written. They are bits, so a rule can allow several.
type place int

const (
	atField     place = 1 << iota // under `fields:` of a type file, or in a trait
	atSingleton                   // in singletons.yaml
	atNested                      // a key of a `schema:` or `items:` block
	atMapKey                      // a `key:`
	atMapValues                   // a `values:`

	atValue  = atField | atSingleton | atNested | atMapValues // a whole value
	anywhere = atValue | atMapKey
)

// rule says where one key of a field spec may be written, and beside which `value:`.
type rule struct {
	at    place
	where string            // names the places, for the error
	fits  func(*field) bool // nil takes any `value:`
	with  string            // names what fits, for the error
}

func scalarRule() rule {
	return rule{at: anywhere, fits: (*field).holdsScalar,
		with: "a `value:` that holds single values: a scalar type, or a list without `items:`"}
}

func mapRule() rule {
	return rule{at: atValue, where: "on a value; a map's key is a string", with: "`value: map`",
		fits: func(f *field) bool { return f.Value == "map" }}
}

// rules holds every key a field spec takes, so a key that is not listed here fails the
// load, and one written where nothing reads it does too.
var rules = map[string]rule{
	"value":          {at: anywhere},
	"guidance":       {at: anywhere},
	"definitions":    scalarRule(),
	"vocabulary":     scalarRule(),
	"dynamic":        scalarRule(),
	"pattern":        scalarRule(),
	"reference":      scalarRule(),
	"reference_type": scalarRule(),
	"members":        scalarRule(),
	"leaf_only":      scalarRule(),
	"schema": {at: atValue, where: "on a value; a map's key is a string",
		with: "`value: object` or `value: map`, alone or in a union",
		fits: func(f *field) bool { return value.Allows(f.Value, "object") || value.Allows(f.Value, "map") }},
	"items": {at: atValue, where: "on a value; a map's key is a string",
		with: "`value: list`, alone or in a union",
		fits: func(f *field) bool { return value.Allows(f.Value, "list") }},
	"key":        mapRule(),
	"values":     mapRule(),
	"required":   {at: atNested, where: "on a key of a `schema:` or `items:` block; a doctype lists its fields in `required:`"},
	"applies_to": {at: atSingleton, where: "on a field of singletons.yaml"},
	"excludes":   {at: atField | atSingleton | atNested, where: "on a field or a nested key; a map's key or value has no other field to repeat"},
}

func ruleNames() []string { return slices.Sorted(maps.Keys(rules)) }

// forms splits a field's `value:` into the scalar types it takes, and whether it holds
// a value that is no list or mapping, and a list.
func (f *field) forms() (types []string, scalar, list bool) {
	scalar, list = f.Value == "", f.Value == ""
	for _, alt := range strings.Split(f.Value, "|") {
		switch alt = strings.TrimSpace(alt); alt {
		case "":
		case "list":
			list = true
		case "object", "map":
			scalar = scalar || f.mappingAs() == ""
		default:
			scalar = true
			types = append(types, alt)
		}
	}
	return types, scalar, list
}

// holdsScalar is true when the field's scalar rules are held against something: a
// single value, or the items of a list that has no `items:`.
func (f *field) holdsScalar() bool {
	_, scalar, list := f.forms()
	return scalar || (list && len(f.Items.Vals) == 0)
}

// checkPlace rejects a key written where nothing reads it.
func (f *field) checkPlace(at place, where string) error {
	for _, key := range f.written {
		r := rules[key]
		if r.at&at == 0 {
			return errf("%s: field `%s` has `%s:`, which goes %s.", where, f.Name, key, r.where)
		}
		// A map's key is always a string, whatever its `value:` says.
		if at != atMapKey && r.fits != nil && !r.fits(f) {
			return errf("%s: field `%s` has `%s:`, which goes with %s.", where, f.Name, key, r.with)
		}
	}
	return nil
}
