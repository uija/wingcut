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
