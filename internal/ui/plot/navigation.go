package plot

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

const (
	minZoom          = 0.2
	maxZoom          = 200
	zoomPerScroll    = 1.0015 // per scrolled pixel
	degreesPerPixel  = 0.4
	doubleClickDelay = 400 * time.Millisecond
	maxElevation     = 89
)

// Navigation holds zoom, pan and, for 3D views, the viewing angles of a
// View. The mouse wheel zooms around the cursor and a double click
// resets the view. With Rotate set, dragging with the primary button
// turns the view and the secondary or middle button (or Shift) moves it;
// otherwise every drag moves it.
type Navigation struct {
	Rotate bool

	Zoom       float32
	Pan        f32.Point
	Azimuth    float64
	Elevation  float64
	defaultAz  float64
	defaultEl  float64
	dragging   bool
	rotating   bool
	last       f32.Point
	lastPress  time.Duration
	pressPos   f32.Point
	size       image.Point
	registered bool
}

// NewNavigation returns a navigation that starts at the fitted view and,
// for rotating views, at the given angles in degrees.
func NewNavigation(rotate bool, azimuth, elevation float64) *Navigation {
	return &Navigation{Rotate: rotate, Zoom: 1, Azimuth: azimuth, Elevation: elevation, defaultAz: azimuth, defaultEl: elevation}
}

// Reset returns to the fitted view and the initial angles.
func (n *Navigation) Reset() {
	n.Zoom = 1
	n.Pan = f32.Point{}
	n.Azimuth, n.Elevation = n.defaultAz, n.defaultEl
}

// Update processes pointer input. It reports whether the view changed.
func (n *Navigation) Update(gtx layout.Context) bool {
	if !n.registered {
		return false
	}
	changed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  n,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Time-n.lastPress < doubleClickDelay && distance(e.Position, n.pressPos) < 6 {
				n.Reset()
				n.dragging = false
				n.lastPress = 0
				changed = true
				continue
			}
			n.lastPress, n.pressPos = e.Time, e.Position
			n.dragging = true
			n.rotating = n.Rotate && e.Buttons == pointer.ButtonPrimary && !e.Modifiers.Contain(key.ModShift)
			n.last = e.Position
		case pointer.Drag:
			if !n.dragging {
				continue
			}
			delta := e.Position.Sub(n.last)
			n.last = e.Position
			if n.rotating {
				n.Azimuth += float64(delta.X) * degreesPerPixel
				n.Elevation = clamp(n.Elevation+float64(delta.Y)*degreesPerPixel, -maxElevation, maxElevation)
			} else {
				n.Pan = n.Pan.Add(delta)
			}
			changed = true
		case pointer.Release, pointer.Cancel:
			n.dragging = false
		case pointer.Scroll:
			n.zoomAt(e.Position, float32(math.Pow(zoomPerScroll, -float64(e.Scroll.Y))))
			changed = true
		}
	}
	return changed
}

// zoomAt scales by factor while the point under the cursor stays in place.
func (n *Navigation) zoomAt(cursor f32.Point, factor float32) {
	zoom := float32(clamp(float64(n.Zoom*factor), minZoom, maxZoom))
	center := f32.Pt(float32(n.size.X)/2, float32(n.size.Y)/2)
	// screen = center + (fitted - center)·zoom + pan, solved for the new pan.
	offset := cursor.Sub(center).Sub(n.Pan)
	n.Pan = cursor.Sub(center).Sub(offset.Mul(zoom / n.Zoom))
	n.Zoom = zoom
}

// apply maps a fitted screen point to the navigated position.
func (n *Navigation) apply(p f32.Point) f32.Point {
	center := f32.Pt(float32(n.size.X)/2, float32(n.size.Y)/2)
	return center.Add(p.Sub(center).Mul(n.Zoom)).Add(n.Pan)
}

// layoutInput registers the input area covering size.
func (n *Navigation) layoutInput(gtx layout.Context, size image.Point) {
	n.size = size
	n.registered = true
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	cursor := pointer.CursorGrab
	if n.dragging {
		cursor = pointer.CursorGrabbing
	}
	cursor.Add(gtx.Ops)
	event.Op(gtx.Ops, n)
}

func distance(a, b f32.Point) float32 {
	d := a.Sub(b)
	return float32(math.Hypot(float64(d.X), float64(d.Y)))
}

func clamp(v, lo, hi float64) float64 {
	return min(max(v, lo), hi)
}
