package wing

import (
	"reflect"
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/airfoil/library"
)

func skinWing(skin Skin) *Wing {
	return &Wing{
		Root: Rib{Airfoil: "2412", Chord: 200},
		Sections: []Section{{
			Span: 400, End: Rib{Airfoil: "2412", Chord: 200}, TwistPivot: 25,
			Sheeting: skin.Sheeting, NoseStrip: skin.NoseStrip, TailStrip: skin.TailStrip,
		}},
	}
}

func skinCore(t *testing.T, skin Skin) (outline, core []airfoil.Point) {
	t.Helper()
	shapes, err := skinWing(skin).Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	return shapes[0].Start.Outline, shapes[0].Start.Core
}

func inside(p airfoil.Point, polygon []airfoil.Point) bool {
	in := false
	n := len(polygon)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := polygon[i], polygon[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

func TestNoSkinKeepsOutline(t *testing.T) {
	outline, core := skinCore(t, Skin{})
	if !reflect.DeepEqual(outline, core) {
		t.Fatal("core differs from the outline without sheeting")
	}
}

func TestSheetingOffsetsTheCore(t *testing.T) {
	outline, core := skinCore(t, Skin{Sheeting: 2})
	if len(core) < 10 {
		t.Fatalf("%d core points", len(core))
	}
	near2 := 0
	for _, p := range core {
		d := distanceToOutline(p, outline)
		if d < 2-1e-6 || !inside(p, outline) {
			t.Fatalf("core point %v only %.4f mm inside", p, d)
		}
		if d < 2.01 {
			near2++
		}
	}
	// Apart from the cut at the trailing edge the core follows the outline.
	if near2 < len(core)*9/10 {
		t.Fatalf("only %d of %d core points are 2 mm inside", near2, len(core))
	}
	n := len(core)
	for i := range n {
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if _, ok := segmentIntersection(core[i], core[(i+1)%n], core[j], core[(j+1)%n]); ok {
				t.Fatalf("core crosses itself at %d/%d", i, j)
			}
		}
	}
	// The core ends where it reaches the minimum thickness.
	_, maxX, _, _ := extent(core)
	near(t, "core thickness at its end", thicknessAt(core, maxX-1e-9), MinCoreThickness, 0.05)
	// The thickest place loses twice the sheeting.
	_, position := naca(t, "2412").Thickness()
	x := position * 200
	near(t, "thickness", thicknessAt(core, x), thicknessAt(outline, x)-4, 0.1)
}

func TestEdgeStripsCutTheCore(t *testing.T) {
	_, core := skinCore(t, Skin{Sheeting: 1.5, NoseStrip: 10, TailStrip: 30})
	minX, maxX, _, _ := extent(core)
	near(t, "core front", minX, 10, 1e-9)
	near(t, "core back", maxX, 170, 1e-9)

	// Strips alone, without sheeting, cut the outline straight.
	outline, core := skinCore(t, Skin{NoseStrip: 5, TailStrip: 20})
	minX, maxX, _, _ = extent(core)
	near(t, "core front", minX, 5, 1e-9)
	near(t, "core back", maxX, 180, 1e-9)
	near(t, "thickness at the cut", thicknessAt(core, 180-1e-9), thicknessAt(outline, 180), 0.01)
}

func TestTooMuchSheetingLeavesNoCore(t *testing.T) {
	_, core := skinCore(t, Skin{Sheeting: 15})
	if core != nil {
		t.Fatalf("core with %d points", len(core))
	}
}

func TestSkinValidation(t *testing.T) {
	w := skinWing(Skin{Sheeting: -1})
	if w.Validate() == nil {
		t.Fatal("negative sheeting accepted")
	}
	w = skinWing(Skin{NoseStrip: 100, TailStrip: 100})
	if w.Validate() == nil {
		t.Fatal("strips filling the chord accepted")
	}
}

func TestSheetingOnAllBuiltinAirfoils(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	entries, err := lib.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		a, err := lib.Load(e.Name)
		if err != nil {
			t.Fatal(err)
		}
		for _, chord := range []float64{80, 200, 350} {
			for _, sheeting := range []float64{0.6, 1.5, 3} {
				scaled := make([]airfoil.Point, len(a.Points))
				for i, p := range a.Points {
					scaled[i] = airfoil.Point{X: p.X * chord, Y: p.Y * chord}
				}
				core := coreOutline(scaled, chord, Skin{Sheeting: sheeting})
				thick, _ := a.Thickness()
				if core == nil {
					if thick*chord > 2*sheeting+MinCoreThickness+1 {
						t.Fatalf("%s, %v mm chord, %v mm sheeting: no core", e.Name, chord, sheeting)
					}
					continue
				}
				n := len(core)
				for i := range n {
					for j := i + 2; j < n; j++ {
						if i == 0 && j == n-1 {
							continue
						}
						if _, ok := segmentIntersection(core[i], core[(i+1)%n], core[j], core[(j+1)%n]); ok {
							t.Fatalf("%s, %v mm chord, %v mm sheeting: core crosses itself", e.Name, chord, sheeting)
						}
					}
				}
			}
		}
	}
}

func TestChannelsLieUnderTheSheeting(t *testing.T) {
	w := skinWing(Skin{Sheeting: 2})
	w.Sections[0].Cutouts = []Cutout{{Shape: Rectangular, Position: 30, PositionUnit: Percent, Width: 10, Height: 3, Placement: TopBottom}}
	shapes, err := w.Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	rib := shapes[0].Start
	if len(rib.Cutouts) != 2 {
		t.Fatalf("%d channels", len(rib.Cutouts))
	}
	for k, upper := range []bool{true, false} {
		c := rib.Cutouts[k]
		// The open side runs along the core, 2 mm inside the outline.
		for _, p := range c[:9] {
			near(t, "channel edge below the sheeting", distanceToOutline(p, rib.Outline), 2, 0.02)
		}
		// The depth is measured from the core surface.
		top, _ := polygonSurface(rib.Core, 60, upper)
		depth := top - c[len(c)-1].Y
		if !upper {
			depth = -depth
		}
		near(t, "channel depth", depth, 3, 0.02)
	}
}
