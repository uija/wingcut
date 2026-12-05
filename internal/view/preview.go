package view

import (
	"gioui.org/f32"
	"image/color"
	"math"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/plot"
	"github.com/uija/wingcut/internal/wing"
)

type previewMode int

const (
	previewRibs previewMode = iota
	previewPlanform
	preview3D
)

// preview draws the computed wing geometry.
type preview struct {
	mode       previewMode
	clicks     [3]widget.Clickable
	navigation [3]*plot.Navigation
	// sectionOnly limits the 3D view to the selected section.
	sectionOnly bool
	scope       [2]widget.Clickable

	shapes []wing.SectionShape
	err    error
}

func (p *preview) set(shapes []wing.SectionShape, err error) {
	p.shapes, p.err = shapes, err
}

func (p *preview) nav(mode previewMode) *plot.Navigation {
	if p.navigation[mode] == nil {
		if mode == preview3D {
			p.navigation[mode] = plot.NewNavigation(true, -25, 20)
		} else {
			p.navigation[mode] = plot.NewNavigation(false, 0, 0)
		}
	}
	return p.navigation[mode]
}

func (p *preview) update(gtx layout.Context) {
	for i := range p.clicks {
		if p.clicks[i].Clicked(gtx) {
			p.mode = previewMode(i)
		}
	}
	for i := range p.scope {
		if p.scope[i].Clicked(gtx) && p.sectionOnly != (i == 1) {
			p.sectionOnly = i == 1
			// The fitted area changes; keep the angles, refit the rest.
			nav := p.nav(preview3D)
			nav.Zoom, nav.Pan = 1, f32.Point{}
		}
	}
	p.nav(p.mode).Update(gtx)
}

func (p *preview) layout(style *ui.Style, gtx layout.Context, w *wing.Wing, selected int) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			labels := []string{i18n.T("Ribs"), i18n.T("Planform"), i18n.T("3D")}
			children := make([]layout.FlexChild, 0, len(labels)*2)
			for i, label := range labels {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					link := ui.Link(style, &p.clicks[i], label)
					link.Size = 15
					if previewMode(i) == p.mode {
						link.TextColor = style.Palette.Accent
					} else {
						link.TextColor = style.Palette.Muted
					}
					link.Padding[ui.PADDING_RIGHT] = 16
					return link.Layout(gtx)
				}))
			}
			return layout.Flex{}.Layout(gtx, children...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.mode != preview3D {
				return layout.Dimensions{}
			}
			labels := []string{i18n.T("Whole surface"), i18n.T("Section")}
			children := make([]layout.FlexChild, 0, len(labels))
			for i, label := range labels {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					link := ui.Link(style, &p.scope[i], label)
					link.Size = 13
					if p.sectionOnly == (i == 1) {
						link.TextColor = style.Palette.Accent
					} else {
						link.TextColor = style.Palette.Muted
					}
					link.Padding[ui.PADDING_RIGHT] = 12
					return link.Layout(gtx)
				}))
			}
			return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, children...)
			})
		}),
		spacer(6),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return ui.ColoredRow(gtx, style.Palette.Window, func(gtx layout.Context) layout.Dimensions {
				if p.err != nil || len(p.shapes) == 0 {
					return layout.UniformInset(unit.Dp(12)).Layout(gtx,
						mutedLabel(style, i18n.T("The preview appears once the surface has no problems.")))
				}
				var view plot.View
				switch p.mode {
				case previewPlanform:
					view = planformView(style, p.shapes, w.Mirrored, selected)
				case preview3D:
					nav := p.nav(preview3D)
					shapes, mirrored, sel := p.shapes, w.Mirrored, selected
					if p.sectionOnly {
						// The root rib is the start of the first section.
						i := max(selected, 0)
						shapes, mirrored, sel = p.shapes[i:i+1], false, 0
					}
					view = wireframeView(style, shapes, mirrored, sel, newCamera(nav.Azimuth, nav.Elevation))
				default:
					view = ribView(style, p.shapes, selected)
				}
				view.Padding = 16
				view.Navigation = p.nav(p.mode)
				return view.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.err != nil {
				return layout.Dimensions{}
			}
			hint := i18n.T("Wheel: zoom · drag: move · double click: reset")
			if p.mode == preview3D {
				hint = i18n.T("Wheel: zoom · drag: turn · right drag or Shift: move · double click: reset")
			}
			return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, mutedLabel(style, hint))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.err != nil || p.mode != previewRibs {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if selected == rootSelected {
					return mutedLabel(style, i18n.T("Root rib"))(gtx)
				}
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(mutedLabel(style, i18n.T("Start rib"))),
					layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
					layout.Rigid(ui.ColorLabel(style.Palette.Accent, ui.Label(style, i18n.T("End rib"))).Layout),
				)
			})
		}),
	)
}

func shifted(points []airfoil.Point, dx float64) []airfoil.Point {
	result := make([]airfoil.Point, len(points))
	for i, p := range points {
		result[i] = airfoil.Point{X: p.X - dx, Y: p.Y}
	}
	return result
}

// ribContours draws a rib and its cutouts, moved by dx along the chord.
func ribContours(r wing.RibShape, dx float64, c, cutoutColor color.NRGBA, width unit.Dp) []plot.Contour {
	contours := []plot.Contour{{Points: shifted(r.Outline, dx), Color: c, Width: width, Closed: true}}
	for _, cutout := range r.Cutouts {
		contours = append(contours, plot.Contour{Points: shifted(cutout, dx), Color: cutoutColor, Width: width, Closed: true})
	}
	return contours
}

// ribView shows both ribs of the selected section in the section's frame,
// so the sweep shows as offset between them.
func ribView(style *ui.Style, shapes []wing.SectionShape, selected int) plot.View {
	if selected == rootSelected {
		root := shapes[0].Start
		contours := ribContours(root, root.LeadingEdge, style.Palette.Accent, style.Palette.Cutout, 1.5)
		if shapes[0].Skin != (wing.Skin{}) && root.Core != nil {
			contours = append(contours, plot.Contour{Points: shifted(root.Core, root.LeadingEdge), Color: style.Palette.Yes, Width: 1, Closed: true})
		}
		return plot.View{Contours: contours}
	}
	s := shapes[selected]
	dx := s.Start.LeadingEdge
	var contours []plot.Contour
	contours = append(contours, ribContours(s.Start, dx, faded(style.Palette.Muted, 200), faded(style.Palette.Cutout, 140), 1.2)...)
	contours = append(contours, ribContours(s.End, dx, style.Palette.Accent, style.Palette.Cutout, 1.5)...)
	if s.Skin != (wing.Skin{}) {
		// The foam core inside sheeting and edge strips.
		for _, r := range []struct {
			rib wing.RibShape
			c   color.NRGBA
		}{{s.Start, faded(style.Palette.Yes, 120)}, {s.End, style.Palette.Yes}} {
			if r.rib.Core != nil {
				contours = append(contours, plot.Contour{Points: shifted(r.rib.Core, dx), Color: r.c, Width: 1, Closed: true})
			}
		}
	}
	return plot.View{Contours: contours}
}

// planformView shows the surface from above: span to the right, flight
// direction up.
func planformView(style *ui.Style, shapes []wing.SectionShape, mirrored bool, selected int) plot.View {
	var contours []plot.Contour
	sides := []float64{1}
	if mirrored {
		sides = append(sides, -1)
	}
	for _, side := range sides {
		for i, s := range shapes {
			c, width := faded(style.Palette.Text, 170), unit.Dp(1.2)
			cut := faded(style.Palette.Cutout, 150)
			if i == selected {
				c, width, cut = style.Palette.Accent, 2, style.Palette.Cutout
			}
			y0, y1 := side*s.StartPosition.Y, side*s.EndPosition.Y
			outline := []airfoil.Point{
				{X: y0, Y: -s.Start.LeadingEdge},
				{X: y1, Y: -s.End.LeadingEdge},
				{X: y1, Y: -(s.End.LeadingEdge + s.End.Chord)},
				{X: y0, Y: -(s.Start.LeadingEdge + s.Start.Chord)},
			}
			contours = append(contours, plot.Contour{Points: outline, Color: c, Width: width, Closed: true})
			// Sheeting and edge strips: front and back of the core.
			if s.Skin != (wing.Skin{}) && s.Start.Core != nil && s.End.Core != nil {
				startFront, startBack := xRange(s.Start.Core)
				endFront, endBack := xRange(s.End.Core)
				for _, edge := range [][2]float64{{startFront, endFront}, {startBack, endBack}} {
					contours = append(contours, plot.Contour{
						Points: []airfoil.Point{{X: y0, Y: -edge[0]}, {X: y1, Y: -edge[1]}},
						Color:  ribColor(style, i == selected),
						Width:  1,
					})
				}
			}
			// Glued ribs: a line across the chord where the core ends.
			for _, core := range []struct {
				rib wing.RibShape
				at  float64
				end bool
			}{{s.CoreStart, s.CoreStartPosition.Y, s.CoreStartPosition != s.StartPosition}, {s.CoreEnd, s.CoreEndPosition.Y, s.CoreEndPosition != s.EndPosition}} {
				if !core.end {
					continue
				}
				y := side * core.at
				contours = append(contours, plot.Contour{
					Points: []airfoil.Point{{X: y, Y: -core.rib.LeadingEdge}, {X: y, Y: -(core.rib.LeadingEdge + core.rib.Chord)}},
					Color:  ribColor(style, i == selected),
					Width:  width,
				})
			}
			for j := range s.Start.Cutouts {
				start := centerOf(s.Start.Cutouts[j])
				end := centerOf(s.End.Cutouts[j])
				contours = append(contours, plot.Contour{
					Points: []airfoil.Point{{X: y0, Y: -start.X}, {X: y1, Y: -end.X}},
					Color:  cut,
					Width:  1,
				})
			}
		}
	}
	return plot.View{Contours: contours}
}

func centerOf(points []airfoil.Point) airfoil.Point {
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range points {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	return airfoil.Point{X: (minX + maxX) / 2, Y: (minY + maxY) / 2}
}

// camera projects 3D points for the wireframe: seen from the front left
// and slightly above.
type camera struct {
	sinA, cosA, sinE, cosE float64
}

func newCamera(azimuth, elevation float64) camera {
	a, e := azimuth*math.Pi/180, elevation*math.Pi/180
	return camera{sinA: math.Sin(a), cosA: math.Cos(a), sinE: math.Sin(e), cosE: math.Cos(e)}
}

func (c camera) project(p wing.Point3) airfoil.Point {
	u := p.Y*c.cosA - p.X*c.sinA
	depth := p.Y*c.sinA + p.X*c.cosA
	return airfoil.Point{X: u, Y: p.Z*c.cosE - depth*c.sinE}
}

// ribPoint3 places a rib point in space; the rib stands perpendicular to
// its section, so dihedral tilts it.
func ribPoint3(p airfoil.Point, position wing.Point3, dihedral, side float64) wing.Point3 {
	sin, cos := math.Sincos(dihedral * math.Pi / 180)
	return wing.Point3{
		X: p.X,
		Y: side * (position.Y - p.Y*sin),
		Z: position.Z + p.Y*cos,
	}
}

func wireframeView(style *ui.Style, shapes []wing.SectionShape, mirrored bool, selected int, cam camera) plot.View {
	var contours []plot.Contour
	sides := []float64{1}
	if mirrored {
		sides = append(sides, -1)
	}
	project := func(polygon []airfoil.Point, position wing.Point3, dihedral, side float64) []airfoil.Point {
		points := make([]airfoil.Point, len(polygon))
		for i, p := range polygon {
			points[i] = cam.project(ribPoint3(p, position, dihedral, side))
		}
		return points
	}
	rib := func(r wing.RibShape, position wing.Point3, dihedral, side float64) []airfoil.Point {
		return project(r.Outline, position, dihedral, side)
	}
	for _, side := range sides {
		for i, s := range shapes {
			c, width := faded(style.Palette.Text, 170), unit.Dp(1)
			cut := faded(style.Palette.Cutout, 150)
			if i == selected {
				c, width, cut = style.Palette.Accent, 1.5, style.Palette.Cutout
			}
			start := rib(s.Start, s.StartPosition, s.Dihedral, side)
			end := rib(s.End, s.EndPosition, s.Dihedral, side)
			contours = append(contours,
				plot.Contour{Points: start, Color: c, Width: width, Closed: true},
				plot.Contour{Points: end, Color: c, Width: width, Closed: true},
			)
			// Connect the ribs along the span at the same places of both
			// outlines, independent of how many points each airfoil has.
			startStations := stations(s.Start.Outline)
			endStations := stations(s.End.Outline)
			for k := range startStations {
				contours = append(contours, plot.Contour{
					Points: []airfoil.Point{
						cam.project(ribPoint3(startStations[k], s.StartPosition, s.Dihedral, side)),
						cam.project(ribPoint3(endStations[k], s.EndPosition, s.Dihedral, side)),
					},
					Color: c,
					Width: width,
				})
			}
			// Cutouts: the polygons at both ribs correspond point by
			// point, so their corners are joined along the span.
			for k := range min(len(s.Start.Cutouts), len(s.End.Cutouts)) {
				a := project(s.Start.Cutouts[k], s.StartPosition, s.Dihedral, side)
				b := project(s.End.Cutouts[k], s.EndPosition, s.Dihedral, side)
				contours = append(contours,
					plot.Contour{Points: a, Color: cut, Width: width, Closed: true},
					plot.Contour{Points: b, Color: cut, Width: width, Closed: true},
				)
				if len(a) != len(b) {
					continue
				}
				for _, j := range corners(s.Start.Cutouts[k]) {
					contours = append(contours, plot.Contour{Points: []airfoil.Point{a[j], b[j]}, Color: cut, Width: width})
				}
			}
			// Glued ribs: the core faces next to the section's ends.
			if s.CoreStartPosition != s.StartPosition {
				contours = append(contours, plot.Contour{Points: rib(s.CoreStart, s.CoreStartPosition, s.Dihedral, side), Color: ribColor(style, i == selected), Width: width, Closed: true})
			}
			if s.CoreEndPosition != s.EndPosition {
				contours = append(contours, plot.Contour{Points: rib(s.CoreEnd, s.CoreEndPosition, s.Dihedral, side), Color: ribColor(style, i == selected), Width: width, Closed: true})
			}
		}
	}
	return plot.View{Contours: contours, Extent: sphereExtent(shapes, mirrored, cam)}
}

func xRange(points []airfoil.Point) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, p := range points {
		lo, hi = min(lo, p.X), max(hi, p.X)
	}
	return lo, hi
}

// ribColor marks glued ribs, sheeting and strips.
func ribColor(style *ui.Style, selected bool) color.NRGBA {
	if selected {
		return style.Palette.Yes
	}
	return faded(style.Palette.Yes, 150)
}

// corners returns the indices of the polygon points closest to the four
// corners of its bounding box: the corners of rectangles and channels and
// four points around circles.
func corners(polygon []airfoil.Point) []int {
	if len(polygon) == 0 {
		return nil
	}
	lo, hi := polygon[0], polygon[0]
	for _, p := range polygon {
		lo = airfoil.Point{X: min(lo.X, p.X), Y: min(lo.Y, p.Y)}
		hi = airfoil.Point{X: max(hi.X, p.X), Y: max(hi.Y, p.Y)}
	}
	var result []int
	for _, corner := range []airfoil.Point{{X: lo.X, Y: hi.Y}, {X: hi.X, Y: hi.Y}, {X: hi.X, Y: lo.Y}, {X: lo.X, Y: lo.Y}} {
		best := 0
		for i, p := range polygon {
			if math.Hypot(p.X-corner.X, p.Y-corner.Y) < math.Hypot(polygon[best].X-corner.X, polygon[best].Y-corner.Y) {
				best = i
			}
		}
		if !slices.Contains(result, best) {
			result = append(result, best)
		}
	}
	return result
}

// sphereExtent returns points enclosing the wing from every viewing angle,
// so the scale does not change while the view turns.
func sphereExtent(shapes []wing.SectionShape, mirrored bool, cam camera) []airfoil.Point {
	var points []wing.Point3
	for _, s := range shapes {
		for _, r := range []struct {
			rib      wing.RibShape
			position wing.Point3
		}{{s.Start, s.StartPosition}, {s.End, s.EndPosition}} {
			for _, p := range r.rib.Outline {
				points = append(points, ribPoint3(p, r.position, s.Dihedral, 1))
				if mirrored {
					points = append(points, ribPoint3(p, r.position, s.Dihedral, -1))
				}
			}
		}
	}
	if len(points) == 0 {
		return nil
	}
	var center wing.Point3
	for _, p := range points {
		center.X += p.X
		center.Y += p.Y
		center.Z += p.Z
	}
	n := float64(len(points))
	center = wing.Point3{X: center.X / n, Y: center.Y / n, Z: center.Z / n}
	radius := 0.0
	for _, p := range points {
		radius = max(radius, math.Sqrt((p.X-center.X)*(p.X-center.X)+(p.Y-center.Y)*(p.Y-center.Y)+(p.Z-center.Z)*(p.Z-center.Z)))
	}
	c := cam.project(center)
	return []airfoil.Point{{X: c.X - radius, Y: c.Y - radius}, {X: c.X + radius, Y: c.Y + radius}}
}

// stationFractions are positions along each surface, measured by contour
// length from the trailing edge (0) to the leading edge (1).
var stationFractions = []float64{0, 0.25, 0.5, 0.75}

// stations returns comparable points of a rib outline: trailing edge and
// fixed fractions of the upper surface, the leading edge, and the same
// fractions of the lower surface.
func stations(outline []airfoil.Point) []airfoil.Point {
	le := 0
	for i, p := range outline {
		if p.X < outline[le].X {
			le = i
		}
	}
	upper := outline[:le+1]
	lower := make([]airfoil.Point, len(outline)-le)
	for i := range lower {
		lower[i] = outline[len(outline)-1-i]
	}
	var result []airfoil.Point
	for _, f := range stationFractions {
		result = append(result, alongContour(upper, f))
	}
	result = append(result, outline[le])
	for _, f := range stationFractions {
		result = append(result, alongContour(lower, f))
	}
	return result
}

// alongContour returns the point at fraction f of the polyline's length.
func alongContour(points []airfoil.Point, f float64) airfoil.Point {
	total := 0.0
	for i := 1; i < len(points); i++ {
		total += math.Hypot(points[i].X-points[i-1].X, points[i].Y-points[i-1].Y)
	}
	target := f * total
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		step := math.Hypot(b.X-a.X, b.Y-a.Y)
		if step > 0 && target <= step {
			t := target / step
			return airfoil.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
		}
		target -= step
	}
	return points[len(points)-1]
}
