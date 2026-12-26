package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

func rules(t *testing.T, edit func(tax string)) []string {
	t.Helper()
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	if edit != nil {
		edit(tax)
	}
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range Run(s) {
		out = append(out, p.Rule)
	}
	return out
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, text...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replaceIn(t *testing.T, path, old, new string) {
	t.Helper()
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s does not contain %q", path, old)
	}
	_ = os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644)
}

func TestTheExamplePasses(t *testing.T) {
	if got := rules(t, nil); len(got) > 0 {
		t.Errorf("example fails %v", got)
	}
}

func TestEachRuleFires(t *testing.T) {
	cases := map[string]func(tax string){
		"applies-to-known": func(tax string) {
			replaceIn(t, filepath.Join(tax, "singletons.yaml"), "    - Project Plan\n", "    - Project Plan\n    - recipe\n")
		},
		"required-optional-disjoint": func(tax string) {
			replaceIn(t, filepath.Join(tax, "types", "person.yaml"), "optional:\n- tags\n", "optional:\n- tags\n- title\n")
		},
		"own-fields-allowed": func(tax string) {
			appendTo(t, filepath.Join(tax, "types", "person.yaml"), "  age:\n    value: int\n    guidance: g\n")
		},
		"trait-breadth": func(tax string) {
			appendTo(t, filepath.Join(tax, "traits.yaml"), "  lonely:\n    mood:\n      value: str\n      guidance: g\n")
		},
		"singleton-not-universal": func(tax string) {
			replaceIn(t, filepath.Join(tax, "singletons.yaml"), "    - note\n    - meeting\n    guidance: When", "    - note\n    - meeting\n    - person\n    guidance: When")
			replaceIn(t, filepath.Join(tax, "types", "person.yaml"), "- role\n", "- role\n- date\n")
		},
		"declared-once": func(tax string) {
			appendTo(t, filepath.Join(tax, "types", "meeting.yaml"), "  date:\n    value: date\n    guidance: g\n")
		},
		"trait-singleton-overlap": func(tax string) {
			appendTo(t, filepath.Join(tax, "singletons.yaml"), "  tags:\n    value: list\n    applies_to: []\n    guidance: g\n")
		},
		"segment-path": func(tax string) {
			replaceIn(t, filepath.Join(filepath.Dir(tax), ".taxidermist.yaml"), "- path: projects/*", "- path: projets/*")
		},
		"segment-field": func(tax string) {
			replaceIn(t, filepath.Join(filepath.Dir(tax), ".taxidermist.yaml"), "field: topic", "field: topik")
		},
		"excludes-declared": func(tax string) {
			// tags is on every doctype through core, topic only on note and Project Plan.
			replaceIn(t, filepath.Join(tax, "traits.yaml"), "      value: list\n      guidance: Free-text", "      value: list\n      excludes: topic\n      guidance: Free-text")
		},
		"files-under-root": func(tax string) {
			replaceIn(t, filepath.Join(tax, "types", "site.yaml"), "files: config/site.yaml", "files: elsewhere/site.yaml")
		},
		"files-one-type": func(tax string) {
			replaceIn(t, filepath.Join(tax, "types", "site.yaml"), "files: config/site.yaml", "files: config/si*.yaml")
			if err := os.WriteFile(filepath.Join(tax, "types", "everything.yaml"), []byte("files: config/*e.yaml\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"docs-hand-written": func(tax string) {
			if err := os.WriteFile(filepath.Join(tax, "format", "mine.md"), []byte("# mine\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"guidance": func(tax string) {
			replaceIn(t, filepath.Join(tax, "types", "person.yaml"), "    guidance: How you know them.\n", "")
		},
	}
	for rule, edit := range cases {
		got := rules(t, edit)
		found := false
		for _, r := range got {
			found = found || r == rule
		}
		if !found {
			t.Errorf("%s: rules fired %v", rule, got)
		}
	}
	if len(cases) != len(Rules) {
		t.Errorf("%d rules, %d tested", len(Rules), len(cases))
	}
}

func TestASegmentOutsideTheRootsIsFlagged(t *testing.T) {
	got := rules(t, func(tax string) {
		replaceIn(t, filepath.Join(filepath.Dir(tax), ".taxidermist.yaml"), "- meetings\n- projects\n", "- meetings\n")
	})
	if len(got) != 1 || got[0] != "segment-path" {
		t.Errorf("rules fired %v", got)
	}
}

func TestExcludesOnANestedKeyNamesAKeyBesideIt(t *testing.T) {
	got := rules(t, func(tax string) {
		replaceIn(t, filepath.Join(tax, "types", "note.yaml"), "        value: bool\n        required: true\n", "        value: bool\n        required: true\n        excludes: status\n")
	})
	if len(got) != 1 || got[0] != "excludes-declared" {
		t.Errorf("rules fired %v", got)
	}
	got = rules(t, func(tax string) {
		replaceIn(t, filepath.Join(tax, "types", "note.yaml"), "        value: bool\n        required: true\n", "        value: bool\n        required: true\n        excludes: when\n")
	})
	if len(got) > 0 {
		t.Errorf("a sibling: rules fired %v", got)
	}
}

func TestARootOfDotHoldsEverything(t *testing.T) {
	got := rules(t, func(tax string) {
		replaceIn(t, filepath.Join(filepath.Dir(tax), ".taxidermist.yaml"), "- notes\n- people\n- meetings\n- projects\n- config\n", "- .\n")
	})
	if len(got) > 0 {
		t.Errorf("rules fired %v", got)
	}
}

func TestAFileRootReachesTheDoctypeWhoseFilesItIs(t *testing.T) {
	got := rules(t, func(tax string) {
		replaceIn(t, filepath.Join(filepath.Dir(tax), ".taxidermist.yaml"), "- config\n", "- config/site.yaml\n- config/teams.yaml\n- config/rota.yaml\n")
	})
	if len(got) > 0 {
		t.Errorf("rules fired %v", got)
	}
}
