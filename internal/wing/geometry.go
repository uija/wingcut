package wing

import (
	"math"

	"github.com/uija/wingcut/internal/airfoil"
)

// AirfoilSource provides airfoils by name, e.g. the airfoil library.
type AirfoilSource interface {
	Load(name string) (*airfoil.Airfoil, error)
}

// RibShape is the computed outline of one rib in mm. x runs backwards from
// the root leading edge (sweep included), y upwards perpendicular to the
// section's surface. Twist is applied.
type RibShape struct {
	Outline []airfoil.Point
	// Cutouts are closed polygons in the same coordinates as Outline.
	Cutouts [][]airfoil.Point
	// Core is the foam inside sheeting and edge strips, in the same
	// coordinates; it equals Outline without them and is nil if nothing is
	// left.
	Core []airfoil.Point
	// LeadingEdge is the x of the leading edge before twist.
	LeadingEdge float64
	Chord       float64
	// Twist is the accumulated twist angle in degrees.
	Twist float64
}

// Point3 is a position in space: X backwards, Y outwards along the span
// (horizontal), Z upwards.
type Point3 struct {
	X, Y, Z float64
}

// SectionShape is the geometry of one section.
type SectionShape struct {
	Start, End RibShape
	// StartPosition and EndPosition locate the chord line origin (x = 0)
	// of both ribs; dihedral is applied, sweep is part of the rib x.
	StartPosition, EndPosition Point3
	Dihedral                   float64
	// CoreStart and CoreEnd are the faces of the foam core, inset from
	// Start and End by the glued ribs; without ribs they equal them.
	CoreStart, CoreEnd                 RibShape
	CoreStartPosition, CoreEndPosition Point3
	// Skin is the section's sheeting and edge strips.
	Skin Skin
}

// Shape computes all ribs of the wing.
func (w *Wing) Shape(src AirfoilSource) ([]SectionShape, error) {
	if err := w.Validate(); err != nil {
		return nil, err
	}
	cache := map[string]*airfoil.Airfoil{}
	load := func(name string) (*airfoil.Airfoil, error) {
		if a, ok := cache[name]; ok {
			return a, nil
		}
		a, err := src.Load(name)
		if err != nil {
			return nil, err
		}
		cache[name] = a
		return a, nil
	}

	shapes := make([]SectionShape, len(w.Sections))
	leadingEdge, twist := 0.0, 0.0
	position := Point3{}
	for i, s := range w.Sections {
		start, end := w.Start(i), s.End
		startShaped, err := ribAirfoil(start, load)
		if err != nil {
			return nil, err
		}
		endShaped, err := ribAirfoil(end, load)
		if err != nil {
			return nil, err
		}

		endLeadingEdge := leadingEdge + s.Sweep
		endTwist := twist + s.Twist
		dihedral := s.Dihedral * math.Pi / 180
		endPosition := Point3{
			Y: position.Y + s.Span*math.Cos(dihedral),
			Z: position.Z + s.Span*math.Sin(dihedral),
		}

		startCutouts, endCutouts := sectionCutouts(s, start, end, startShaped, endShaped)
		shape := SectionShape{
			Start:         placeRib(startShaped, start.Chord, startCutouts, leadingEdge, twist, s.TwistPivot, s.Skin()),
			End:           placeRib(endShaped, end.Chord, endCutouts, endLeadingEdge, endTwist, s.TwistPivot, s.Skin()),
			StartPosition: position,
			EndPosition:   endPosition,
			Dihedral:      s.Dihedral,
			Skin:          s.Skin(),
		}
		// The rib the wire cuts at fraction f of the section.
		ribAt := func(f float64) (RibShape, Point3, error) {
			r, err := splitRib(start, end, f, cachedSource(load))
			if err != nil {
				return RibShape{}, Point3{}, err
			}
			shaped, err := ribAirfoil(r, load)
			if err != nil {
				return RibShape{}, Point3{}, err
			}
			at := Point3{
				Y: position.Y + f*(endPosition.Y-position.Y),
				Z: position.Z + f*(endPosition.Z-position.Z),
			}
			rib := placeRib(shaped, r.Chord, nil, leadingEdge+f*s.Sweep, twist+f*s.Twist, s.TwistPivot, s.Skin())
			// The wire joins the placed cutouts of both ribs in a straight
			// line, so interpolating them is exact, twist included.
			rib.Cutouts = make([][]airfoil.Point, len(shape.Start.Cutouts))
			for k := range shape.Start.Cutouts {
				rib.Cutouts[k] = lerpPolygon(shape.Start.Cutouts[k], shape.End.Cutouts[k], f)
			}
			return rib, at, nil
		}
		shape.CoreStart, shape.CoreStartPosition = shape.Start, shape.StartPosition
		shape.CoreEnd, shape.CoreEndPosition = shape.End, shape.EndPosition
		if s.InnerRib > 0 {
			if shape.CoreStart, shape.CoreStartPosition, err = ribAt(s.InnerRib / s.Span); err != nil {
				return nil, err
			}
		}
		if s.OuterRib > 0 {
			if shape.CoreEnd, shape.CoreEndPosition, err = ribAt(1 - s.OuterRib/s.Span); err != nil {
				return nil, err
			}
		}
		shapes[i] = shape
		leadingEdge, twist, position = endLeadingEdge, endTwist, endPosition
	}
	return shapes, nil
}

// cachedSource adapts a loading function to AirfoilSource.
type cachedSource func(string) (*airfoil.Airfoil, error)

func (c cachedSource) Load(name string) (*airfoil.Airfoil, error) { return c(name) }

// lerpPolygon interpolates two polygons that correspond point by point.
func lerpPolygon(a, b []airfoil.Point, f float64) []airfoil.Point {
	if len(a) != len(b) {
		return a
	}
	result := make([]airfoil.Point, len(a))
	for i := range a {
		result[i] = airfoil.Point{X: a[i].X + f*(b[i].X-a[i].X), Y: a[i].Y + f*(b[i].Y-a[i].Y)}
	}
	return result
}

// ribAirfoil returns the normalized airfoil of r with its thickness, or
// the blend of its mix.
func ribAirfoil(r Rib, load func(string) (*airfoil.Airfoil, error)) (*airfoil.Airfoil, error) {
	if !r.Mixed() {
		a, err := load(r.Airfoil)
		if err != nil {
			return nil, err
		}
		return withThickness(a, r.Thickness), nil
	}
	parts := make([]*airfoil.Airfoil, len(r.Mix))
	weights := make([]float64, len(r.Mix))
	for i, p := range r.Mix {
		a, err := load(p.Airfoil)
		if err != nil {
			return nil, err
		}
		parts[i], weights[i] = withThickness(a, p.Thickness), p.Weight
	}
	return airfoil.Blend(r.AirfoilLabel(), parts, weights), nil
}

// withThickness applies a thickness in % of the chord; zero keeps a.
func withThickness(a *airfoil.Airfoil, thickness float64) *airfoil.Airfoil {
	if thickness > 0 {
		return a.WithThickness(thickness / 100)
	}
	return a
}

// placeRib scales a normalized outline to the chord, turns it by twist
// around the pivot and moves it to the leading edge position.
func placeRib(a *airfoil.Airfoil, chord float64, cutouts [][]airfoil.Point, leadingEdge, twist, pivot float64, skin Skin) RibShape {
	angle := -twist * math.Pi / 180 // positive twist turns the nose up
	sin, cos := math.Sincos(angle)
	pivotX := pivot / 100 * chord
	place := func(p airfoil.Point) airfoil.Point {
		x, y := p.X-pivotX, p.Y
		return airfoil.Point{
			X: leadingEdge + pivotX + x*cos - y*sin,
			Y: x*sin + y*cos,
		}
	}
	scaled := make([]airfoil.Point, len(a.Points))
	for i, p := range a.Points {
		scaled[i] = airfoil.Point{X: p.X * chord, Y: p.Y * chord}
	}
	core := coreOutline(scaled, chord, skin)
	placedCore := make([]airfoil.Point, len(core))
	for i, p := range core {
		placedCore[i] = place(p)
	}
	if core == nil {
		placedCore = nil
	}
	outline := make([]airfoil.Point, len(scaled))
	for i, p := range scaled {
		outline[i] = place(p)
	}
	placed := make([][]airfoil.Point, len(cutouts))
	for i, c := range cutouts {
		placed[i] = make([]airfoil.Point, len(c))
		for j, p := range c {
			placed[i][j] = place(p)
		}
	}
	return RibShape{Outline: outline, Cutouts: placed, Core: placedCore, LeadingEdge: leadingEdge, Chord: chord, Twist: twist}
}

// sectionCutouts returns the cutout polygons of both ribs in mm, relative
// to each rib's leading edge and before twist.
func sectionCutouts(s Section, start, end Rib, startAirfoil, endAirfoil *airfoil.Airfoil) (startPolys, endPolys [][]airfoil.Point) {
	// Channels lie under the sheeting: they follow the core's surface.
	startSurface := ribSurface(startAirfoil, start.Chord, s.Skin())
	endSurface := ribSurface(endAirfoil, end.Chord, s.Skin())
	for _, c := range s.Cutouts {
		startX := c.centerX(start.Chord)
		endX := c.centerX(end.Chord)
		if c.Joiner && c.placement() == Center {
			// The straight rod keeps its position along the flight
			// direction, so the sweep moves it towards the end rib's nose.
			endX = startX - s.Sweep
		}
		switch c.placement() {
		case Center:
			startY := camber(startAirfoil, startX, start.Chord) + c.Offset
			endY := camber(endAirfoil, endX, end.Chord) + c.Offset
			if c.Joiner {
				// The rod stays horizontal while the section rises by its
				// dihedral, so the rod drops relative to the outer rib.
				endY = startY - s.Span*math.Tan(s.Dihedral*math.Pi/180)
			}
			startPolys = append(startPolys, c.centered(startX, startY))
			endPolys = append(endPolys, c.centered(endX, endY))
		case Top, Bottom, TopBottom:
			if c.placement() != Bottom {
				startPolys = append(startPolys, channel(startSurface, startX, c.Width, c.Height, true))
				endPolys = append(endPolys, channel(endSurface, endX, c.Width, c.Height, true))
			}
			if c.placement() != Top {
				startPolys = append(startPolys, channel(startSurface, startX, c.Width, c.Height, false))
				endPolys = append(endPolys, channel(endSurface, endX, c.Width, c.Height, false))
			}
		}
	}
	return startPolys, endPolys
}

func (c Cutout) centerX(chord float64) float64 {
	if c.PositionUnit == Percent {
		return c.Position / 100 * chord
	}
	return c.Position
}

func camber(a *airfoil.Airfoil, x, chord float64) float64 {
	u := clampUnit(x / chord)
	return (a.UpperAt(u) + a.LowerAt(u)) / 2 * chord
}

func clampUnit(v float64) float64 {
	return min(max(v, 0), 1)
}

const circleSegments = 48

func (c Cutout) centered(x, y float64) []airfoil.Point {
	if c.Shape == Round {
		r := c.Diameter / 2
		points := make([]airfoil.Point, circleSegments)
		for i := range points {
			a := 2 * math.Pi * float64(i) / circleSegments
			points[i] = airfoil.Point{X: x + r*math.Cos(a), Y: y + r*math.Sin(a)}
		}
		return points
	}
	w, h := c.Width/2, c.Height/2
	return []airfoil.Point{{X: x - w, Y: y + h}, {X: x + w, Y: y + h}, {X: x + w, Y: y - h}, {X: x - w, Y: y - h}}
}

// surface gives the height (mm) of a rib's upper or lower surface at x (mm
// from the leading edge).
type surface func(x float64, upper bool) float64

// ribSurface is the surface channels follow: the airfoil itself, or the
// core under the sheeting where there is one.
func ribSurface(a *airfoil.Airfoil, chord float64, skin Skin) surface {
	outer := func(x float64, upper bool) float64 {
		u := clampUnit(x / chord)
		if upper {
			return a.UpperAt(u) * chord
		}
		return a.LowerAt(u) * chord
	}
	if skin.Sheeting <= 0 {
		return outer
	}
	scaled := make([]airfoil.Point, len(a.Points))
	for i, p := range a.Points {
		scaled[i] = airfoil.Point{X: p.X * chord, Y: p.Y * chord}
	}
	core := coreOutline(scaled, chord, skin)
	return func(x float64, upper bool) float64 {
		if y, ok := polygonSurface(core, x, upper); ok {
			return y
		}
		// Outside the core (in a strip) the channel can only follow the
		// sheeting's inside, which is the outline moved inwards.
		if upper {
			return outer(x, true) - skin.Sheeting
		}
		return outer(x, false) + skin.Sheeting
	}
}

// channel returns a notch of the given width and depth at the upper or
// lower surface. Its open side follows the surface; the depth is measured
// from the surface at the channel's center.
func channel(at surface, x, width, depth float64, upper bool) []airfoil.Point {
	sign := 1.0
	if upper {
		sign = -1
	}
	left, right := x-width/2, x+width/2
	const samples = 8
	points := make([]airfoil.Point, 0, samples+3)
	for i := 0; i <= samples; i++ {
		px := left + (right-left)*float64(i)/samples
		points = append(points, airfoil.Point{X: px, Y: at(px, upper)})
	}
	floor := at(x, upper) + sign*depth
	return append(points, airfoil.Point{X: right, Y: floor}, airfoil.Point{X: left, Y: floor})
}
