package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// translatable matches i18n.T("…"), i18n.Tf("…", …) and the parser's
// msg("…", …) calls.
var translatable = regexp.MustCompile(`(?:i18n\.Tf?|\bmsg)\(\s*("(?:[^"\\]|\\.)*")`)

// fieldLabel matches the label of form fields such as
// fs.number("key", "Label", …), which the field translates when drawn.
var fieldLabel = regexp.MustCompile(`\bfs\.(?:number|choice|check)\([^,]+,\s*("(?:[^"\\]|\\.)*")`)

// TestLocalesCoverAllTexts makes sure every locale translates every literal
// text passed to the translation functions.
func TestLocalesCoverAllTexts(t *testing.T) {
	texts := map[string]string{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		matches := translatable.FindAllStringSubmatch(string(data), -1)
		matches = append(matches, fieldLabel.FindAllStringSubmatch(string(data), -1)...)
		for _, match := range matches {
			text, err := strconv.Unquote(match[1])
			if err != nil {
				t.Errorf("%s: %v", path, err)
				continue
			}
			texts[text] = path
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) == 0 {
		t.Fatal("no translatable texts found")
	}
	for _, language := range Languages()[1:] {
		file, err := loadLocale(language.Code)
		if err != nil {
			t.Fatal(err)
		}
		for text, path := range texts {
			if _, ok := file.Messages[text]; !ok {
				t.Errorf("%s: missing translation for %q (%s)", language.Code, text, path)
			}
		}
	}
}
