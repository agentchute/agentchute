package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestProgramReferenceCitations(t *testing.T) {
	reference, err := os.ReadFile("docs/REFERENCE.md")
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	var section string
	var depth int
	inFence := false
	for _, line := range strings.Split(string(reference), "\n") {
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		level, title, ok := strings.Cut(line, " ")
		if inFence || !ok || level == "" || strings.Trim(level, "#") != "" {
			continue
		}
		if len(level) <= depth {
			section = ""
		}
		if strings.HasPrefix(title, "§") {
			section, _, _ = strings.Cut(title, " ")
			depth = len(level)
			targets = append(targets, regexp.QuoteMeta(title))
		} else if section != "" {
			// A named subheading is cited under its numbered parent.
			targets = append(targets, regexp.QuoteMeta(section+", "+title))
		}
	}
	if len(targets) == 0 {
		t.Fatal("no numbered reference headings")
	}
	citation := regexp.MustCompile(`AgentChute reference (?:` + strings.Join(targets, "|") + `)(?:$|[).:;,!?\n])`)
	sections := regexp.MustCompile(`§[0-9]`)
	positions := token.NewFileSet()
	err = filepath.WalkDir("internal", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				message, _ := strconv.Unquote(literal.Value)
				if sections.MatchString(citation.ReplaceAllString(message, "")) {
					t.Errorf("%s: missing or incorrect reference heading in %q", positions.Position(literal.Pos()), message)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
