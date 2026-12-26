package schema_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

func TestTheConfigNamesTheDocsFolder(t *testing.T) {
	dir := testutil.CopyExample(t)
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, ".taxidermist", "format"); s.DocsDir != want {
		t.Errorf("DocsDir = %s, want %s", s.DocsDir, want)
	}
	d2 := testutil.CopyExample(t)
	testutil.Write(t, d2, ".taxidermist.yaml", "roots: [notes]\ndocs: out\n")
	s, err = schema.Load(filepath.Join(d2, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(d2, "out"); s.DocsDir != want {
		t.Errorf("DocsDir = %s, want %s", s.DocsDir, want)
	}
}

func TestAnUnknownConfigKeyIsASchemaError(t *testing.T) {
	err := loadWith(t, ".taxidermist.yaml", "roots: [notes]\ndocz: out\n")
	if err == nil || !strings.Contains(err.Error(), "unknown key `docz`") {
		t.Errorf("err = %v", err)
	}
}

func TestADocsFolderCannotBeTheSchemaTheConfigFolderOrARoot(t *testing.T) {
	for docs, want := range map[string]string{".taxidermist": "the schema folder", ".": "is or contains", "notes": "a governed root"} {
		err := loadWith(t, ".taxidermist.yaml", "roots: [notes]\ndocs: "+docs+"\n")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("docs: %s: err = %v, want %q", docs, err, want)
		}
	}
}

func TestBothConfigsIsAHalfDoneMove(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist/scope.yaml", "roots: [notes]\n")
	_, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err == nil || !strings.Contains(err.Error(), "half-done move") {
		t.Errorf("err = %v", err)
	}
}

func TestAFolderWithOnlyAScopeYAMLIsRefused(t *testing.T) {
	dir := testutil.CopyExample(t)
	_ = os.Remove(filepath.Join(dir, ".taxidermist.yaml"))
	testutil.Write(t, dir, ".taxidermist/scope.yaml", "roots: [notes]\n")
	t.Chdir(dir)
	for _, folder := range []string{".taxidermist", ""} {
		_, err := schema.Load(folder)
		if err == nil || !strings.Contains(err.Error(), ".taxidermist/scope.yaml is the layout before 1.0") ||
			strings.Contains(err.Error(), "add `taxonomy:") {
			t.Errorf("Load(%q): err = %v", folder, err)
		}
	}
}

func TestTheFlagMustNameTheFolderTheConfigSays(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist.yaml", "taxonomy: schema\nroots: [notes]\n")
	_, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err == nil || !strings.Contains(err.Error(), "`taxonomy: schema`") {
		t.Errorf("a flag naming another folder: err = %v", err)
	}
	if err := os.Rename(filepath.Join(dir, ".taxidermist"), filepath.Join(dir, "schema")); err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Load(filepath.Join(dir, "schema")); err != nil {
		t.Errorf("the folder the config names: %v", err)
	}
}

func TestTheConfigsFolderMustBeBesideIt(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist.yaml", "taxonomy: tools/tax\nroots: [notes]\n")
	if err := os.MkdirAll(filepath.Join(dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, ".taxidermist"), filepath.Join(dir, "tools", "tax")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	_, err := schema.Load("")
	if err == nil || !strings.Contains(err.Error(), "directly beside the config") {
		t.Errorf("err = %v", err)
	}
}

func TestADocsFolderCannotContainTheSchemaOrARoot(t *testing.T) {
	for _, c := range []struct{ docs, roots string }{
		{"notes", "[notes/guides]"},
		{".", "[notes]"},
	} {
		err := loadWith(t, ".taxidermist.yaml", "roots: "+c.roots+"\ndocs: "+c.docs+"\n")
		if err == nil || !strings.Contains(err.Error(), "is or contains") {
			t.Errorf("docs: %s: err = %v", c.docs, err)
		}
	}
}
