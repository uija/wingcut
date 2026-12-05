package view

import (
	"gioui.org/layout"
	"gioui.org/op"
	"math"
	"slices"
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/wing"
)

func testShapes(t *testing.T) []wing.SectionShape {
	t.Helper()
	return testShapesWith(t, func(*wing.Wing) {})
}

// testShapesWith computes the test wing after change.
func testShapesWith(t *testing.T, change func(*wing.Wing)) []wing.SectionShape {
	t.Helper()
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := wing.New()
	w.Sections = append(w.Sections, wing.Section{Span: 200, End: wing.Rib{Airfoil: "NACA 2412", Chord: 100}, TwistPivot: 25, Dihedral: 8})
	w.Sections[0].Cutouts = []wing.Cutout{{Shape: wing.Round, Position: 30, PositionUnit: wing.Percent, Diameter: 6, Placement: wing.Center}}
	change(w)
	shapes, err := w.Shape(lib)
	if err != nil {
		t.Fatal(err)
	}
	return shapes
}

func TestPlanformMirrorsHalves(t *testing.T) {
	shapes := testShapes(t)
	style := &ui.Style{}
	single := planformView(style, shapes, false, 0)
	both := planformView(style, shapes, true, 0)
	// Two sections, one cutout line in the first.
	if len(single.Contours) != 3 || len(both.Contours) != 6 {
		t.Fatalf("%d / %d contours", len(single.Contours), len(both.Contours))
	}
	outline := single.Contours[0].Points
	if outline[0].X != 0 || outline[1].X != 500 || outline[0].Y != 0 || outline[3].Y != -200 {
		t.Fatalf("root section outline %v", outline)
	}
}

func TestRibViewShowsBothRibsWithCutouts(t *testing.T) {
	shapes := testShapes(t)
	view := ribView(&ui.Style{}, shapes, 0)
	if len(view.Contours) != 4 {
		t.Fatalf("%d contours", len(view.Contours))
	}
	if root := ribView(&ui.Style{}, shapes, rootSelected); len(root.Contours) != 2 {
		t.Fatalf("root view has %d contours", len(root.Contours))
	}
	second := ribView(&ui.Style{}, shapes, 1)
	minX := math.Inf(1)
	for _, p := range second.Contours[0].Points {
		minX = min(minX, p.X)
	}
	if math.Abs(minX) > 1e-9 {
		t.Fatalf("start rib not moved to the section's origin: %v", minX)
	}
}

func TestRibPointTiltsWithDihedral(t *testing.T) {
	p := ribPoint3(airfoil.Point{X: 10, Y: 5}, wing.Point3{Y: 100, Z: 20}, 90-1e-9, 1)
	if math.Abs(p.Y-95) > 1e-6 || math.Abs(p.Z-20) > 1e-6 || p.X != 10 {
		t.Fatalf("%+v", p)
	}
	mirrored := ribPoint3(airfoil.Point{X: 10, Y: 5}, wing.Point3{Y: 100}, 0, -1)
	if mirrored.Y != -100 || mirrored.Z != 5 {
		t.Fatalf("%+v", mirrored)
	}
}

func TestWireframeHasRibsAndSpanLines(t *testing.T) {
	shapes := testShapes(t)
	view := wireframeView(&ui.Style{}, shapes, true, 0, newCamera(-25, 20))
	perSection := 2 + 2*len(stationFractions) + 1
	// Section 1 has one round cutout: two circles and four corner lines.
	perCutout := 2 + 4
	if len(view.Contours) != 2*(len(shapes)*perSection+perCutout) {
		t.Fatalf("%d contours", len(view.Contours))
	}
}

func TestCornersOfCutouts(t *testing.T) {
	rect := []airfoil.Point{{X: 0, Y: 2}, {X: 8, Y: 2}, {X: 8, Y: 0}, {X: 0, Y: 0}}
	if got := corners(rect); !slices.Equal(got, []int{0, 1, 2, 3}) {
		t.Fatalf("rectangle corners %v", got)
	}
	shapes := testShapes(t)
	circle := shapes[0].Start.Cutouts[0]
	if got := corners(circle); len(got) != 4 {
		t.Fatalf("circle corners %v", got)
	}
}

func TestStationsMatchAcrossAirfoils(t *testing.T) {
	shapes := testShapes(t)
	// Clark Y and NACA 2412 have different point counts.
	start, end := stations(shapes[1].Start.Outline), stations(shapes[1].End.Outline)
	if len(start) != len(end) {
		t.Fatal("different station counts")
	}
	le := len(stationFractions)
	for _, s := range [][]airfoil.Point{start, end} {
		if s[le].X > s[le-1].X || s[le].X > s[le+1].X {
			t.Fatalf("leading edge station is not the front-most point: %v", s)
		}
		if s[0].X < s[1].X {
			t.Fatalf("first station is not at the trailing edge: %v", s)
		}
	}
}

func TestSphereExtentDoesNotDependOnAngle(t *testing.T) {
	shapes := testShapes(t)
	size := func(e []airfoil.Point) float64 { return e[1].X - e[0].X }
	a := sphereExtent(shapes, true, newCamera(-25, 20))
	b := sphereExtent(shapes, true, newCamera(70, -40))
	if math.Abs(size(a)-size(b)) > 1e-9 {
		t.Fatalf("extent changes with the angle: %v / %v", size(a), size(b))
	}
}

func TestScopeSwitchRefitsView(t *testing.T) {
	var p preview
	var ops op.Ops
	gtx := layout.Context{Ops: &ops}
	nav := p.nav(preview3D)
	nav.Zoom, nav.Azimuth = 3, 40
	p.scope[1].Click()
	p.update(gtx)
	if !p.sectionOnly || nav.Zoom != 1 || nav.Azimuth != 40 {
		t.Fatalf("section only %v, zoom %v, azimuth %v", p.sectionOnly, nav.Zoom, nav.Azimuth)
	}
	p.scope[0].Click()
	p.update(gtx)
	if p.sectionOnly {
		t.Fatal("still section only")
	}
}

func TestRibViewShowsCore(t *testing.T) {
	plain := ribView(&ui.Style{}, testShapes(t), 0)
	skinned := ribView(&ui.Style{}, testShapesWith(t, func(w *wing.Wing) {
		w.Sections[0].Sheeting = 1.5
	}), 0)
	// Both ribs get their core.
	if len(skinned.Contours) != len(plain.Contours)+2 {
		t.Fatalf("%d / %d contours", len(plain.Contours), len(skinned.Contours))
	}
}
