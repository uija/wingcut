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
	if s[3] != "10" || s[20] != "0" || s[1] != "255" || s[21] != "1" || s[5] != "0" || s[103] != "400.000" || s[100] != "80.000" || s[111] != "1000.000" || s[130] != "500.000" {
		t.Fatalf("settings %v", s)
	}
}

func TestLimitSettings(t *testing.T) {
	p := New("m")
	p.Axes[0].NormallyClosed = true
	p.Axes[3].NormallyClosed = true
	s := p.LimitSettings()
	want := map[int]string{5: "0", 21: "1", 40: "1", 41: "2", 42: "5", 43: "6", 44: "9"}
	for n, v := range want {
		if s[n] != v {
			t.Errorf("$%d=%s, want %s", n, s[n], v)
		}
	}
	for i := range p.Axes {
		p.Axes[i].LimitInput = 0
	}
	if s := p.LimitSettings(); s[21] != "0" || s[40] != "0" {
		t.Fatalf("without switches: %v", s)
	}
	if m := p.MotionSettings(); m[44] != "9" || m[100] != "80.000" {
		t.Fatal("motion settings lack the limit settings")
	}
}

func TestHomingSettings(t *testing.T) {
	p := New("m")
	s := p.HomingSettings()
	want := map[int]string{22: "1", 23: "15", 24: "50.000", 25: "500.000", 27: "2.000", 45: "10", 46: "5", 47: "0"}
	for n, v := range want {
		if s[n] != v {
			t.Errorf("$%d=%s, want %s", n, s[n], v)
		}
	}
	p.Axes[1].LimitInput = 0 // Y without switch
	if s := p.HomingSettings(); s[23] != "13" || s[45] != "8" {
		t.Fatalf("without Y: %v", s)
	}
	if p.MotionSettings()[20] != "0" {
		t.Fatal("soft limits on")
	}
}

func TestOldFileKeepsStartingValues(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "old.json"), []byte(`{"name":"Old","axes":[{"travel":400},{},{},{}]}`), 0o600)
	s, _ := Open(dir)
	profiles, err := s.List()
	if err != nil || len(profiles) != 1 {
		t.Fatal(err)
	}
	p := profiles[0]
	if p.HomingSeek != 500 || p.Axes[0].Travel != 400 || p.Axes[1].StepsPerMM != 80 {
		t.Fatalf("loaded %+v", p)
	}
}
