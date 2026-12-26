package spec

import (
	"slices"
	"strings"
	"testing"
)

func TestWalkVisitsEverySpecWithItsPath(t *testing.T) {
	leaf := &Spec{}
	root := &Spec{Fields: &Fields{Of: "note", List: []Field{
		{Name: "a", Spec: &Spec{List: &Spec{Fields: &Fields{List: []Field{{Name: "b", Spec: leaf}}}}}},
		{Name: "m", Spec: &Spec{Map: &Map{Key: leaf, Value: leaf}}},
		{Name: "undescribed"},
	}}}
	var got []string
	Walk(root, func(path []string, _ *Spec) { got = append(got, strings.Join(path, " ")) })
	want := []string{"", "a", "a []", "a [] b", "m", "m <key>", "m <values>"}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %q, want %q", got, want)
	}
}
