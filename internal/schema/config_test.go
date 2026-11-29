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
	loadWith(t, ".taxidermist.yaml", "roots: [notes]\ndocs: out\n")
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
	for docs, want := range map[string]string{".taxidermist": "the schema folder", ".": "the folder holding the config", "notes": "a governed root"} {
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

func TestTheOldScopeYAMLLoadsAsLegacy(t *testing.T) {
	dir := testutil.CopyExample(t)
	_ = os.Remove(filepath.Join(dir, ".taxidermist.yaml"))
	testutil.Write(t, dir, ".taxidermist/scope.yaml", "roots: [notes]\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	if !s.Legacy || s.Base != dir {
		t.Errorf("Legacy = %v, Base = %s", s.Legacy, s.Base)
	}
}
