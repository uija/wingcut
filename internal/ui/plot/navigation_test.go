package plot

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
)

// harness delivers pointer events to a Navigation through a Gio router.
type harness struct {
	t      *testing.T
	nav    *Navigation
	router input.Router
	ops    op.Ops
	size   image.Point
}

func newHarness(t *testing.T, nav *Navigation) *harness {
	h := &harness{t: t, nav: nav, size: image.Pt(400, 200)}
	h.frame()
	// As in the app, Update runs every frame; the router only delivers
	// events for filters it has seen.
	h.nav.Update(h.gtx())
	h.frame()
	return h
}

func (h *harness) gtx() layout.Context {
	return layout.Context{Ops: &h.ops, Constraints: layout.Exact(h.size), Source: h.router.Source()}
}

func (h *harness) frame() {
	h.ops.Reset()
	h.nav.layoutInput(h.gtx(), h.size)
	h.router.Frame(&h.ops)
}

func (h *harness) send(events ...pointer.Event) {
	for _, e := range events {
		e.Source = pointer.Mouse
		h.router.Queue(e)
	}
	h.nav.Update(h.gtx())
	h.frame()
}

func press(x, y float32, buttons pointer.Buttons, at time.Duration) pointer.Event {
	return pointer.Event{Kind: pointer.Press, Position: f32.Pt(x, y), Buttons: buttons, Time: at}
}

// drag is a move with a pressed button; the router turns it into Drag.
func drag(x, y float32, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{Kind: pointer.Move, Position: f32.Pt(x, y), Buttons: buttons}
}

func release(x, y float32) pointer.Event {
	return pointer.Event{Kind: pointer.Release, Position: f32.Pt(x, y)}
}

func TestDragMovesPlanarView(t *testing.T) {
	nav := NewNavigation(false, 0, 0)
	h := newHarness(t, nav)
	h.send(press(100, 100, pointer.ButtonPrimary, time.Second), drag(130, 90, pointer.ButtonPrimary), release(130, 90))
	if nav.Pan != f32.Pt(30, -10) {
		t.Fatalf("pan %v", nav.Pan)
	}
}

func TestDragTurnsRotatingView(t *testing.T) {
	nav := NewNavigation(true, -25, 20)
	h := newHarness(t, nav)
	h.send(press(100, 100, pointer.ButtonPrimary, time.Second), drag(150, 110, pointer.ButtonPrimary), release(150, 110))
	if math.Abs(nav.Azimuth-(-25+50*degreesPerPixel)) > 1e-6 || math.Abs(nav.Elevation-(20+10*degreesPerPixel)) > 1e-6 {
		t.Fatalf("angles %v %v", nav.Azimuth, nav.Elevation)
	}
	if nav.Pan != (f32.Point{}) {
		t.Fatal("turning moved the view")
	}
	// Right button moves instead of turning.
	h.send(press(100, 100, pointer.ButtonSecondary, 3*time.Second), drag(110, 100, pointer.ButtonSecondary), release(110, 100))
	if nav.Pan != f32.Pt(10, 0) {
		t.Fatalf("pan %v", nav.Pan)
	}
	// So does Shift with the primary button.
	shifted := press(100, 100, pointer.ButtonPrimary, 5*time.Second)
	shifted.Modifiers = key.ModShift
	h.send(shifted, drag(100, 120, pointer.ButtonPrimary), release(100, 120))
	if nav.Pan != f32.Pt(10, 20) {
		t.Fatalf("pan %v", nav.Pan)
	}
}

func TestZoomKeepsPointUnderCursor(t *testing.T) {
	nav := NewNavigation(false, 0, 0)
	h := newHarness(t, nav)
	cursor := f32.Pt(300, 50)
	h.send(pointer.Event{Kind: pointer.Scroll, Position: cursor, Scroll: f32.Pt(0, -200)})
	if nav.Zoom <= 1 {
		t.Fatalf("zoom %v", nav.Zoom)
	}
	// Before zooming the view was unchanged, so the fitted point under the
	// cursor was the cursor position itself. It must still be there.
	moved := nav.apply(cursor)
	if distance(moved, cursor) > 0.01 {
		t.Fatalf("point under cursor moved to %v", moved)
	}
}

func TestDoubleClickResets(t *testing.T) {
	nav := NewNavigation(true, -25, 20)
	h := newHarness(t, nav)
	h.send(press(100, 100, pointer.ButtonPrimary, time.Second), drag(200, 150, pointer.ButtonPrimary), release(200, 150))
	h.send(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(50, 50), Scroll: f32.Pt(0, 300)})
	h.send(press(120, 120, pointer.ButtonPrimary, 5*time.Second), release(120, 120))
	h.send(press(121, 121, pointer.ButtonPrimary, 5*time.Second+200*time.Millisecond), release(121, 121))
	if nav.Zoom != 1 || nav.Pan != (f32.Point{}) || nav.Azimuth != -25 || nav.Elevation != 20 {
		t.Fatalf("not reset: %+v", nav)
	}
}

func TestZoomIsLimited(t *testing.T) {
	nav := NewNavigation(false, 0, 0)
	h := newHarness(t, nav)
	for range 20 {
		h.send(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(10, 10), Scroll: f32.Pt(0, 5000)})
	}
	if nav.Zoom < minZoom-1e-6 || nav.Zoom > minZoom+1e-6 {
		t.Fatalf("zoom %v", nav.Zoom)
	}
}
