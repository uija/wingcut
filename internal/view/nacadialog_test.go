package view

import (
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/ui"
)

func TestNACASliderRoundTrip(t *testing.T) {
	s := nacaSlider{min: 1, max: 40}
	for v := 1; v <= 40; v++ {
		s.set(v)
		if s.value() != v {
			t.Fatalf("set %d, got %d", v, s.value())
		}
	}
	s.set(99)
	if s.value() != 40 {
		t.Fatalf("not clamped: %d", s.value())
	}
}

func TestNACADialogComparesWithPrevious(t *testing.T) {
	var reviewed *airfoil.Airfoil
	d := newNACADialog(&ui.Style{}, func(a *airfoil.Airfoil, _ string) { reviewed = a })
	d.Open()
	if d.codeEditor.Text() != "2412" || d.current.Name != "NACA 2412" || d.previous != nil {
		t.Fatalf("start state: %q %v %v", d.codeEditor.Text(), d.current, d.previous)
	}

	d.codeEditor.SetText("0012")
	d.codeChanged()
	if d.current.Name != "NACA 0012" || d.previous.Name != "NACA 2412" {
		t.Fatalf("after typing: %s, previous %s", d.current.Name, d.previous.Name)
	}
	if d.thickness.value() != 12 || d.camber.value() != 0 {
		t.Fatal("sliders do not follow the typed code")
	}

	d.codeEditor.SetText("12")
	d.codeChanged()
	if d.error == "" || d.current.Name != "NACA 0012" {
		t.Fatal("invalid code replaced the airfoil")
	}

	d.camber.set(4)
	d.position.set(0)
	d.thickness.set(15)
	d.slidersChanged()
	if d.current.Name != "NACA 4115" || d.codeEditor.Text() != "4115" || d.error != "" {
		t.Fatalf("sliders: %s %q %q", d.current.Name, d.codeEditor.Text(), d.error)
	}

	d.camber.set(0)
	d.position.set(6)
	d.slidersChanged()
	if d.current.Name != "NACA 0015" {
		t.Fatalf("symmetric airfoil keeps camber position: %s", d.current.Name)
	}

	d.use()
	if reviewed == nil || reviewed.Name != "NACA 0015" || d.open {
		t.Fatal("use did not hand the airfoil over")
	}
}
