package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

func TestPageContent(t *testing.T) {
	s, err := schema.Load(filepath.Join(testutil.Example(), ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	for page, wants := range map[string][]string{
		"note": {"type: note", "topic: <garden | hiring | house | infra>", "**`review` is required only when `status: final`.**",
			"| value | group | means | not for |",
			"| `garden` | home | Anything that grows. |  |",
			"| `infra` | work | Servers, deploys, the build. | Hiring for the infra team; that is `hiring`. |",
			"  open: <bool>", "  when: <date>   # optional"},
		"meeting":      {"  - what: <str>", "    done: <bool>   # optional", "[`people/`](../../people/)"},
		"project-plan": {"type: Project Plan"},
		"README": {"- [`Project Plan`](project-plan.md)", "**Frontmatter describes the document.**",
			"- `projects/<name>`: `<name>` is a value of [`topic`](vocabularies/topic.md). A file whose `topic:` names a different value gets a warning.",
			"- `people/<name>`: `<name>` matches `^[a-z][a-z-]*$`."},
	} {
		for _, w := range wants {
			if !strings.Contains(pages[page], w) {
				t.Errorf("%s.md lacks %q", page, w)
			}
		}
	}
	for page, body := range pages {
		if strings.Contains(body, "—") {
			t.Errorf("%s.md has an em dash", page)
		}
	}
}

func TestAListWithAVocabularyRendersAsAList(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "traits.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "      value: list\n      guidance: Free-text",
		"      value: list\n      vocabulary: topic\n      guidance: Free-text", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := "tags: [<garden | hiring | house | infra>]   # optional"; !strings.Contains(pages["note"], want) {
		t.Errorf("note.md lacks %q", want)
	}
}

func TestExcludesRendersOnTheFieldsEntry(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "traits.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "      value: list\n      guidance: Free-text",
		"      value: list\n      excludes: topic\n      guidance: Free-text", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := "for anything you filter on.\n\nNever repeats `topic`. Checked."; !strings.Contains(pages["note"], want) {
		t.Errorf("note.md lacks %q", want)
	}
}

func TestADirectoryReferenceRendersAsDirectories(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "singletons.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "reference: people\n", "reference: people/*\n", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	want := "Values: any directory under [`people/`](../../people/) that holds an `index.md`, by its directory name."
	if !strings.Contains(pages["note"], want) {
		t.Errorf("note.md lacks %q", want)
	}
}

func TestADirectoryRendersWhereThePageLives(t *testing.T) {
	cases := []struct{ directory, want string }{
		{"projects/{topic}", "The page lives at `projects/{topic}/<slug>.md`, filled from its own frontmatter, " +
			"and its slug is unique under [`projects/`](../../projects/). A page anywhere else fails the check."},
		{"projects/{status}", "The page lives at `projects/{status}/<slug>.md`, filled from its own frontmatter, " +
			"and its slug is unique under [`projects/`](../../projects/). A page with no `status` sits directly in " +
			"`projects/`. A page anywhere else fails the check."},
		{"projects", "The page lives at `projects/<slug>.md`, and its slug is unique under " +
			"[`projects/`](../../projects/). A page anywhere else fails the check."},
	}
	for _, c := range cases {
		dir := testutil.CopyExample(t)
		tax := filepath.Join(dir, ".taxidermist")
		p := filepath.Join(tax, "types", "project-plan.yaml")
		b, _ := os.ReadFile(p)
		body := strings.Replace(string(b), "optional:\n- tags\n", "optional:\n- tags\n- status\n", 1)
		body = strings.Replace(body, "fields: {}", "directory: "+c.directory+"\nfields:\n  status: {value: str}", 1)
		_ = os.WriteFile(p, []byte(body), 0o644)
		s, err := schema.Load(tax)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := Pages(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(pages["project-plan"], "\n"+c.want+"\n") {
			t.Errorf("%s: project-plan.md lacks %q", c.directory, c.want)
		}
		if strings.Contains(pages["note"], "lives at") {
			t.Errorf("%s: note.md, which declares no directory, says where it lives", c.directory)
		}
	}
}

func TestThePagesNameTheRepoInvocation(t *testing.T) {
	cases := []struct{ invocation, docs, check string }{
		{"", "taxidermist docs", "taxidermist check"},
		{"bin/kb/taxidermist", "bin/kb/taxidermist docs", "bin/kb/taxidermist check"},
		{"tools/taxidermist {command} --taxonomy kb/taxonomy",
			"tools/taxidermist docs --taxonomy kb/taxonomy", "tools/taxidermist check --taxonomy kb/taxonomy"},
	}
	for _, c := range cases {
		dir := testutil.CopyExample(t)
		tax := filepath.Join(dir, ".taxidermist")
		if c.invocation != "" {
			p := filepath.Join(filepath.Dir(tax), ".taxidermist.yaml")
			b, _ := os.ReadFile(p)
			_ = os.WriteFile(p, append(b, []byte("invocation: "+c.invocation+"\n")...), 0o644)
		}
		s, err := schema.Load(tax)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := Pages(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"run `" + c.docs + "`. -->", "then run `" + c.docs + "`. `" + c.check + "` fails otherwise."} {
			if !strings.Contains(pages["README"], want) {
				t.Errorf("%q: README.md lacks %q", c.invocation, want)
			}
		}
		if want := "`" + c.check + "` fails otherwise."; !strings.Contains(pages["note"], want) {
			t.Errorf("%q: note.md lacks %q", c.invocation, want)
		}
	}
}

func TestTheSchemaLinkNamesTheDirectory(t *testing.T) {
	for _, readme := range []bool{true, false} {
		dir := testutil.CopyExample(t)
		tax := filepath.Join(dir, ".taxidermist")
		want := "[.taxidermist/](../README.md)"
		if !readme {
			_ = os.Remove(filepath.Join(tax, "README.md"))
			want = "[.taxidermist/](..)"
		}
		s, err := schema.Load(tax)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := Pages(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, page := range []string{"README", "note"} {
			if !strings.Contains(pages[page], "under "+want) || strings.Contains(pages[page], "[..]") {
				t.Errorf("readme %v: %s.md lacks %q or still links [..]", readme, page, want)
			}
		}
	}
}

func TestYAMLPagesNameTheFilesAndCopyAWholeFileEntryOrItem(t *testing.T) {
	s, err := schema.Load(filepath.Join(testutil.Example(), ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]string{
		"site":      "# Format of `config/site.yaml`\n",
		"team":      "```yaml\n<name>:\n  purpose: <str>\n  lead: <str>\n  topics: [<garden | hiring | house | infra>]   # optional\n```\n",
		"rota-week": "```yaml\n- week: <str>\n  team: <str>\n  person: <str>\n```\n",
	} {
		if !strings.Contains(pages[page], want) {
			t.Errorf("%s.md lacks %q:\n%s", page, want, pages[page])
		}
		if strings.Contains(pages[page], "---\n") {
			t.Errorf("%s.md has frontmatter fences", page)
		}
	}
	for page, wants := range map[string][]string{
		"site": {"labels:   # optional\n  <name>: <str>", "· matches `^[A-Z][A-Za-z_]+/[A-Za-z_]+$`",
			"Shared vocabulary [`team`](vocabularies/team.md), read from [`config/teams.yaml`](../../config/teams.yaml).",
			"| `platform` | Keeps the servers and the build running. |"},
		"team":               {"One entry per top-level key, each with the fields below. The key matches `^[a-z][a-z-]*$`."},
		"rota-week":          {"Values: any top-level key of [`config/teams.yaml`](../../config/teams.yaml)."},
		"vocabularies/team":  {"# Vocabulary `team`", "Read from [`config/teams.yaml`](../../../config/teams.yaml): its top-level keys, each meaning its entry's `purpose:`."},
		"vocabularies/topic": {"Defined in [../../vocabularies/topic.yaml](../../vocabularies/topic.yaml).", "| `garden` | home | Anything that grows. |  |"},
		"README":             {"- [`config/teams.yaml`](team.md)", "- [`topic`](vocabularies/topic.md)"},
	} {
		for _, w := range wants {
			if !strings.Contains(pages[page], w) {
				t.Errorf("%s.md lacks %q", page, w)
			}
		}
	}
}

func TestAMapOfObjectsRendersOneEntryUnderAPlaceholder(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	testutil.Write(t, tax, "types/site.yaml", "files: config/site.yaml\nrequired: [name, timezone, groups]\nfields:\n"+
		"  groups:\n    value: map\n    schema:\n      meaning: {value: str, required: true, guidance: g}\n"+
		"      read_by: {value: list, guidance: g}\n    guidance: g\n")
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, _ := Pages(s)
	want := "groups:\n  <name>:\n    meaning: <str>\n    read_by: []   # optional\n"
	if !strings.Contains(pages["site"], want) {
		t.Errorf("site.md lacks %q:\n%s", want, pages["site"])
	}
}

func TestAFromVocabularySaysToAddValuesToItsDataFile(t *testing.T) {
	s, err := schema.Load(filepath.Join(testutil.Example(), ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	pages, _ := Pages(s)
	want := "The values of [`team`](vocabularies/team.md) are the keys of [`config/teams.yaml`](../../config/teams.yaml), " +
		"so a new one is added there, with its `purpose:`, not under [.taxidermist/](../README.md)."
	if !strings.Contains(pages["site"], want) {
		t.Errorf("site.md lacks %q:\n%s", want, pages["site"])
	}
	if strings.Contains(pages["note"], "The values of") {
		t.Error("note.md names a data file, and none of its vocabularies has one")
	}
}

func TestAPathRendersWhereThePageLivesAndItsName(t *testing.T) {
	cases := []struct{ path, want string }{
		{"projects/{topic}.{status}", "The page lives at `projects/{topic}.{status}.md`, filled from its own frontmatter, " +
			"and its slug is unique under [`projects/`](../../projects/). A page anywhere else, or named anything else, fails the check."},
		{"'{topic}.{status}'", "The page is named `{topic}.{status}.md`, filled from its own frontmatter, in any folder. " +
			"A page named anything else fails the check."},
	}
	for _, c := range cases {
		dir := testutil.CopyExample(t)
		tax := filepath.Join(dir, ".taxidermist")
		p := filepath.Join(tax, "types", "project-plan.yaml")
		b, _ := os.ReadFile(p)
		body := strings.Replace(string(b), "- topic\n", "- topic\n- status\n", 1)
		body = strings.Replace(body, "fields: {}", "path: "+c.path+"\nfields:\n  status: {value: str}", 1)
		_ = os.WriteFile(p, []byte(body), 0o644)
		s, err := schema.Load(tax)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := Pages(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(pages["project-plan"], "\n"+c.want+"\n") {
			t.Errorf("%s: project-plan.md lacks %q", c.path, c.want)
		}
	}
}

func TestAReferenceTypeRendersOnTheFormatPage(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "singletons.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "reference: people\n", "reference: people\n    reference_type: person\n", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	want := "Values: any page under [`people/`](../../people/) whose `type:` is `person`, by its filename without `.md`. " +
		"Checked, so a name that resolves to no page, or to a page of another type, is a fault."
	if !strings.Contains(pages["note"], want) {
		t.Errorf("note.md lacks %q", want)
	}
}

func TestMembersRenderOnTheFormatPage(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "singletons.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "reference: people\n", "reference: people\n    members: skills\n", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	want := "`<name>::<member>` also works, where `<member>` is listed under `skills` in that page's frontmatter. " +
		"Checked, so a name that resolves to no page, or a member the page does not list, is a fault."
	if !strings.Contains(pages["note"], want) {
		t.Errorf("note.md lacks %q", want)
	}
}

func TestNestedDefinitionsRenderEveryLayer(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "types", "note.yaml")
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "fields:\n") {
		t.Fatal("note.yaml has no fields:")
	}
	b = []byte(strings.Replace(string(b), "optional:\n- tags\n", "optional:\n- tags\n- kind\n", 1))
	_ = os.WriteFile(p, append(b, []byte(`  kind:
    value: str
    leaf_only: true
    definitions:
      books:
        means: Printed or e-books
        children:
          fiction: {means: Invented stories, children: {thriller: Suspense-driven plots}}
      movies: Feature films
`)...), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Values: `books::fiction::thriller` \u00b7 `movies`",
		"| `books` | Printed or e-books (a layer, not a value by itself) |",
		"| `books::fiction::thriller` | Suspense-driven plots |",
	} {
		if !strings.Contains(pages["note"], want) {
			t.Errorf("note.md lacks %q", want)
		}
	}
}

func TestWhenTextWordsEmptyConditions(t *testing.T) {
	w := []spec.Match{{Field: "archived"}, {Field: "status", Value: "final"}}
	want := "`archived` is not set, `status: final`"
	if got := whenText(w); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestADatedVocabularyPageHasADateColumn(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	testutil.Write(t, tax, "vocabularies/event.yaml", "requires_date: true\ndefinitions:\n  strike: {means: A strike., date: 2026-11-26}\n")
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"| value | date | means |", "| `strike` | 2026-11-26 | A strike. |"} {
		if !strings.Contains(pages["vocabularies/event"], w) {
			t.Errorf("event page lacks %q:\n%s", w, pages["vocabularies/event"])
		}
	}
}

func TestAMapWithValuesShowsOneValuePerEntry(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist/types/owner.yaml",
		"files: config/owners.yaml\nshape: map\nvalues: {value: str, vocabulary: team, guidance: Who owns it.}\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	page := render(s, s.Types["owner"])
	for _, want := range []string{"each a single value", "<name>: <", "## What to put in each entry", "Who owns it.", "## What the values mean"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
}

func TestAUnionWithObjectRendersItsNestedKeys(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "types", "note.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "value: object", "value: str|object", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Pages(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"review:   # optional\n  open:", "- `open` · "} {
		if !strings.Contains(pages["note"], want) {
			t.Errorf("note page lacks %q:\n%s", want, pages["note"])
		}
	}
}

// pageOf renders the page of a markdown doctype `t` whose one field `f` is written as given.
func pageOf(t *testing.T, field string) string {
	t.Helper()
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist/types/t.yaml", "required: [type, f]\nfields:\n  f:\n"+field)
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	return render(s, s.Types["t"])
}

func wantLines(t *testing.T, page string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(page, w) {
			t.Errorf("page lacks %q:\n%s", w, page)
		}
	}
}

func TestKeysAreDescribedAtEveryDepth(t *testing.T) {
	page := pageOf(t, `    value: map
    schema:
      rules:
        value: list
        guidance: The rules.
        items:
          match: {value: str, required: true, guidance: What it matches.}
          then:
            value: map
            key: {pattern: '^x'}
            values: {value: str, guidance: What to do.}
`)
	wantLines(t, page,
		"  <name>:\n    rules:   # optional\n      - match: <str>\n        then:   # optional\n          <name>: <str>",
		"- `rules` · optional · `list`: The rules.\n"+
			"  - `match` · required · `str`: What it matches.\n"+
			"  - `then` · optional · `map`: Each key matches `^x`.\n"+
			"    - each value · `str`: What to do.\n")
}

func TestANestedExcludesIsOnThePageAtEveryDepth(t *testing.T) {
	page := pageOf(t, `    value: object
    schema:
      a: {value: str, guidance: A.}
      b: {value: list, excludes: a, guidance: B.}
      c:
        value: object
        schema:
          d: {value: str}
          e: {value: str, excludes: d, guidance: E.}
`)
	wantLines(t, page,
		"- `b` · optional · `list`: B. Never repeats `a`. Checked.",
		"  - `e` · optional · `str`: E. Never repeats `d`. Checked.")
}

func TestAFieldWithSchemaAndItemsShowsBoth(t *testing.T) {
	page := pageOf(t, `    value: list|object
    schema:
      one: {value: str}
    items:
      each: {value: str}
`)
	wantLines(t, page, "- as a mapping:\n  - `one` · optional · `str`\n- as a list, each item:\n  - `each` · optional · `str`")
}
