// Package library manages the airfoils available to the user: the built-in
// set and the airfoils imported into the profile directory.
package library

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/uija/wingcut/internal/airfoil"
)

//go:embed builtin/*.dat
var builtinFiles embed.FS

// builtinNACA lists the NACA airfoils offered without import.
var builtinNACA = []string{"0009", "0012", "0015", "2412", "2415", "4412", "4415"}

// Source tells where an airfoil comes from.
type Source int

const (
	Builtin Source = iota
	User
)

// Entry describes one airfoil in the library.
type Entry struct {
	Name   string
	Source Source
	file   string // file in the profile directory, empty for built-ins
}

// ErrExists reports that an airfoil with the same name is already present.
var ErrExists = errors.New("an airfoil with this name already exists")

// Library gives access to built-in and imported airfoils.
type Library struct {
	dir     string
	builtin map[string]*airfoil.Airfoil
}

// Open creates the library for the profile directory dir, creating it if
// needed.
func Open(dir string) (*Library, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	builtin, err := loadBuiltin()
	if err != nil {
		return nil, err
	}
	return &Library{dir: dir, builtin: builtin}, nil
}

func loadBuiltin() (map[string]*airfoil.Airfoil, error) {
	result := make(map[string]*airfoil.Airfoil)
	files, err := fs.Glob(builtinFiles, "builtin/*.dat")
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		data, err := builtinFiles.ReadFile(file)
		if err != nil {
			return nil, err
		}
		parsed, err := airfoil.Parse(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("built-in airfoil %s: %w", path.Base(file), err)
		}
		parsed.Airfoil.Name = displayName(parsed.Airfoil.Name)
		result[key(parsed.Airfoil.Name)] = parsed.Airfoil
	}
	for _, code := range builtinNACA {
		naca, err := airfoil.ParseNACA4(code)
		if err != nil {
			return nil, err
		}
		a, err := naca.Airfoil(airfoil.NACADefaultPoints)
		if err != nil {
			return nil, err
		}
		result[key(a.Name)] = a
	}
	return result, nil
}

// displayName tidies names from built-in files, e.g. "CLARK Y AIRFOIL".
func displayName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, " AIRFOIL")
	if name == "CLARK Y" {
		return "Clark Y"
	}
	return name
}

// List returns all airfoils sorted by name.
func (l *Library) List() ([]Entry, error) {
	entries := make([]Entry, 0, len(l.builtin))
	for _, a := range l.builtin {
		entries = append(entries, Entry{Name: a.Name, Source: Builtin})
	}
	user, err := l.userEntries()
	if err != nil {
		return nil, err
	}
	entries = append(entries, user...)
	slices.SortFunc(entries, func(a, b Entry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

func (l *Library) userEntries() ([]Entry, error) {
	files, err := filepath.Glob(filepath.Join(l.dir, "*.dat"))
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, file := range files {
		a, err := readFile(file)
		if err != nil {
			// A file that no longer parses is skipped rather than blocking
			// the whole library.
			continue
		}
		entries = append(entries, Entry{Name: a.Name, Source: User, file: file})
	}
	return entries, nil
}

// Exists reports whether an airfoil with this name is present, ignoring case.
func (l *Library) Exists(name string) (bool, error) {
	_, err := l.Load(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Load returns the airfoil with the given name, ignoring case.
func (l *Library) Load(name string) (*airfoil.Airfoil, error) {
	if a, ok := l.builtin[key(name)]; ok {
		return clone(a), nil
	}
	user, err := l.userEntries()
	if err != nil {
		return nil, err
	}
	for _, entry := range user {
		if key(entry.Name) == key(name) {
			return readFile(entry.file)
		}
	}
	return nil, fmt.Errorf("airfoil %q: %w", name, fs.ErrNotExist)
}

// Add stores an accepted airfoil in the profile directory.
func (l *Library) Add(a *airfoil.Airfoil) error {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		return errors.New("the airfoil has no name")
	}
	exists, err := l.Exists(name)
	if err != nil {
		return err
	}
	if exists {
		return ErrExists
	}
	stored := clone(a)
	stored.Name = name
	file := l.freeFileName(name)
	var buf bytes.Buffer
	if err := stored.WriteSelig(&buf); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o600)
}

func (l *Library) freeFileName(name string) string {
	base := fileBase(name)
	file := filepath.Join(l.dir, base+".dat")
	for i := 2; fileExists(file); i++ {
		file = filepath.Join(l.dir, fmt.Sprintf("%s-%d.dat", base, i))
	}
	return file
}

func fileBase(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteRune('-')
			dash = true
		}
	}
	base := strings.TrimSuffix(b.String(), "-")
	if base == "" {
		base = "airfoil"
	}
	return base
}

func fileExists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

func readFile(file string) (*airfoil.Airfoil, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	parsed, err := airfoil.Parse(f)
	if err != nil {
		return nil, err
	}
	if parsed.Airfoil.Name == "" {
		parsed.Airfoil.Name = strings.TrimSuffix(filepath.Base(file), ".dat")
	}
	return parsed.Airfoil, nil
}

func key(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func clone(a *airfoil.Airfoil) *airfoil.Airfoil {
	return &airfoil.Airfoil{Name: a.Name, Points: slices.Clone(a.Points)}
}
