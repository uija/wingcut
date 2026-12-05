package library

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
)

func open(t *testing.T) (*Library, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "profiles")
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l, dir
}

func TestBuiltinAirfoils(t *testing.T) {
	l, _ := open(t)
	entries, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		if e.Source != Builtin {
			t.Fatalf("unexpected user entry %q", e.Name)
		}
		names[e.Name] = true
	}
	for _, name := range []string{"Clark Y", "NACA 0012", "NACA 2412", "NACA 4415"} {
		if !names[name] {
			t.Errorf("built-in %q missing in %v", name, names)
		}
	}
}

func TestClarkYShape(t *testing.T) {
	l, _ := open(t)
	a, err := l.Load("clark y")
	if err != nil {
		t.Fatal(err)
	}
	thickness, position := a.Thickness()
	// Clark Y: 11.7 % thick at about 28 % chord.
	if math.Abs(thickness-0.117) > 0.003 || math.Abs(position-0.28) > 0.04 {
		t.Fatalf("thickness %.4f at %.2f", thickness, position)
	}
}

func TestAddAndLoad(t *testing.T) {
	l, dir := open(t)
	naca, _ := airfoil.ParseNACA4("6409")
	a, err := naca.Airfoil(40)
	if err != nil {
		t.Fatal(err)
	}
	a.Name = "My Airfoil / Test"
	if err := l.Add(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "my-airfoil-test.dat")); err != nil {
		t.Fatal(err)
	}
	loaded, err := l.Load("MY AIRFOIL / TEST")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "My Airfoil / Test" || len(loaded.Points) != len(a.Points) {
		t.Fatalf("loaded %q with %d points", loaded.Name, len(loaded.Points))
	}
	entries, _ := l.List()
	found := false
	for _, e := range entries {
		if e.Name == a.Name && e.Source == User {
			found = true
		}
	}
	if !found {
		t.Fatal("added airfoil not listed")
	}
}

func TestAddRejectsDuplicateNames(t *testing.T) {
	l, _ := open(t)
	naca, _ := airfoil.ParseNACA4("0012")
	a, _ := naca.Airfoil(40)
	if err := l.Add(a); !errors.Is(err, ErrExists) {
		t.Fatalf("built-in name accepted: %v", err)
	}
	a.Name = "Twice"
	if err := l.Add(a); err != nil {
		t.Fatal(err)
	}
	a.Name = "twice"
	if err := l.Add(a); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate accepted: %v", err)
	}
}

func TestFileNameCollision(t *testing.T) {
	l, dir := open(t)
	naca, _ := airfoil.ParseNACA4("0012")
	a, _ := naca.Airfoil(40)
	a.Name = "A-B"
	if err := l.Add(a); err != nil {
		t.Fatal(err)
	}
	a.Name = "A B"
	if err := l.Add(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a-b-2.dat")); err != nil {
		t.Fatal(err)
	}
}

func TestBrokenUserFileIsSkipped(t *testing.T) {
	l, dir := open(t)
	if err := os.WriteFile(filepath.Join(dir, "broken.dat"), []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.List(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadUnknown(t *testing.T) {
	l, _ := open(t)
	if _, err := l.Load("does not exist"); err == nil {
		t.Fatal("expected error")
	}
}
