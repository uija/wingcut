package ui

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
)

// ButtonStyle is a framed button with an icon, a text or both.
type ButtonStyle struct {
	style *Style
	click *widget.Clickable
	Icon  *widget.Icon
	Text  string
	// Size is the minimum width and height; 0 fits the content.
	Size unit.Dp
	// IconSize is the size of the icon.
	IconSize unit.Dp
	// Selected marks the chosen button of a group.
	Selected   bool
	Background color.NRGBA
	Foreground color.NRGBA
}

// Button returns a framed button in panel colors.
func Button(style *Style, click *widget.Clickable, icon *widget.Icon, text string) ButtonStyle {
	return ButtonStyle{style: style, click: click, Icon: icon, Text: text, IconSize: 20,
		Background: style.Palette.Panel, Foreground: style.Palette.Text}
}

func (b ButtonStyle) Layout(gtx layout.Context) layout.Dimensions {
	return b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		background, border, foreground := b.Background, b.style.Palette.Border, b.Foreground
		switch {
		case b.Selected:
			background, foreground = b.style.Palette.Accent, b.style.Palette.Window
			border = background
		case b.click.Pressed():
			border = b.style.Palette.Accent
			background = b.style.Palette.LightPanel
		case b.click.Hovered():
			border = b.style.Palette.Accent
		}
		size := gtx.Dp(b.Size)
		minimum := image.Pt(max(gtx.Constraints.Min.X, size), max(gtx.Constraints.Min.Y, size))
		return layout.Stack{Alignment: layout.Center}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				FillOverlay(gtx, background, border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = minimum
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return b.content(gtx, foreground)
				})
			}),
		)
	})
}

func (b ButtonStyle) content(gtx layout.Context, foreground color.NRGBA) layout.Dimensions {
	return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		var content []layout.FlexChild
		if b.Icon != nil {
			content = append(content, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(b.IconSize)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return b.Icon.Layout(gtx, foreground)
			}))
		}
		if b.Icon != nil && b.Text != "" {
			content = append(content, layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
		}
		if b.Text != "" {
			content = append(content, layout.Rigid(ColorLabel(foreground, Label(b.style, b.Text)).Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, content...)
	})
}
