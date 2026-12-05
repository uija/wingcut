package view

import (
	"gioui.org/layout"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
)

// ControlLayout is the Control area: operating the connected machine. It
// shares the connection with the setup.
func (v *setupView) ControlLayout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	v.fields.form.LayoutInputLayer(gtx)
	children := []layout.FlexChild{
		layout.Rigid(ui.PageTitle(style, i18n.T("Control"), gtx).Layout),
		spacer(12),
	}
	if !v.canMove() {
		children = append(children, layout.Rigid(mutedLabel(style, i18n.T("Connect the machine under Setup."))))
	} else {
		children = append(children,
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
