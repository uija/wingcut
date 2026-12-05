package machine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/uija/wingcut/internal/filename"
)

// Store keeps the profiles in a directory, one JSON file each. The file
// name is chosen when a profile is first saved and kept on renaming.
type Store struct {
	dir string
}

// Open uses dir as the profile directory, creating it if needed.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// List loads all profiles, sorted by name. Unreadable files are skipped
// and reported in the error.
func (s *Store) List() ([]*Profile, error) {
	files, err := filepath.Glob(filepath.Join(s.dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var profiles []*Profile
	var problems []error
	for _, file := range files {
		p, err := readFile(file)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		profiles = append(profiles, p)
	}
	sort.SliceStable(profiles, func(a, b int) bool {
		return strings.ToLower(profiles[a].Name) < strings.ToLower(profiles[b].Name)
	})
	return profiles, errors.Join(problems...)
}

func readFile(file string) (*Profile, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	// Values missing in older files keep their starting values.
	p := New("")
	if err := json.Unmarshal(data, p); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	p.id = strings.TrimSuffix(filepath.Base(file), ".json")
	if p.Name == "" {
		p.Name = p.id
	}
	return p, nil
}

// Save writes p. A profile saved for the first time gets a file named
// after it.
func (s *Store) Save(p *Profile) error {
	if p.id == "" {
		base := filename.Base(p.Name, "machine")
		p.id = base
		for i := 2; s.exists(p.id); i++ {
			p.id = fmt.Sprintf("%s-%d", base, i)
		}
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.file(p.id), data, 0o600)
}

// Delete removes the file of p.
func (s *Store) Delete(p *Profile) error {
	if p.id == "" {
		return nil
	}
	return os.Remove(s.file(p.id))
}

func (s *Store) file(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *Store) exists(id string) bool {
	_, err := os.Stat(s.file(id))
	return err == nil
}

// FreeName returns name, or name with a number added if a profile of
// that name exists.
func FreeName(profiles []*Profile, name string) string {
	taken := map[string]bool{}
	for _, p := range profiles {
		taken[strings.ToLower(p.Name)] = true
	}
	free := name
	for i := 2; taken[strings.ToLower(free)]; i++ {
		free = fmt.Sprintf("%s %d", name, i)
	}
	return free
}
