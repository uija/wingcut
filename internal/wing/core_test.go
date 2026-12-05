package wing

import (
	"math"
	"reflect"
	"testing"
)

func TestCoreEqualsSectionWithoutRibs(t *testing.T) {
	shapes, err := twoSections().Shape(testSource(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range shapes {
		if !reflect.DeepEqual(s.CoreStart, s.Start) || !reflect.DeepEqual(s.CoreEnd, s.End) ||
			s.CoreStartPosition != s.StartPosition || s.CoreEndPosition != s.EndPosition {
			t.Fatal("core differs from the section without ribs")
		}
	}
}

func TestRibsShortenTheCore(t *testing.T) {
	src := testSource(t)
	w := twoSections()
	w.Sections[1].InnerRib, w.Sections[1].OuterRib = 3, 2
	shapes, err := w.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	s := shapes[1]
	// The surface itself is unchanged.
	plain, _ := twoSections().Shape(src)
	if !reflect.DeepEqual(plain[1].End, s.End) || plain[1].EndPosition != s.EndPosition {
		t.Fatal("ribs changed the surface")
	}
	near(t, "core start along the span", distance3(s.StartPosition, s.CoreStartPosition), 3, 1e-9)
	near(t, "core end along the span", distance3(s.CoreEndPosition, s.EndPosition), 2, 1e-9)
	near(t, "core start chord", s.CoreStart.Chord, 180+3.0/300*(120-180), 1e-9)

	// The core face is what splitting there would give.
	split := twoSections()
	if _, err := split.Split(1, 3, src); err != nil {
		t.Fatal(err)
	}
	splitShapes, err := split.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	a, b := s.CoreStart.Outline, splitShapes[1].End.Outline
	minA, maxA, lowA, highA := extent(a)
	minB, maxB, lowB, highB := extent(b)
	for _, d := range [][2]float64{{minA, minB}, {maxA, maxB}, {lowA, lowB}, {highA, highB}} {
		near(t, "core outline", d[0], d[1], 0.02)
	}
}

func TestJoinerStaysStraightInTheCore(t *testing.T) {
	src := testSource(t)
	w := twoSections()
	w.Sections[1].Cutouts = []Cutout{{Shape: Round, Position: 30, PositionUnit: Percent, Diameter: 6, Placement: Center, Joiner: true}}
	w.Sections[1].InnerRib = 30
	shapes, err := w.Shape(src)
	if err != nil {
		t.Fatal(err)
	}
	s := shapes[1]
	start, core, end := center(s.Start.Cutouts[0]), center(s.CoreStart.Cutouts[0]), center(s.End.Cutouts[0])
	f := 30.0 / 300
	near(t, "joiner x", core.X, start.X+f*(end.X-start.X), 1e-9)
	near(t, "joiner y", core.Y, start.Y+f*(end.Y-start.Y), 1e-9)
}

func TestRibValidation(t *testing.T) {
	w := twoSections()
	w.Sections[0].InnerRib = -1
	if w.Validate() == nil {
		t.Fatal("negative rib accepted")
	}
	w.Sections[0].InnerRib, w.Sections[0].OuterRib = 200, 200
	if w.Validate() == nil {
		t.Fatal("ribs filling the section accepted")
	}
}

func TestSplitKeepsRibsAtTheEnds(t *testing.T) {
	w := twoSections()
	w.Sections[1].InnerRib, w.Sections[1].OuterRib = 3, 2
	if _, err := w.Split(1, 2, testSource(t)); err == nil {
		t.Fatal("split inside the inner rib accepted")
	}
	if _, err := w.Split(1, 100, testSource(t)); err != nil {
		t.Fatal(err)
	}
	first, second := w.Sections[1], w.Sections[2]
	if first.InnerRib != 3 || first.OuterRib != 0 || second.InnerRib != 0 || second.OuterRib != 2 {
		t.Fatalf("ribs %v/%v and %v/%v", first.InnerRib, first.OuterRib, second.InnerRib, second.OuterRib)
	}
}

func distance3(a, b Point3) float64 {
	dx, dy, dz := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
