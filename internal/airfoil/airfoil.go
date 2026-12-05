// Package airfoil holds normalized airfoil contours and reads and writes
// them in the common .dat formats.
package airfoil

import (
	"fmt"
	"io"
	"math"
	"slices"
)

// Point is a contour point in chord units (chord = 1) or millimeters.
type Point struct {
	X, Y float64
}

// Airfoil is a normalized airfoil contour in Selig order: from the trailing
// edge over the upper surface to the leading edge and back over the lower
// surface to the trailing edge. The leading edge is at (0, 0) and the chord
// is 1. The contour may be open at the trailing edge.
type Airfoil struct {
	Name   string
	Points []Point
}

// LeadingEdge returns the index of the leading edge point.
func (a *Airfoil) LeadingEdge() int {
	return leadingEdgeIndex(a.Points)
}

// Upper returns the upper surface from leading to trailing edge.
func (a *Airfoil) Upper() []Point {
	upper := slices.Clone(a.Points[:a.LeadingEdge()+1])
	slices.Reverse(upper)
	return upper
}

// Lower returns the lower surface from leading to trailing edge.
func (a *Airfoil) Lower() []Point {
	return slices.Clone(a.Points[a.LeadingEdge():])
}

// TrailingEdgeGap returns the distance between the first and last contour
// point. Zero means the contour is closed.
func (a *Airfoil) TrailingEdgeGap() float64 {
	first, last := a.Points[0], a.Points[len(a.Points)-1]
	return math.Hypot(first.X-last.X, first.Y-last.Y)
}

// Thickness returns the maximum thickness and its chordwise position,
// both relative to the chord.
func (a *Airfoil) Thickness() (thickness, position float64) {
	upper, lower := a.Upper(), a.Lower()
	const samples = 400
	for i := 0; i <= samples; i++ {
		x := float64(i) / samples
		t := interpolate(upper, x) - interpolate(lower, x)
		if t > thickness {
			thickness, position = t, x
		}
	}
	return thickness, position
}

// WriteSelig writes the airfoil as a Selig .dat file.
func (a *Airfoil) WriteSelig(w io.Writer) error {
	if _, err := fmt.Fprintln(w, a.Name); err != nil {
		return err
	}
	for _, p := range a.Points {
		if _, err := fmt.Fprintf(w, " %.6f  %.6f\n", p.X, p.Y); err != nil {
			return err
		}
	}
	return nil
}

func leadingEdgeIndex(points []Point) int {
	index := 0
	for i, p := range points {
		if p.X < points[index].X {
			index = i
		}
	}
	return index
}

// interpolate returns y at x on a surface ordered by ascending x.
func interpolate(surface []Point, x float64) float64 {
	if x <= surface[0].X {
		return surface[0].Y
	}
	for i := 1; i < len(surface); i++ {
		a, b := surface[i-1], surface[i]
		if x <= b.X {
			if b.X == a.X {
				return b.Y
			}
			return a.Y + (b.Y-a.Y)*(x-a.X)/(b.X-a.X)
		}
	}
	return surface[len(surface)-1].Y
}

// UpperAt returns the height of the upper surface at chord position x
// (0 … 1).
func (a *Airfoil) UpperAt(x float64) float64 {
	return interpolate(a.Upper(), x)
}

// LowerAt returns the height of the lower surface at chord position x
// (0 … 1).
func (a *Airfoil) LowerAt(x float64) float64 {
	return interpolate(a.Lower(), x)
}

// WithThickness returns a copy scaled to the maximum thickness t (relative
// to the chord). The camber line stays unchanged.
func (a *Airfoil) WithThickness(t float64) *Airfoil {
	current, _ := a.Thickness()
	result := &Airfoil{Name: a.Name, Points: slices.Clone(a.Points)}
	if current <= 0 || t <= 0 {
		return result
	}
	factor := t / current
	upper, lower := a.Upper(), a.Lower()
	for i, p := range a.Points {
		camber := (interpolate(upper, p.X) + interpolate(lower, p.X)) / 2
		result.Points[i].Y = camber + (p.Y-camber)*factor
	}
	return result
}

// BlendPoints is the number of points per surface of a blended airfoil.
const BlendPoints = 100

// Blend mixes airfoils point by point at the same chord positions: the
// surface heights are the weighted sums of the parts. Weights should add
// up to 1. The result uses cosine spacing in Selig order.
func Blend(name string, parts []*Airfoil, weights []float64) *Airfoil {
	upper := make([]Point, BlendPoints+1)
	lower := make([]Point, BlendPoints+1)
	for i := range upper {
		x := (1 - math.Cos(math.Pi*float64(i)/BlendPoints)) / 2
		var yu, yl float64
		for k, a := range parts {
			yu += weights[k] * a.UpperAt(x)
			yl += weights[k] * a.LowerAt(x)
		}
		upper[i], lower[i] = Point{X: x, Y: yu}, Point{X: x, Y: yl}
	}
	points := make([]Point, 0, 2*BlendPoints+1)
	for i := BlendPoints; i >= 0; i-- {
		points = append(points, upper[i])
	}
	points = append(points, lower[1:]...)
	return &Airfoil{Name: name, Points: points}
}
