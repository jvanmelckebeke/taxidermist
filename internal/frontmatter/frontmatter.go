// Package frontmatter extracts and parses the YAML block at the top of a markdown file.
package frontmatter

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// ErrUnclosed is a block that opens with `---` and never closes.
var ErrUnclosed = errors.New("opens a frontmatter block that is never closed (no closing ---)")

// Block returns the YAML text between an opening `---` line and the next `---` line.
// opened is false when the file does not start a block at all.
func Block(text string) (block string, opened bool, err error) {
	first, rest, found := strings.Cut(text, "\n")
	if strings.TrimRight(first, " \t\r") != "---" {
		return "", false, nil
	}
	if !found {
		return "", true, ErrUnclosed
	}
	var lines []string
	for {
		line, next, more := strings.Cut(rest, "\n")
		if strings.TrimRight(line, " \t\r") == "---" {
			return strings.Join(lines, "\n"), true, nil
		}
		if !more {
			return "", true, ErrUnclosed
		}
		lines = append(lines, strings.TrimSuffix(line, "\r"))
		rest = next
	}
}

// Parse reads a block of YAML. It returns nil for an empty block or one that holds
// something other than a mapping. A repeated key is an error, since a reader of the
// page can't get at any of it.
func Parse(block string) (*value.Mapping, error) {
	doc, repeats, err := value.Decode([]byte(block))
	if err != nil {
		return nil, err
	}
	m, ok := doc.(*value.Mapping)
	if !ok {
		return nil, nil
	}
	if len(repeats) > 0 {
		r := repeats[0]
		// The block starts on the file's second line.
		return nil, fmt.Errorf("the key `%s` is defined on line %d and again on line %d", r.Path, r.First+1, r.Again+1)
	}
	return m, nil
}

// Read parses a file's frontmatter. It returns nil when the file has no block, is not
// UTF-8, or holds no mapping. A block that opens and does not parse is an error: the
// file looks fine on disk and is invisible to every tool that reads it.
func Read(path string) (*value.Mapping, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	return Bytes(raw)
}

// Bytes parses the frontmatter of a file's content, as Read does.
func Bytes(raw []byte) (*value.Mapping, error) {
	if !utf8.Valid(raw) {
		return nil, nil
	}
	block, opened, err := Block(string(raw))
	if !opened {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(block)
}
