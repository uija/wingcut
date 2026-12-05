// Package plot draws 2D contours such as airfoils true to scale.
package plot

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/uija/wingcut/internal/airfoil"
)

// Contour is one polyline in model coordinates (y pointing up).
type Contour struct {
	Points []airfoil.Point
	Color  color.NRGBA
	Width  unit.Dp
	Closed bool
	// Dots marks every point, which makes uneven point spacing or outliers
	// visible.
	Dots bool
}

// View draws contours scaled uniformly to fit the available space, so
// shapes keep their true proportions.
type View struct {
	Contours []Contour
	// Lines are drawn below the contours, e.g. a chord line.
	Lines   []Contour
	Padding unit.Dp
	// Height is the preferred height. Zero uses all available height.
	Height unit.Dp
	// Extent adds invisible points to the fitted area, e.g. a bounding
	// sphere that keeps the scale steady while a 3D view turns.
	Extent []airfoil.Point
	// Navigation, if set, adds zoom and pan by mouse.
	Navigation *Navigation
}

// Layout draws the view and fills the available width.
func (v View) Layout(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if v.Height > 0 {
		size.Y = min(size.Y, gtx.Dp(v.Height))
	}
	size.Y = max(size.Y, gtx.Constraints.Min.Y)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	all := make([]Contour, 0, len(v.Lines)+len(v.Contours))
	all = append(all, v.Lines...)
	all = append(all, v.Contours...)
	fitted := append(all, Contour{Points: v.Extent})
	t, ok := fit(bounds(fitted), size, float64(gtx.Dp(v.Padding)))
	if v.Navigation != nil {
		v.Navigation.layoutInput(gtx, size)
		t.nav = v.Navigation
	}
	if !ok {
		return layout.Dimensions{Size: size}
	}
	for _, c := range all {
		drawContour(gtx, t, c)
	}
	return layout.Dimensions{Size: size}
}

func drawContour(gtx layout.Context, t transform, c Contour) {
	if len(c.Points) < 2 {
		return
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(t.apply(c.Points[0]))
	for _, p := range c.Points[1:] {
		path.LineTo(t.apply(p))
	}
	if c.Closed {
		path.Close()
	}
	width := max(float32(gtx.Dp(c.Width)), 1)
	paint.FillShape(gtx.Ops, c.Color, clip.Stroke{Path: path.End(), Width: width}.Op())

	if c.Dots {
		radius := int(math.Ceil(float64(width) * 1.5))
		for _, p := range c.Points {
			center := t.apply(p)
			dot := image.Rect(
				int(center.X)-radius, int(center.Y)-radius,
				int(center.X)+radius, int(center.Y)+radius,
			)
			paint.FillShape(gtx.Ops, c.Color, clip.Ellipse(dot).Op(gtx.Ops))
		}
	}
}

type box struct {
	minX, minY, maxX, maxY float64
	empty                  bool
}

func bounds(contours []Contour) box {
	b := box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1), empty: true}
	for _, c := range contours {
		for _, p := range c.Points {
			b.minX, b.maxX = min(b.minX, p.X), max(b.maxX, p.X)
			b.minY, b.maxY = min(b.minY, p.Y), max(b.maxY, p.Y)
			b.empty = false
		}
	}
	return b
}

// transform maps model coordinates to pixels, flipping y.
type transform struct {
	scale          float64
	offsetX, baseY float64
	nav            *Navigation
}

func (t transform) apply(p airfoil.Point) f32.Point {
	screen := f32.Pt(float32(t.offsetX+p.X*t.scale), float32(t.baseY-p.Y*t.scale))
	if t.nav != nil {
		return t.nav.apply(screen)
	}
	return screen
}

// fit centers b in size with a uniform scale.
func fit(b box, size image.Point, padding float64) (transform, bool) {
	width := float64(size.X) - 2*padding
	height := float64(size.Y) - 2*padding
	if b.empty || width <= 0 || height <= 0 {
		return transform{}, false
	}
	spanX := b.maxX - b.minX
	spanY := b.maxY - b.minY
	if spanX <= 0 && spanY <= 0 {
		return transform{}, false
	}
	scale := math.Inf(1)
	if spanX > 0 {
		scale = width / spanX
	}
	if spanY > 0 {
		scale = min(scale, height/spanY)
	}
	offsetX := padding + (width-spanX*scale)/2 - b.minX*scale
	baseY := padding + (height+spanY*scale)/2 + b.minY*scale
	return transform{scale: scale, offsetX: offsetX, baseY: baseY}, true
}
