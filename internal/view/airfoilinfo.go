package view

import (
	"errors"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/plot"
)

// airfoilPlot shows an airfoil true to scale with its chord line.
func airfoilPlot(style *ui.Style, a *airfoil.Airfoil, dots bool, height unit.Dp) plot.View {
	return plot.View{
		Lines: []plot.Contour{{
			Points: []airfoil.Point{{X: 0, Y: 0}, {X: 1, Y: 0}},
			Color:  faded(style.Palette.Muted, 120),
			Width:  1,
		}},
		Contours: []plot.Contour{{
			Points: a.Points,
			Color:  style.Palette.Accent,
			Width:  1.5,
			Dots:   dots,
		}},
		Padding: 16,
		Height:  height,
	}
}

// airfoilFacts describes thickness, trailing edge and point count.
func airfoilFacts(a *airfoil.Airfoil) string {
	thickness, position := a.Thickness()
	return i18n.Tf("Thickness %.1f %% at %.0f %% of the chord · trailing edge gap %.2f %% · %d points",
		thickness*100, position*100, a.TrailingEdgeGap()*100, len(a.Points))
}

func translateMessage(m airfoil.Message) string {
	return i18n.Tf(m.Format, m.Args...)
}

func translateError(err error) string {
	var parseErr *airfoil.ParseError
	if errors.As(err, &parseErr) {
		if parseErr.Line > 0 {
			return i18n.Tf("Line %d: %s", parseErr.Line, translateMessage(parseErr.Message))
		}
		return translateMessage(parseErr.Message)
	}
	return err.Error()
}

func faded(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

func mutedLabel(style *ui.Style, text string) layout.Widget {
	return ui.ColorLabel(style.Palette.Muted, ui.Label(style, text)).Layout
}
