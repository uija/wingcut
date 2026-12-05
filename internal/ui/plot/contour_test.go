package plot

import (
	"image"
	"math"
	"testing"

	"github.com/uija/wingcut/internal/airfoil"
)

func near(a, b float32) bool {
	return math.Abs(float64(a-b)) < 1e-3
}

func TestFitKeepsProportionsAndFlipsY(t *testing.T) {
	contours := []Contour{{Points: []airfoil.Point{{X: 0, Y: -0.05}, {X: 1, Y: 0.05}}}}
	tr, ok := fit(bounds(contours), image.Pt(220, 220), 10)
	if !ok {
		t.Fatal("fit failed")
	}
	// Width limits the scale: 200 px for a span of 1.
	left := tr.apply(airfoil.Point{X: 0, Y: -0.05})
	right := tr.apply(airfoil.Point{X: 1, Y: 0.05})
	if !near(left.X, 10) || !near(right.X, 210) {
		t.Fatalf("x %v %v", left.X, right.X)
	}
	// 0.1 model units become 20 px, centered vertically, with y up.
	if !near(left.Y-right.Y, 20) || !near((left.Y+right.Y)/2, 110) {
		t.Fatalf("y %v %v", left.Y, right.Y)
	}
}

func TestFitTallShapeIsLimitedByHeight(t *testing.T) {
	contours := []Contour{{Points: []airfoil.Point{{X: 0, Y: 0}, {X: 1, Y: 4}}}}
	tr, ok := fit(bounds(contours), image.Pt(400, 100), 0)
	if !ok {
		t.Fatal("fit failed")
	}
	bottom := tr.apply(airfoil.Point{X: 0, Y: 0})
	top := tr.apply(airfoil.Point{X: 1, Y: 4})
	if !near(bottom.Y, 100) || !near(top.Y, 0) || !near(top.X-bottom.X, 25) {
		t.Fatalf("bottom %v top %v", bottom, top)
	}
}

func TestFitRejectsEmptyInput(t *testing.T) {
	if _, ok := fit(bounds(nil), image.Pt(100, 100), 0); ok {
		t.Fatal("empty contours fitted")
	}
	single := []Contour{{Points: []airfoil.Point{{X: 1, Y: 1}}}}
	if _, ok := fit(bounds(single), image.Pt(100, 100), 0); ok {
		t.Fatal("single point fitted")
	}
	if _, ok := fit(bounds([]Contour{{Points: []airfoil.Point{{X: 0, Y: 0}, {X: 1, Y: 0}}}}), image.Pt(10, 10), 10); ok {
		t.Fatal("fitted without space")
	}
}
