package value

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Mapping is a decoded YAML mapping that keeps its key order. Keys holds the keys in
// the order the file writes them, then the ones that arrived through a `<<` merge,
// sorted. A mapping inside it is a *Mapping too.
type Mapping struct {
	Keys   []string
	Fields map[string]any
}

// Get returns a key's value and whether the mapping has the key.
func (m *Mapping) Get(key string) (any, bool) {
	v, ok := m.Fields[key]
	return v, ok
}

// Repeat is a key written twice in one mapping.
type Repeat struct {
	Path         string // down to the key, such as `labels.wip` or `[0].week`
	First, Again int    // lines
}

// Decode reads a YAML document into *Mapping, []any and scalars, following aliases
// and applying `<<` merges. An empty document is nil. A repeated key keeps its last
// value and is returned beside the document. An error means there is no document.
func Decode(raw []byte) (any, []Repeat, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, nil, err
	}
	if len(root.Content) == 0 {
		return nil, nil, nil
	}
	d := &decoder{open: map[*yaml.Node]bool{}}
	doc, err := d.value(root.Content[0], "")
	if err != nil {
		return nil, nil, err
	}
	return doc, d.repeats, nil
}

// MappingOf decodes a mapping node. A repeated key is an error.
func MappingOf(n *yaml.Node) (*Mapping, error) {
	d := &decoder{open: map[*yaml.Node]bool{}}
	m, err := d.mapping(n, "")
	if err == nil && len(d.repeats) > 0 {
		err = fmt.Errorf("yaml: line %d: the key `%s` is already defined", d.repeats[0].Again, d.repeats[0].Path)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

type decoder struct {
	repeats []Repeat
	open    map[*yaml.Node]bool // the aliases being expanded
	decoded int                 // nodes decoded
	aliased int                 // of those, the ones reached through an alias
}

// excessive is yaml.v3's limit on how much of a document may come from aliases, so
// that a few nested ones can't expand without bound.
func (d *decoder) excessive() bool {
	const low, high = 400_000, 4_000_000
	allowed := 0.99 - 0.89*float64(min(max(d.decoded, low), high)-low)/(high-low)
	return d.aliased > 100 && d.decoded > 1000 && float64(d.aliased)/float64(d.decoded) > allowed
}

func (d *decoder) value(n *yaml.Node, path string) (any, error) {
	d.decoded++
	if len(d.open) > 0 {
		d.aliased++
	}
	if d.excessive() {
		return nil, errors.New("yaml: document contains excessive aliasing")
	}
	switch n.Kind {
	case yaml.AliasNode:
		if d.open[n] {
			return nil, fmt.Errorf("yaml: anchor '%s' value contains itself", n.Value)
		}
		d.open[n] = true
		defer delete(d.open, n)
		return d.value(n.Alias, path)
	case yaml.MappingNode:
		return d.mapping(n, path)
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, item := range n.Content {
			v, err := d.value(item, path+"["+strconv.Itoa(i)+"]")
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	var out any
	err := n.Decode(&out)
	return out, err
}

func (d *decoder) mapping(n *yaml.Node, path string) (*Mapping, error) {
	m := &Mapping{Fields: map[string]any{}}
	lines := map[string]int{}
	var merge *yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		name := k
		if name.Kind == yaml.AliasNode {
			name = name.Alias
		}
		if name.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("yaml: line %d: a key must be a scalar", k.Line)
		}
		at := Join(path, name.Value)
		if first, ok := lines[name.Value]; ok {
			d.repeats = append(d.repeats, Repeat{Path: at, First: first, Again: k.Line})
		} else {
			lines[name.Value] = k.Line
		}
		if isMerge(k) {
			merge = n.Content[i+1]
			continue
		}
		v, err := d.value(n.Content[i+1], at)
		if err != nil {
			return nil, err
		}
		if _, ok := m.Fields[name.Value]; !ok {
			m.Keys = append(m.Keys, name.Value)
		}
		m.Fields[name.Value] = v
	}
	if merge == nil {
		return m, nil
	}
	sources := []*yaml.Node{merge}
	if merge.Kind == yaml.SequenceNode {
		sources = merge.Content
	}
	written := len(m.Keys)
	for _, source := range sources {
		v, err := d.value(source, path)
		if err != nil {
			return nil, err
		}
		from, ok := v.(*Mapping)
		if !ok {
			return nil, errors.New("yaml: map merge requires map or sequence of maps as the value")
		}
		for _, k := range from.Keys {
			if _, ok := m.Fields[k]; !ok {
				m.Keys = append(m.Keys, k)
				m.Fields[k] = from.Fields[k]
			}
		}
	}
	sort.Strings(m.Keys[written:])
	m.Keys = slices.Clip(m.Keys)
	return m, nil
}

func isMerge(k *yaml.Node) bool {
	return k.Kind == yaml.ScalarNode && k.Value == "<<" && (k.Tag == "" || k.Tag == "!" || k.ShortTag() == "!!merge")
}

// Join is the path to a key of the mapping at path.
func Join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
