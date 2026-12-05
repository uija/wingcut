package wing

import (
	"bytes"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
)

type source map[string]*airfoil.Airfoil

func (s source) Load(name string) (*airfoil.Airfoil, error) {
	if a, ok := s[name]; ok {
		return a, nil
	}
	return nil, errors.New("unknown airfoil")
}

func naca(t *testing.T, code string) *airfoil.Airfoil {
	t.Helper()
	n, err := airfoil.ParseNACA4(code)
	if err != nil {
		t.Fatal(err)
	}
	a, err := n.Airfoil(80)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func testSource(t *testing.T) source {
	return source{"0012": naca(t, "0012"), "2412": naca(t, "2412")}
}

func near(t *testing.T, what string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Fatalf("%s: got %.4f, want %.4f", what, got, want)
	}
}

func extent(points []airfoil.Point) (minX, maxX, minY, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, p := range points {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	return
}

func twoSections() *Wing {
	return &Wing{
		Name:     "Test",
		Mirrored: true,
		Root:     Rib{Airfoil: "0012", Chord: 200},
		Sections: []Section{
			{Span: 400, End: Rib{Airfoil: "0012", Chord: 180}, Sweep: 10, TwistPivot: 25},
			{Span: 300, End: Rib{Airfoil: "2412", Chord: 120, Thickness: 9}, Sweep: 30, Twist: -2, TwistPivot: 25, Dihedral: 6},
		},
	}
}

func TestSectionsAreChained(t *testing.T) {
	w := twoSections()
	shapes, err := w.Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Start(1), w.Sections[0].End) {
		t.Fatal("second section does not start with the end of the first")
	}
	if shapes[1].Start.LeadingEdge != shapes[0].End.LeadingEdge || shapes[1].StartPosition != shapes[0].EndPosition {
		t.Fatal("second section is not placed at the end of the first")
	}
	near(t, "end leading edge", shapes[1].End.LeadingEdge, 40, 1e-9)
}

func TestChordSweepAndThickness(t *testing.T) {
	shapes, err := twoSections().Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	minX, maxX, minY, maxY := extent(shapes[0].End.Outline)
	near(t, "leading edge", minX, 10, 1e-6)
	near(t, "chord", maxX-minX, 180, 1e-6)
	near(t, "thickness", maxY-minY, 0.12*180, 0.3)

	tip := shapes[1].End
	if tip.Twist != -2 {
		t.Fatalf("twist %v", tip.Twist)
	}
	// Thickness 9 % of 120 mm.
	_, _, minY, maxY = extent(tip.Outline)
	if maxY-minY < 0.09*120-0.5 || maxY-minY > 0.09*120+3 {
		t.Fatalf("tip height %.2f", maxY-minY)
	}
}

func TestTwistTurnsAroundPivot(t *testing.T) {
	w := &Wing{
		Root: Rib{Airfoil: "0012", Chord: 100},
		Sections: []Section{{
			Span: 100, End: Rib{Airfoil: "0012", Chord: 100}, Twist: 10, TwistPivot: 50,
		}},
	}
	src := testSource(t)
	shapes, err := w.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	outline := shapes[0].End.Outline
	// The point that was the leading edge before turning.
	le := outline[src["0012"].LeadingEdge()]
	// Nose up by 10° around 50 mm: the nose rises by 50·sin(10°).
	near(t, "nose height", le.Y, 50*math.Sin(10*math.Pi/180), 0.3)
	// The trailing edge drops.
	if outline[0].Y >= 0 {
		t.Fatalf("trailing edge did not drop: %v", outline[0])
	}
}

func TestDihedralPositions(t *testing.T) {
	shapes, err := twoSections().Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	end := shapes[1].EndPosition
	near(t, "outer span", end.Y, 400+300*math.Cos(6*math.Pi/180), 1e-9)
	near(t, "outer height", end.Z, 300*math.Sin(6*math.Pi/180), 1e-9)
}

func center(points []airfoil.Point) airfoil.Point {
	minX, maxX, minY, maxY := extent(points)
	return airfoil.Point{X: (minX + maxX) / 2, Y: (minY + maxY) / 2}
}

func TestCutoutPositions(t *testing.T) {
	w := twoSections()
	w.Sections[0].Cutouts = []Cutout{
		{Shape: Rectangular, Placement: Center, Position: 30, PositionUnit: Percent, Width: 10, Height: 6, Offset: 2},
		{Shape: Round, Position: 50, PositionUnit: Millimeter, Diameter: 8},
	}
	shapes, err := w.Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	start, end := shapes[0].Start.Cutouts, shapes[0].End.Cutouts
	if len(start) != 2 || len(end) != 2 {
		t.Fatalf("%d/%d cutouts", len(start), len(end))
	}
	// Percent follows the chord, symmetric airfoil: camber 0, offset 2.
	near(t, "rect start x", center(start[0]).X, 60, 1e-6)
	near(t, "rect end x", center(end[0]).X, 10+54, 1e-6)
	near(t, "rect y", center(start[0]).Y, 2, 1e-6)
	// Millimeters stay the same distance from each nose.
	near(t, "round start x", center(start[1]).X, 50, 1e-6)
	near(t, "round end x", center(end[1]).X, 10+50, 1e-6)
	_, _, minY, maxY := extent(start[1])
	near(t, "diameter", maxY-minY, 8, 1e-6)
}

func TestJoinerFollowsStraightRod(t *testing.T) {
	w := &Wing{
		Root: Rib{Airfoil: "0012", Chord: 200},
		Sections: []Section{{
			Span: 300, End: Rib{Airfoil: "0012", Chord: 160}, Sweep: 20, Dihedral: 5,
			Cutouts: []Cutout{{Shape: Round, Position: 40, PositionUnit: Percent, Diameter: 10, Joiner: true}},
		}},
	}
	shapes, err := w.Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	start := center(shapes[0].Start.Cutouts[0])
	end := center(shapes[0].End.Cutouts[0])
	// The rod keeps its x in flight direction.
	near(t, "joiner x", end.X, start.X, 1e-6)
	// Positive dihedral: the rod sits lower at the outer rib.
	near(t, "joiner drop", start.Y-end.Y, 300*math.Tan(5*math.Pi/180), 1e-6)

	w.Sections[0].Cutouts[0].Joiner = false
	shapes, _ = w.Shape(testSource(t))
	end = center(shapes[0].End.Cutouts[0])
	near(t, "no joiner y", end.Y, 0, 1e-6)
	near(t, "no joiner x", end.X, 20+0.4*160, 1e-6)
}

func TestChannelsReachTheSurface(t *testing.T) {
	w := twoSections()
	w.Sections[0].Cutouts = []Cutout{{Shape: Rectangular, Placement: TopBottom, Position: 30, PositionUnit: Percent, Width: 6, Height: 3}}
	src := testSource(t)
	shapes, err := w.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	cutouts := shapes[0].Start.Cutouts
	if len(cutouts) != 2 {
		t.Fatalf("%d channels", len(cutouts))
	}
	surface := src["0012"].UpperAt(0.3) * 200
	_, _, minY, maxY := extent(cutouts[0])
	near(t, "upper channel top", maxY, surface, 0.05)
	near(t, "upper channel depth", surface-minY, 3, 0.05)
	_, _, minY, _ = extent(cutouts[1])
	near(t, "lower channel bottom", minY, -surface, 0.05)
}

func TestValidation(t *testing.T) {
	w := twoSections()
	w.Sections[1].Span = 0
	w.Sections[0].End.Airfoil = ""
	w.Sections[0].Cutouts = []Cutout{{Shape: Round, PositionUnit: Percent, Position: 120, Diameter: 5}}
	err := w.Validate()
	if err == nil {
		t.Fatal("invalid wing accepted")
	}
	var wingErrors []*Error
	for _, e := range err.(interface{ Unwrap() []error }).Unwrap() {
		var we *Error
		if errors.As(e, &we) {
			wingErrors = append(wingErrors, we)
		}
	}
	if len(wingErrors) != 3 {
		t.Fatalf("%d errors: %v", len(wingErrors), err)
	}
	if _, err := (&Wing{Root: Rib{Airfoil: "0012", Chord: 1}}).Shape(testSource(t)); err == nil {
		t.Fatal("wing without sections accepted")
	}
}

func TestUnknownAirfoil(t *testing.T) {
	w := twoSections()
	w.Root.Airfoil = "missing"
	if _, err := w.Shape(testSource(t)); err == nil {
		t.Fatal("unknown airfoil accepted")
	}
}

func TestSaveAndLoad(t *testing.T) {
	w := twoSections()
	w.Sections[1].Cutouts = []Cutout{{Shape: Round, Position: 25, PositionUnit: Percent, Diameter: 6, Joiner: true, EntryFromTop: true}}
	path := filepath.Join(t.TempDir(), "test"+FileExtension)
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	w.Write(&a)
	loaded.Write(&b)
	if a.String() != b.String() {
		t.Fatalf("round trip changed the wing:\n%s\n%s", a.String(), b.String())
	}
	if _, err := Read(bytes.NewBufferString(`{"version": 99, "wing": {}}`)); err == nil {
		t.Fatal("unknown version accepted")
	}
}

func TestNewIsValid(t *testing.T) {
	if err := New().Validate(); err != nil {
		t.Fatal(err)
	}
}
