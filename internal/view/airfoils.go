package view

import (
	"log"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
)

// airfoilsView lists the airfoil library and previews the selected airfoil.
type airfoilsView struct {
	library *library.Library
	entries []library.Entry
	clicks  []widget.Clickable
	list    widget.List

	selected string
	airfoil  *airfoil.Airfoil
	loadErr  string

	importClick widget.Clickable
	nacaClick   widget.Clickable
	onImport    func()
	onNACA      func()
}

func newAirfoilsView(lib *library.Library, onImport func(), onNACA func()) *airfoilsView {
	v := &airfoilsView{library: lib, onImport: onImport, onNACA: onNACA}
	v.list.Axis = layout.Vertical
	v.Refresh()
	return v
}

// Refresh reloads the entries from the library.
func (v *airfoilsView) Refresh() {
	if v.library == nil {
		return
	}
	entries, err := v.library.List()
	if err != nil {
		log.Printf("Unable to list airfoils. %v", err)
	}
	v.entries = entries
	v.clicks = make([]widget.Clickable, len(entries))
	if v.selected == "" && len(entries) > 0 {
		v.Select(entries[0].Name)
	}
}

// Select shows the airfoil with the given name.
func (v *airfoilsView) Select(name string) {
	v.selected = name
	v.airfoil = nil
	v.loadErr = ""
	a, err := v.library.Load(name)
	if err != nil {
		v.loadErr = err.Error()
		return
	}
	v.airfoil = a
}

func (v *airfoilsView) Update(gtx layout.Context) {
	for i := range v.clicks {
		if v.clicks[i].Clicked(gtx) {
			v.Select(v.entries[i].Name)
		}
	}
	if v.importClick.Clicked(gtx) {
		v.onImport()
	}
	if v.nacaClick.Clicked(gtx) {
		v.onNACA()
	}
}

func (v *airfoilsView) Layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	if v.library == nil {
		return mutedLabel(style, i18n.T("The airfoil library is not available."))(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, ui.PageTitle(style, i18n.T("Airfoils"), gtx).Layout),
				layout.Rigid(ui.IconLink(style, &v.nacaClick, ui.Add, i18n.T("NACA generator…")).Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Rigid(ui.IconLink(style, &v.importClick, ui.Open, i18n.T("Import…")).Layout),
			)
		}),
		spacer(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(240))
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return ui.ColoredRow(gtx, style.Palette.Panel, func(gtx layout.Context) layout.Dimensions {
						return v.layoutList(style, gtx)
					})
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return v.layoutPreview(style, gtx)
				}),
			)
		}),
	)
}

func (v *airfoilsView) layoutList(style *ui.Style, gtx layout.Context) layout.Dimensions {
	list := material.List(style.Theme, &v.list)
	return list.Layout(gtx, len(v.entries), func(gtx layout.Context, i int) layout.Dimensions {
		entry := v.entries[i]
		return v.clicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			background := style.Palette.Panel
			if v.clicks[i].Hovered() {
				background = style.Palette.Hover
			}
			selected := entry.Name == v.selected
			return ui.ColoredAccentedRow(gtx, background, style.Palette.Accent, selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					source := i18n.T("built-in")
					if entry.Source == library.User {
						source = i18n.T("imported")
					}
					name := ui.Label(style, entry.Name)
					if selected {
						name.Color = style.Palette.Accent
						name.Font.Weight = font.SemiBold
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(name.Layout),
						layout.Rigid(ui.ColorLabel(style.Palette.Muted, material.Label(style.Theme, ui.Sp(ui.SMALL), source)).Layout),
					)
				})
			})
		})
	})
}

func (v *airfoilsView) layoutPreview(style *ui.Style, gtx layout.Context) layout.Dimensions {
	if v.loadErr != "" {
		return ui.ColorLabel(style.Palette.No, ui.Label(style, v.loadErr)).Layout(gtx)
	}
	if v.airfoil == nil {
		return mutedLabel(style, i18n.T("No airfoil selected."))(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(ui.HeaderLabel(style, v.airfoil.Name).Layout),
		layout.Rigid(mutedLabel(style, airfoilFacts(v.airfoil))),
		spacer(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.ColoredRow(gtx, style.Palette.Window, airfoilPlot(style, v.airfoil, false, 320).Layout)
		}),
	)
}
