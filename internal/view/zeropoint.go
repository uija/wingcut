package view

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/uija/wingcut/internal/grbl"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

// Axis groups for the zero point buttons.
var (
	allAxes   = []int{0, 1, 2, 3}
	zeroSets  = [][]int{{0}, {1}, {2}, {3}, {0, 2}, {1, 3}, allAxes}
	zeroGoals = [][]int{{0, 2}, {1, 3}, allAxes}
)

// zeroPoint sets the zero point of axes and moves the towers back to it.
// The zero point lives only in the controller's memory.
type zeroPoint struct {
	set  [7]widget.Clickable // per zeroSets group
	goTo [3]widget.Clickable // per zeroGoals group
}

func (v *setupView) zeroPointFields(fs *fieldSet) {
	z := &v.zero
	for i, axes := range zeroSets {
		fs.form.AddButton(fmt.Sprintf("zero_set_%d", i), &z.set[i], func() { v.setZero(axes) })
	}
	for i, axes := range zeroGoals {
		fs.form.AddButton(fmt.Sprintf("zero_go_%d", i), &z.goTo[i], func() {
			v.startMotion(func(c *grbl.Conn) error { return c.JogToZero(axes, v.pad.feed) })
		})
	}
}

// setZero makes the current position the zero point of the axes.
func (v *setupView) setZero(axes []int) {
	if !v.canMove() || v.motion.moving {
		return
	}
	conn := v.conn
	go func() {
		err := conn.SetZero(axes)
		v.actions <- func() {
			if err != nil {
				v.setStatus(motionProblem(err))
				return
			}
			v.setStatus(i18n.Tf("Zero point set for %s.", axesName(axes)))
		}
		v.invalidate()
	}()
}

// axesName is e.g. "XU", or "all axes" for all four.
func axesName(axes []int) string {
	if len(axes) == len(allAxes) {
		return i18n.T("all axes")
	}
	var name strings.Builder
	for _, axis := range axes {
		name.WriteByte(machine.AxisNames[axis])
	}
	return name.String()
}

// zeroRows lay out the buttons to set the zero point and to go there.
func (v *setupView) zeroRows(style *ui.Style) []layout.FlexChild {
	z := &v.zero
	buttons := func(clicks []widget.Clickable, groups [][]int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			var children []layout.FlexChild
			for i, axes := range groups {
				text := axesName(axes)
				if len(axes) == len(allAxes) {
					text = i18n.T("All")
				}
				b := ui.Button(style, &clicks[i], nil, text)
				b.Size = 40
				children = append(children, layout.Rigid(b.Layout), layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}
	}
	return []layout.FlexChild{spacer(20),
		layout.Rigid(ui.HeaderLabel(style, i18n.T("Zero point")).Layout),
		layout.Rigid(mutedLabel(style, i18n.T("Applies until the connection ends. The towers can be moved by hand while the board is off."))),
		spacer(4),
		motionRow(style, i18n.T("Set"), buttons(z.set[:], zeroSets)),
		motionRow(style, i18n.T("Go to"), buttons(z.goTo[:], zeroGoals)),
	}
}
