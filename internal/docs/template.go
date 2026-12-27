package docs

import (
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
)

func valueType(s *spec.Spec) string {
	if s.Type == "" {
		return "str"
	}
	return s.Type
}

// scalarRules are the rules a spec holds its values to: its own, or those on the
// items of a list. Empty when it has neither.
func scalarRules(s *spec.Spec) *spec.Scalar {
	switch {
	case s.Scalar != nil:
		return s.Scalar
	case s.List != nil && s.List.Scalar != nil:
		return s.List.Scalar
	}
	return &spec.Scalar{}
}

// selectable is the allowed values of a spec's rules, sorted.
func selectable(rules *spec.Scalar) []string {
	if rules.Values == nil {
		return nil
	}
	return schema.SortedKeys(rules.Values.Defs)
}

// mapParts splits a map's values into the keys of a `schema:`, or the one spec of a
// `values:`. Only a `values:` spec has a mapping's keys under a `value:`.
func mapParts(m *spec.Map) (keys []spec.Field, values *spec.Spec) {
	v := m.Value
	switch {
	case v == nil:
		return nil, nil
	case v.Fields != nil && v.Type == "":
		return v.Fields.List, nil
	}
	return nil, v
}

// itemKeys are the keys of each mapping in a list with `items:`.
func itemKeys(s *spec.Spec) []spec.Field {
	if s.List == nil || s.List.Fields == nil {
		return nil
	}
	return s.List.Fields.List
}

// template is a field's lines in the "Copy this" block, at the given indent, with
// every nested key, map value and list item below it. A field with both a mapping
// and a list form shows the mapping.
func template(name string, s *spec.Spec, tail, in string) []string {
	head := []string{in + name + ":" + tail}
	keyLines := func(keys []spec.Field, in string) []string {
		var out []string
		for _, k := range keys {
			out = append(out, template(k.Name, k.Spec, optMark(k), in)...)
		}
		return out
	}
	switch items := itemKeys(s); {
	case s.Map != nil:
		keys, values := mapParts(s.Map)
		if values != nil {
			return append(head, template("<name>", values, "", in+"  ")...)
		}
		return append(append(head, in+"  <name>:"), keyLines(keys, in+"    ")...)
	case s.Fields != nil && len(s.Fields.List) > 0:
		return append(head, keyLines(s.Fields.List, in+"  ")...)
	case len(items) > 0:
		lines := keyLines(items, in+"    ")
		lines[0] = in + "  - " + strings.TrimPrefix(lines[0], in+"    ")
		return append(head, lines...)
	}
	v := selectable(scalarRules(s))
	switch {
	case len(v) > 0 && s.Type == "list":
		return []string{in + name + ": [<" + strings.Join(v, " | ") + ">]" + tail}
	case len(v) > 0:
		return []string{in + name + ": <" + strings.Join(v, " | ") + ">" + tail}
	case s.Type == "list":
		return []string{in + name + ": []" + tail}
	}
	return []string{in + name + ": <" + valueType(s) + ">" + tail}
}

// nested lists what sits inside a spec's mapping and list forms, one list item per
// key or map value, each with its own below it.
func nested(s *spec.Spec) []string {
	var mapping, list []string
	keyItems := func(keys []spec.Field) []string {
		var out []string
		for _, k := range keys {
			req := "optional"
			if k.Required {
				req = "required"
			}
			out = append(out, subKey("`"+k.Name+"`", k.Spec, req, k.Excludes)...)
		}
		return out
	}
	switch {
	case s.Map != nil:
		keys, values := mapParts(s.Map)
		if values != nil {
			mapping = subKey("each value", values, "", "")
		}
		mapping = append(mapping, keyItems(keys)...)
	case s.Fields != nil:
		mapping = keyItems(s.Fields.List)
	}
	list = keyItems(itemKeys(s))
	if len(mapping) == 0 || len(list) == 0 {
		return append(mapping, list...)
	}
	out := append([]string{"- as a mapping:"}, indent(mapping)...)
	return append(append(out, "- as a list, each item:"), indent(list)...)
}

// subKey describes a nested key, or a map's values, as a list item with its allowed
// values and its own nested keys below it.
func subKey(name string, k *spec.Spec, req, excludes string) []string {
	line := "- " + name
	if req != "" {
		line += " · " + req
	}
	line += " · `" + valueType(k) + "`" + matches(k)
	if k.Guidance != "" {
		line += ": " + k.Guidance
	}
	rules := scalarRules(k)
	if ref := rules.Ref; ref != nil {
		line += " Any " + refTarget(ref) + ", checked."
		if ref.Members != "" {
			line += " `<name>::<member>` takes a member listed under `" + ref.Members + "` on that page."
		}
	}
	var extra []string
	if excludes != "" {
		extra = append(extra, excludesLine(excludes))
	}
	if k.Map != nil && k.Map.Key != nil {
		if line := eachKey(k.Map.Key, "Each key"); line != "" {
			extra = append(extra, line)
		}
	}
	if len(extra) > 0 {
		// Without guidance or a reference, nothing yet separates the sentences from the type.
		if k.Guidance == "" && rules.Ref == nil {
			line += ":"
		}
		line += " " + strings.Join(extra, " ")
	}
	out := []string{line}
	if rules.Values != nil {
		for _, d := range rules.Values.Defs {
			line := "  - `" + d.Key + "`: " + d.Means
			if d.Not != "" {
				line += " Not for: " + d.Not
			}
			out = append(out, line)
		}
	}
	return append(out, indent(nested(k))...)
}

// eachKey is what a map says about its keys: the rule after the words that open it, such
// as "Each key", then the `key:`'s guidance.
func eachKey(k *spec.Spec, opening string) string {
	var parts []string
	if rule := keyRule(k); rule != "" {
		parts = append(parts, opening+" "+rule+".")
	}
	if k.Guidance != "" {
		parts = append(parts, k.Guidance)
	}
	return strings.Join(parts, " ")
}

func indent(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "  " + l
	}
	return out
}

func optMark(f spec.Field) string {
	if f.Required {
		return ""
	}
	return "   # optional"
}
