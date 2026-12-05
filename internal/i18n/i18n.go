// Package i18n translates user-facing texts. The English text is the message
// key: a missing translation falls back to the English original.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync/atomic"
)

// DefaultLanguage is the language of the source texts.
const DefaultLanguage = "en"

//go:embed locales/*.json
var localeFiles embed.FS

// Language describes an available UI language.
type Language struct {
	Code string
	Name string
}

type localeFile struct {
	Name     string            `json:"name"`
	Messages map[string]string `json:"messages"`
}

type catalog struct {
	code     string
	messages map[string]string
}

var current atomic.Pointer[catalog]

func init() {
	current.Store(&catalog{code: DefaultLanguage})
}

// T returns the translation of an English text in the current language.
func T(text string) string {
	if translated, ok := current.Load().messages[text]; ok && translated != "" {
		return translated
	}
	return text
}

// Tf translates an English format string and formats it with args.
func Tf(format string, args ...any) string {
	return fmt.Sprintf(T(format), args...)
}

// Current returns the code of the active language.
func Current() string {
	return current.Load().code
}

// SetLanguage activates a language by code. The default language needs no
// locale file.
func SetLanguage(code string) error {
	if code == "" || code == DefaultLanguage {
		current.Store(&catalog{code: DefaultLanguage})
		return nil
	}
	file, err := loadLocale(code)
	if err != nil {
		return err
	}
	current.Store(&catalog{code: code, messages: file.Messages})
	return nil
}

// Languages lists the default language followed by all embedded locales,
// sorted by code.
func Languages() []Language {
	result := []Language{{Code: DefaultLanguage, Name: "English"}}
	entries, err := localeFiles.ReadDir("locales")
	if err != nil {
		return result
	}
	for _, entry := range entries {
		code, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		file, err := loadLocale(code)
		if err != nil {
			continue
		}
		result = append(result, Language{Code: code, Name: file.Name})
	}
	slices.SortFunc(result[1:], func(a, b Language) int {
		return strings.Compare(a.Code, b.Code)
	})
	return result
}

func loadLocale(code string) (localeFile, error) {
	var file localeFile
	data, err := localeFiles.ReadFile(path.Join("locales", code+".json"))
	if err != nil {
		return file, fmt.Errorf("unknown language %q", code)
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return file, fmt.Errorf("invalid locale file for %q: %w", code, err)
	}
	if file.Name == "" {
		file.Name = code
	}
	return file, nil
}
