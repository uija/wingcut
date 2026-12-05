package view

import (
	"math"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/form"
	"github.com/uija/wingcut/internal/ui/plot"
)

// nacaSlider is an integer slider for one NACA parameter.
type nacaSlider struct {
	title, help string // English source texts
	min, max    int
	float       widget.Float
}

func (s *nacaSlider) value() int {
	return s.min + int(math.Round(float64(s.float.Value)*float64(s.max-s.min)))
}

func (s *nacaSlider) set(v int) {
	v = min(max(v, s.min), s.max)
	s.float.Value = float32(v-s.min) / float32(s.max-s.min)
}

// nacaDialog lets the user explore NACA 4-digit airfoils with sliders or by
// typing the code, comparing each change with the previous shape.
type nacaDialog struct {
	style  *ui.Style
	review func(*airfoil.Airfoil, string)

	open      bool
	focusCode bool
	camber    nacaSlider
	position  nacaSlider
	thickness nacaSlider

	form        *form.Form
	codeEditor  widget.Editor
	useClick    widget.Clickable
	cancelClick widget.Clickable

	current  *airfoil.Airfoil
	previous *airfoil.Airfoil
	error    string
}

func newNACADialog(style *ui.Style, review func(*airfoil.Airfoil, string)) *nacaDialog {
	d := &nacaDialog{
		style:  style,
		review: review,
		camber: nacaSlider{
			title: "Camber", min: 0, max: airfoil.NACAMaxCamber,
			help: "First digit: how strongly the airfoil is curved, in % of the chord. 0 means symmetric.",
		},
		position: nacaSlider{
			title: "Camber position", min: 0, max: airfoil.NACAMaxCamberPos,
			help: "Second digit: where the curve is highest, in tenths of the chord. 4 means at 40 %.",
		},
		thickness: nacaSlider{
			title: "Thickness", min: airfoil.NACAMinThickness, max: airfoil.NACAMaxThickness,
			help: "Last two digits: the maximum thickness in % of the chord.",
		},
		form: form.New(),
	}
	d.codeEditor.SingleLine = true
	d.codeEditor.Submit = true
	d.form.AddEditor("code", &d.codeEditor, func(event widget.EditorEvent) {
		switch event.(type) {
		case widget.ChangeEvent:
			d.codeChanged()
		case widget.SubmitEvent:
			d.use()
		}
	})
	d.form.AddButton("use", &d.useClick, d.use)
	d.form.AddButton("cancel", &d.cancelClick, d.close)
	return d
}

// Open shows the generator, starting with NACA 2412.
func (d *nacaDialog) Open() {
	d.open = true
	d.focusCode = true
	d.previous = nil
	d.apply(airfoil.NACA4{Camber: 2, CamberPos: 4, Thickness: 12}, true)
}

func (d *nacaDialog) close() {
	d.open = false
}

func (d *nacaDialog) use() {
	if d.current == nil || d.error != "" {
		return
	}
	d.close()
	d.review(d.current, i18n.T("NACA generator"))
}

// apply shows n, keeping the shown airfoil as comparison.
func (d *nacaDialog) apply(n airfoil.NACA4, updateText bool) {
	a, err := n.Airfoil(airfoil.NACADefaultPoints)
	if err != nil {
		d.error = translateError(err)
		return
	}
	d.error = ""
	if d.current != nil && d.current.Name != a.Name {
		d.previous = d.current
	}
	d.current = a
	d.camber.set(n.Camber)
	d.position.set(n.CamberPos)
	d.thickness.set(n.Thickness)
	if updateText {
		d.codeEditor.SetText(n.Code())
	}
}

func (d *nacaDialog) codeChanged() {
	text := strings.TrimSpace(d.codeEditor.Text())
	n, err := airfoil.ParseNACA4(text)
	if err != nil {
		d.error = translateError(err)
		return
	}
	d.apply(n, false)
}

func (d *nacaDialog) slidersChanged() {
	n := airfoil.NACA4{Camber: d.camber.value(), CamberPos: d.position.value(), Thickness: d.thickness.value()}
	// A cambered airfoil needs a camber position; a symmetric one ignores it.
	if n.Camber > 0 && n.CamberPos == 0 {
		n.CamberPos = 1
	}
	if n.Camber == 0 {
		n.CamberPos = 0
	}
	d.apply(n, true)
}

func (d *nacaDialog) Update(gtx layout.Context) {
	if !d.open {
		return
	}
	if d.focusCode {
		d.form.Focus(gtx, "code")
		d.focusCode = false
	}
	d.form.Update(gtx)
	changed := false
	for _, s := range []*nacaSlider{&d.camber, &d.position, &d.thickness} {
		if s.float.Update(gtx) {
			changed = true
		}
	}
	if changed {
		d.slidersChanged()
	}
}

func (d *nacaDialog) Layout(gtx layout.Context) layout.Dimensions {
	if !d.open {
		return layout.Dimensions{}
	}
	style := d.style
	ui.Fill(gtx, style.Palette.Shadow)
	d.form.LayoutModalInputLayer(gtx)
	return ui.Overlay(gtx, 760, style.Palette.Panel, style.Palette.Border, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(ui.HeaderLabel(style, i18n.T("NACA generator")).Layout),
				layout.Rigid(mutedLabel(style, i18n.T("Move the sliders or type the four digits. The previous shape stays visible in the background."))),
				spacer(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.ColoredRow(gtx, style.Palette.Window, d.preview().Layout)
				}),
				spacer(4),
				layout.Rigid(d.layoutLegend),
				spacer(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(ui.Label(style, "NACA").Layout),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.TextFieldSized(&d.codeEditor, "2412", 120, style, gtx)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if d.error != "" {
								return ui.ColorLabel(style.Palette.No, ui.Label(style, d.error)).Layout(gtx)
							}
							if d.current == nil {
								return layout.Dimensions{}
							}
							return mutedLabel(style, airfoilFacts(d.current))(gtx)
						}),
					)
				}),
				d.layoutSlider(&d.camber, "%"),
				d.layoutSlider(&d.position, "0 %"),
				d.layoutSlider(&d.thickness, "%"),
				spacer(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(ui.IconLink(style, &d.useClick, ui.Check, i18n.T("Use this airfoil…")).Layout),
						layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
						layout.Rigid(ui.IconLink(style, &d.cancelClick, ui.Close, i18n.T("Cancel")).Layout),
					)
				}),
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (d *nacaDialog) preview() plot.View {
	view := plot.View{
		Lines: []plot.Contour{{
			Points: []airfoil.Point{{X: 0, Y: 0}, {X: 1, Y: 0}},
			Color:  faded(d.style.Palette.Muted, 120),
			Width:  1,
		}},
		Padding: 16,
		Height:  240,
	}
	if d.previous != nil {
		view.Contours = append(view.Contours, plot.Contour{
			Points: d.previous.Points,
			Color:  faded(d.style.Palette.Muted, 140),
			Width:  1.5,
		})
	}
	if d.current != nil {
		view.Contours = append(view.Contours, plot.Contour{
			Points: d.current.Points,
			Color:  d.style.Palette.Accent,
			Width:  2,
		})
	}
	return view
}

func (d *nacaDialog) layoutLegend(gtx layout.Context) layout.Dimensions {
	if d.current == nil {
		return layout.Dimensions{}
	}
	style := d.style
	children := []layout.FlexChild{
		layout.Rigid(ui.ColorLabel(style.Palette.Accent, ui.Label(style, d.current.Name)).Layout),
	}
	if d.previous != nil {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
			layout.Rigid(mutedLabel(style, i18n.Tf("previous: %s", d.previous.Name))),
		)
	}
	return layout.Flex{}.Layout(gtx, children...)
}

func (d *nacaDialog) layoutSlider(s *nacaSlider, unitSuffix string) layout.FlexChild {
	style := d.style
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Flexed(1, ui.Label(style, i18n.T(s.title)).Layout),
						layout.Rigid(ui.ColorLabel(style.Palette.Accent, ui.Label(style, sliderValue(s, unitSuffix))).Layout),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					slider := material.Slider(style.Theme, &s.float)
					slider.Color = style.Palette.Accent
					return slider.Layout(gtx)
				}),
				layout.Rigid(mutedLabel(style, i18n.T(s.help))),
			)
		})
	})
}

func sliderValue(s *nacaSlider, unitSuffix string) string {
	v := s.value()
	if unitSuffix == "0 %" {
		// Camber position is given in tenths of the chord.
		return i18n.Tf("%d (%d %% of the chord)", v, v*10)
	}
	return i18n.Tf("%d %% of the chord", v)
}
