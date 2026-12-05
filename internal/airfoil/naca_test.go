package airfoil

import (
	"bytes"
	"math"
	"testing"
)

func TestParseNACA4(t *testing.T) {
	for _, code := range []string{"2412", "NACA 2412", "naca2412", " NACA2412 "} {
		n, err := ParseNACA4(code)
		if err != nil {
			t.Fatalf("%q: %v", code, err)
		}
		if n != (NACA4{Camber: 2, CamberPos: 4, Thickness: 12}) {
			t.Fatalf("%q: %+v", code, n)
		}
		if n.Name() != "NACA 2412" {
			t.Fatalf("name %q", n.Name())
		}
	}
}

func TestParseNACA4Invalid(t *testing.T) {
	for _, code := range []string{"", "241", "24120", "24a2", "2012", "0000", "0050", "-412"} {
		if _, err := ParseNACA4(code); err == nil {
			t.Errorf("%q accepted", code)
		}
	}
}

func TestNACA0012Thickness(t *testing.T) {
	a, err := NACA4{Thickness: 12}.Airfoil(NACADefaultPoints)
	if err != nil {
		t.Fatal(err)
	}
	thickness, position := a.Thickness()
	if math.Abs(thickness-0.12) > 0.001 || math.Abs(position-0.30) > 0.02 {
		t.Fatalf("thickness %.4f at %.2f", thickness, position)
	}
	for i, p := range a.Upper() {
		if math.Abs(p.Y+a.Lower()[i].Y) > 1e-12 {
			t.Fatal("NACA 0012 is not symmetric")
		}
	}
}

func TestNACA2412Camber(t *testing.T) {
	a, err := NACA4{Camber: 2, CamberPos: 4, Thickness: 12}.Airfoil(NACADefaultPoints)
	if err != nil {
		t.Fatal(err)
	}
	upper, lower := a.Upper(), a.Lower()
	best, bestX := 0.0, 0.0
	for i := 0; i <= 100; i++ {
		x := float64(i) / 100
		camber := (interpolate(upper, x) + interpolate(lower, x)) / 2
		if camber > best {
			best, bestX = camber, x
		}
	}
	if math.Abs(best-0.02) > 0.001 || math.Abs(bestX-0.4) > 0.03 {
		t.Fatalf("camber %.4f at %.2f", best, bestX)
	}
}

func TestNACAPassesImportCheck(t *testing.T) {
	for _, n := range []NACA4{{0, 0, 9}, {2, 4, 12}, {4, 4, 15}, {6, 3, 18}, {9, 9, 40}} {
		a, err := n.Airfoil(NACADefaultPoints)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := a.WriteSelig(&buf); err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(&buf); err != nil {
			t.Fatalf("%s: %v", n.Name(), err)
		}
	}
}

func TestWithThicknessKeepsCamber(t *testing.T) {
	a, _ := NACA4{Camber: 4, CamberPos: 4, Thickness: 12}.Airfoil(NACADefaultPoints)
	thin := a.WithThickness(0.08)
	thickness, _ := thin.Thickness()
	if math.Abs(thickness-0.08) > 0.001 {
		t.Fatalf("thickness %.4f", thickness)
	}
	for _, x := range []float64{0.1, 0.4, 0.8} {
		before := (a.UpperAt(x) + a.LowerAt(x)) / 2
		after := (thin.UpperAt(x) + thin.LowerAt(x)) / 2
		if math.Abs(before-after) > 0.0005 {
			t.Fatalf("camber at %.1f changed from %.4f to %.4f", x, before, after)
		}
	}
	if a.Points[5] == thin.Points[5] {
		t.Fatal("original changed or copy not scaled")
	}
}
