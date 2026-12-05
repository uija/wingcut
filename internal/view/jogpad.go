package view

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

// jogSteps are the distances in mm the jog pad moves per click.
var jogSteps = []float64{0.1, 1, 10, 50}

// Directions on a tower's cross.
const (
	padUp = iota
	padDown
	padLeft
	padRight
)

// jogPad moves the towers in the Control area: one cross per tower, left
// X/Y and right U/V. Coupled, either cross moves both towers alike.
type jogPad struct {
	step    int     // index into jogSteps
	feed    float64 // mm/min of each tower
	coupled bool
	steps   [4]widget.Clickable
	arrows  [2][4]widget.Clickable // per tower, per direction
	stop    widget.Clickable
}

func (v *setupView) jogPadFields(fs *fieldSet) {
	p := &v.pad
	fs.number("pad_feed", "Speed", "mm/min", &p.feed, func() {})
	fs.check("pad_coupled", "Coupled", &p.coupled, func() {})
	for i := range p.steps {
		fs.form.AddButton(fmt.Sprintf("pad_step_%d", i), &p.steps[i], func() { p.step = i })
	}
	for tower := range p.arrows {
		for direction := range p.arrows[tower] {
			fs.form.AddButton(fmt.Sprintf("pad_%d_%d", tower, direction), &p.arrows[tower][direction], func() {
				axes, sign := p.motion(tower, direction)
				v.startJog(axes, sign*jogSteps[p.step], p.feed)
			})
		}
	}
	fs.form.AddButton("pad_stop", &p.stop, v.stopMotion)
}

// motion tells which axes a click moves and in which direction: up and
// right are plus. Tower 0 has X/Y, tower 1 U/V.
func (p *jogPad) motion(tower, direction int) (axes []int, sign float64) {
	axis := 0 // horizontal
	if direction == padUp || direction == padDown {
		axis = 1
	}
	sign = 1
	if direction == padDown || direction == padLeft {
		sign = -1
	}
	if p.coupled {
		return []int{axis, axis + 2}, sign
	}
	return []int{tower*2 + axis}, sign
}

// padRows lay out the jog pad: step, speed and coupling, then the two
// crosses with the stop button between them.
func (v *setupView) padRows(style *ui.Style) []layout.FlexChild {
	p := &v.pad
	steps := func(gtx layout.Context) layout.Dimensions {
		var buttons []layout.FlexChild
		for i, step := range jogSteps {
			b := ui.Button(style, &p.steps[i], nil, formatNumber(step)+" mm")
			b.Selected = i == p.step
			buttons = append(buttons, layout.Rigid(b.Layout), layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
	}
	coupled := v.fieldWidget("pad_coupled")
	return []layout.FlexChild{spacer(20),
		layout.Rigid(ui.HeaderLabel(style, i18n.T("Move")).Layout),
		spacer(4),
		motionRow(style, i18n.T("Step"), steps),
		motionRow(style, i18n.T("Speed"), v.fieldWidget("pad_feed")),
		motionRow(style, i18n.T("Coupled"), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(coupled),
				layout.Rigid(mutedLabel(style, i18n.T("Either cross moves both towers alike."))))
		}),
		spacer(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			stop := ui.Button(style, &p.stop, ui.Stop, i18n.T("Stop"))
			stop.Background, stop.Foreground = style.Palette.No, style.Palette.Window
			stop.Size, stop.IconSize = 96, 28
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(v.cross(style, 0)),
				layout.Rigid(layout.Spacer{Width: unit.Dp(32)}.Layout),
				layout.Rigid(stop.Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(32)}.Layout),
				layout.Rigid(v.cross(style, 1)),
			)
		}),
	}
}

// cross lays out one tower's four arrows around its axis names.
func (v *setupView) cross(style *ui.Style, tower int) layout.Widget {
	const size = unit.Dp(56)
	arrow := func(direction int, icon *widget.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := ui.Button(style, &v.pad.arrows[tower][direction], icon, "")
			b.Size, b.IconSize = size, 28
			return b.Layout(gtx)
		})
	}
	gap := layout.Rigid(layout.Spacer{Width: size, Height: size}.Layout)
	name := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		s := gtx.Dp(size)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = s, s
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = s, s
		return layout.Center.Layout(gtx, ui.HeaderLabel(style, machine.AxisNames[tower*2:tower*2+1]+" / "+machine.AxisNames[tower*2+1:tower*2+2]).Layout)
	})
	row := func(children ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			row(gap, arrow(padUp, ui.ArrowUp), gap),
			row(arrow(padLeft, ui.ArrowLeft), name, arrow(padRight, ui.ArrowRight)),
			row(gap, arrow(padDown, ui.ArrowDown), gap),
		)
	}
}
