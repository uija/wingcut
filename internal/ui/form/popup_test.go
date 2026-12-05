package form

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	appui "github.com/uija/wingcut/internal/ui"
)

// popupHarness lays out a form of 400×400 px with one select box at y.
type popupHarness struct {
	form   *Form
	box    *SelectBox
	y      int
	router input.Router
	ops    op.Ops
	style  *appui.Style
}

func newPopupHarness(t *testing.T, y int) *popupHarness {
	h := &popupHarness{form: New(), y: y, style: &appui.Style{Theme: material.NewTheme()}}
	h.box = NewSelectBox([]string{"a", "b", "c", "d", "e", "f", "g", "h"}, 0)
	if err := h.form.AddSelectBox("box", h.box); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.frame()
	return h
}

func (h *popupHarness) frame() {
	h.ops.Reset()
	gtx := layout.Context{Ops: &h.ops, Constraints: layout.Exact(image.Pt(400, 400)), Source: h.router.Source()}
	h.form.Update(gtx)
	h.form.LayoutInputLayer(gtx)
	offset := op.Offset(image.Pt(20, h.y)).Push(gtx.Ops)
	box := gtx
	box.Constraints = layout.Constraints{Max: image.Pt(200, 400)}
	h.box.Layout(h.style, box, 200)
	offset.Pop()
	h.router.Frame(&h.ops)
}

func (h *popupHarness) click(x, y float32) {
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, y)},
	)
	h.frame()
	h.frame()
}

func TestPopupOpensUpwardsNearTheBottom(t *testing.T) {
	h := newPopupHarness(t, 330)
	h.click(60, 345)
	if !h.box.Open() {
		t.Fatal("popup not open")
	}
	if !h.box.above {
		t.Fatal("popup opens downwards although there is no room")
	}
	if h.box.top != 330 {
		t.Fatalf("box located at %d", h.box.top)
	}
}

func TestPopupOpensDownwardsWithRoom(t *testing.T) {
	h := newPopupHarness(t, 20)
	h.click(60, 35)
	if !h.box.Open() || h.box.above {
		t.Fatalf("open %v, above %v", h.box.Open(), h.box.above)
	}
}
