package view

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

// ControlLayout is the Control area: connecting and operating the
// machine. Setup shows the same connection, for installing the firmware
// and the motion test.
func (v *setupView) ControlLayout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	v.fields.form.LayoutInputLayer(gtx)
	children := []layout.FlexChild{
		layout.Rigid(ui.PageTitle(style, i18n.T("Control"), gtx).Layout),
		spacer(12),
	}
	children = append(children, v.connectionRows(style)...)
	if v.canMove() {
		children = append(children, v.positionRows(style)...)
		children = append(children, v.padRows(style)...)
		children = append(children, v.zeroRows(style)...)
		children = append(children, spacer(20),
			layout.Rigid(ui.HeaderLabel(style, i18n.T("Homing")).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("Moves each axis with a limit switch to its switch and back by the pull-off distance; that point becomes the axis' 0. The machine stays there."))),
			spacer(8))
		switch {
		case v.motion.homing:
			children = append(children, layout.Rigid(ui.Label(style, i18n.T("Homing…")).Layout), v.stopLink(style))
		case v.fields.form.IsVisible("home"):
			children = append(children, layout.Rigid(ui.IconLink(style, &v.motion.home, ui.Home, i18n.T("Home all axes")).Layout))
		case !v.motion.moving:
			children = append(children, layout.Rigid(mutedLabel(style, i18n.T("No axis has a limit switch in the machine profile."))))
		}
		children = append(children, v.stateRows(style)...)
		children = append(children, v.unlockRows(style)...)
	}
	list := material.List(style.Theme, &v.controlList)
	return list.Layout(gtx, len(children), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children[i])
	})
}

// position is the axis' position relative to the zero point in mm.
func (m *motionTest) position(axis int) float64 {
	return m.report.MPos[axis] - m.wco[axis]
}

// positionRows show each axis' position relative to the zero point live.
func (v *setupView) positionRows(style *ui.Style) []layout.FlexChild {
	if v.motion.report.State == "" {
		return nil
	}
	children := []layout.FlexChild{spacer(20),
		layout.Rigid(ui.HeaderLabel(style, i18n.T("Position")).Layout),
		layout.Rigid(mutedLabel(style, i18n.T("Relative to the zero point."))),
		spacer(4)}
	for axis := range machine.AxisNames {
		text := strconv.FormatFloat(v.motion.position(axis), 'f', 2, 64) + " mm"
		children = append(children, motionRow(style, string(machine.AxisNames[axis]), ui.Label(style, text).Layout))
	}
	return children
}
