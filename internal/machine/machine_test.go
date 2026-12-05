package machine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreKeepsFileOnRename(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "machines"))
	if err != nil {
		t.Fatal(err)
	}
	p := New("Werkstatt")
	p.Axes[2].StepsPerMM = 81.5
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	if p.ID() != "werkstatt" {
		t.Fatalf("id %q", p.ID())
	}
	p.Name = "Keller"
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	profiles, err := s.List()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("%d profiles, %v", len(profiles), err)
	}
	got := profiles[0]
	if got.Name != "Keller" || got.ID() != "werkstatt" || got.Axes[2].StepsPerMM != 81.5 {
		t.Fatalf("loaded %+v", got)
	}
}

func TestStoreSeveralProfiles(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := New("Machine"), New("machine")
	for _, p := range []*Profile{a, b} {
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if a.ID() == b.ID() {
		t.Fatal("same file for two profiles")
	}
	if err := s.Delete(a); err != nil {
		t.Fatal(err)
	}
	profiles, err := s.List()
	if err != nil || len(profiles) != 1 || profiles[0].ID() != b.ID() {
		t.Fatalf("after delete: %d profiles, %v", len(profiles), err)
	}
}

func TestStoreSkipsBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.Save(New("Good"))
	os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600)
	profiles, err := s.List()
	if len(profiles) != 1 || err == nil {
		t.Fatalf("%d profiles, error %v", len(profiles), err)
	}
}

func TestFreeName(t *testing.T) {
	profiles := []*Profile{New("Machine"), New("machine 2")}
	if got := FreeName(profiles, "Machine"); got != "Machine 3" {
		t.Fatalf("got %q", got)
	}
	if got := FreeName(profiles, "Keller"); got != "Keller" {
		t.Fatalf("got %q", got)
	}
}

func TestMotionSettings(t *testing.T) {
	p := New("m")
	p.Axes[1].Invert = true
	p.Axes[3].Invert = true
	p.Axes[3].StepsPerMM = 400
	s := p.MotionSettings()
	if s[3] != "10" || s[20] != "0" || s[1] != "255" || s[21] != "0" || s[5] != "0" || s[103] != "400.000" || s[100] != "80.000" || s[111] != "1000.000" || s[130] != "500.000" {
		t.Fatalf("settings %v", s)
	}
}

func TestHardLimitsWithLimitSwitch(t *testing.T) {
	p := New("m")
	p.Axes[2].LimitSwitch = true
	if s := p.MotionSettings(); s[21] != "1" {
		t.Fatalf("$21=%s", s[21])
	}
}

func TestNormallyClosedLimits(t *testing.T) {
	p := New("m")
	p.LimitsNormallyClosed = true
	if s := p.MotionSettings(); s[5] != "1" {
		t.Fatalf("$5=%s", s[5])
	}
}
