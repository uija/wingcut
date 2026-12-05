package wing

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

// surfaceAt returns the upper and lower height in mm at chord fraction u of
// a rib, measured from its leading edge without twist.
func surfaceAt(t *testing.T, r Rib, src AirfoilSource, u float64) (upper, lower float64) {
	t.Helper()
	a, err := ribAirfoil(r, src.Load)
	if err != nil {
		t.Fatal(err)
	}
	return a.UpperAt(u) * r.Chord, a.LowerAt(u) * r.Chord
}

// checkCut compares rib against what the wire cuts at fraction f between
// start and end of the unsplit section.
func checkCut(t *testing.T, start, end, rib Rib, f float64, src AirfoilSource) {
	t.Helper()
	near(t, "chord", rib.Chord, start.Chord+f*(end.Chord-start.Chord), 1e-9)
	for _, u := range []float64{0.02, 0.1, 0.25, 0.4, 0.6, 0.8, 0.95} {
		su, sl := surfaceAt(t, start, src, u)
		eu, el := surfaceAt(t, end, src, u)
		gu, gl := surfaceAt(t, rib, src, u)
		near(t, "upper surface", gu, su+f*(eu-su), 0.02)
		near(t, "lower surface", gl, sl+f*(el-sl), 0.02)
	}
}

func aerobaticWing() *Wing {
	return &Wing{
		Name: "Aerobatic", Mirrored: true,
		Root: Rib{Airfoil: "0012", Chord: 300},
		Sections: []Section{{
			Span: 500, End: Rib{Airfoil: "0012", Chord: 150}, TwistPivot: 25,
			Cutouts: []Cutout{
				{Shape: Round, Position: 30, PositionUnit: Percent, Diameter: 8, Placement: Center, Joiner: true},
				{Shape: Rectangular, Position: 35, PositionUnit: Percent, Width: 8, Height: 2, Placement: TopBottom},
			},
		}},
	}
}

func TestSplitSameAirfoil(t *testing.T) {
	w := aerobaticWing()
	src := testSource(t)
	before, _ := w.Shape(src)
	dropped, err := w.Split(0, 200, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Sections) != 2 {
		t.Fatalf("%d sections", len(w.Sections))
	}
	middle := w.Sections[0].End
	if middle.Mixed() || middle.Airfoil != "0012" || middle.Thickness != 0 {
		t.Fatalf("middle rib %+v", middle)
	}
	near(t, "middle chord", middle.Chord, 240, 1e-9)
	near(t, "spans", w.Sections[0].Span+w.Sections[1].Span, 500, 1e-9)

	// The joiner stays in the first part, the channels are in both.
	if dropped != 1 || len(w.Sections[0].Cutouts) != 2 || len(w.Sections[1].Cutouts) != 1 {
		t.Fatalf("dropped %d, cutouts %d / %d", dropped, len(w.Sections[0].Cutouts), len(w.Sections[1].Cutouts))
	}

	after, err := w.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	// The outer end is unchanged.
	if !reflect.DeepEqual(before[0].End.Outline, after[1].End.Outline) || before[0].EndPosition != after[1].EndPosition {
		t.Fatal("the outer rib moved")
	}
	near(t, "split position", after[0].EndPosition.Y, 200, 1e-9)
}

func TestSplitBlendsDifferentAirfoils(t *testing.T) {
	w := twoSections()
	src := testSource(t)
	start, end := w.Start(1), w.Sections[1].End
	if _, err := w.Split(1, 100, src); err != nil {
		t.Fatal(err)
	}
	middle := w.Sections[1].End
	if !middle.Mixed() || len(middle.Mix) != 2 {
		t.Fatalf("middle rib %+v", middle)
	}
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	checkCut(t, start, end, middle, 100.0/300, src)

	// Sweep and twist are shared in proportion.
	near(t, "sweep", w.Sections[1].Sweep+w.Sections[2].Sweep, 30, 1e-9)
	near(t, "first sweep", w.Sections[1].Sweep, 10, 1e-9)
	near(t, "first twist", w.Sections[1].Twist, -2.0/3, 1e-9)

	// Splitting again next to a blended rib blends the blend.
	if _, err := w.Split(2, 100, src); err != nil {
		t.Fatal(err)
	}
	checkCut(t, start, end, w.Sections[2].End, 200.0/300, src)
}

func TestSplitSameAirfoilDifferentThickness(t *testing.T) {
	src := testSource(t)
	w := &Wing{Root: Rib{Airfoil: "2412", Chord: 200}, Sections: []Section{{
		Span: 400, End: Rib{Airfoil: "2412", Chord: 100, Thickness: 8}, TwistPivot: 25,
	}}}
	start, end := w.Root, w.Sections[0].End
	if _, err := w.Split(0, 100, src); err != nil {
		t.Fatal(err)
	}
	middle := w.Sections[0].End
	if middle.Mixed() || middle.Thickness <= 8 || middle.Thickness >= 12 {
		t.Fatalf("middle rib %+v", middle)
	}
	checkCut(t, start, end, middle, 0.25, src)
}

func TestSplitPositionMustBeInside(t *testing.T) {
	src := testSource(t)
	for _, at := range []float64{0, -5, 500, 600} {
		w := aerobaticWing()
		if _, err := w.Split(0, at, src); !errors.Is(err, ErrSplitPosition) {
			t.Fatalf("split at %v: %v", at, err)
		}
		if len(w.Sections) != 1 {
			t.Fatal("wing changed")
		}
	}
}

func TestMixedRibIsSaved(t *testing.T) {
	w := twoSections()
	if _, err := w.Split(1, 150, testSource(t)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := w.Write(&buf); err != nil {
		t.Fatal(err)
	}
	loaded, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, w) {
		t.Fatal("blend lost when saving")
	}
	label := w.Sections[1].End.AirfoilLabel()
	if label == "" || !bytes.Contains([]byte(label), []byte("% 0012")) || !bytes.Contains([]byte(label), []byte("% 2412")) {
		t.Fatalf("label %q", label)
	}
}

func TestInvalidBlend(t *testing.T) {
	w := twoSections()
	w.Sections[0].End = Rib{Chord: 180, Mix: []MixPart{{Airfoil: "0012", Weight: 0.5}, {Airfoil: "2412", Weight: 0.4}}}
	if err := w.Validate(); err == nil {
		t.Fatal("weights that do not add up to 1 are accepted")
	}
	w.Sections[0].End.Mix[1].Weight = 0.5
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
}
