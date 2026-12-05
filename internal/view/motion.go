package view

import (
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/uija/wingcut/internal/firmware"
	"github.com/uija/wingcut/internal/grbl"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

// motionTest moves single axes with the values of the selected profile, so
// the user can check distance and direction on the machine.
type motionTest struct {
	distance float64 // mm
	feed     float64 // mm/min
	jog      [4][2]widget.Clickable
	stop     widget.Clickable
	unlock   widget.Clickable

	moving    bool
	cancelled atomic.Bool
	state     string // machine state of the last status report
}

// canMove tells whether the board is ready for the motion test.
func (v *setupView) canMove() bool {
	return v.conn != nil && v.firmware == firmware.Current && v.profile != nil
}

func (v *setupView) motionFields(fs *fieldSet) {
	m := &v.motion
	fs.number("jog_distance", "Distance", "mm", &m.distance, func() {})
	fs.number("jog_feed", "Speed", "mm/min", &m.feed, func() {})
	for axis := range m.jog {
		for direction := range m.jog[axis] {
			sign := float64(direction*2 - 1) // 0: minus, 1: plus
			fs.form.AddButton(jogID(axis, direction), &m.jog[axis][direction], func() { v.startJog(axis, sign) })
			fs.form.SetVisibleFunc(jogID(axis, direction), func() bool { return v.canMove() && !m.moving })
		}
	}
	fs.form.AddButton("stop", &m.stop, v.stopMotion)
	fs.form.AddButton("unlock", &m.unlock, v.startUnlock)
	fs.form.SetVisibleFunc("stop", func() bool { return v.canMove() && m.moving })
	fs.form.SetVisibleFunc("unlock", func() bool {
		return v.canMove() && !m.moving && strings.HasPrefix(m.state, "Alarm")
	})
}

func jogID(axis, direction int) string {
	return "jog_" + string(machine.AxisNames[axis]) + []string{"-", "+"}[direction]
}

// startJog writes the profile's motion settings to the controller, moves
// the axis and follows the motion until it ends.
func (v *setupView) startJog(axis int, sign float64) {
	m := &v.motion
	if !v.canMove() || m.moving {
		return
	}
	conn, settings := v.conn, v.profile.MotionSettings()
	distance, feed := sign*m.distance, m.feed
	m.moving, m.state = true, ""
	m.cancelled.Store(false)
	go func() {
		err := v.jog(conn, settings, axis, distance, feed)
		v.actions <- func() {
			m.moving = false
			if err != nil {
				v.setStatus(motionProblem(err))
			}
		}
		v.invalidate()
	}()
}

func (v *setupView) jog(conn *grbl.Conn, settings map[int]string, axis int, distance, feed float64) error {
	m := &v.motion
	written, err := conn.Apply(settings)
	if err != nil {
		return err
	}
	if written > 0 {
		v.actions <- func() { v.setStatus(i18n.Tf("%d settings sent to the controller.", written)) }
	}
	if m.cancelled.Load() {
		return nil
	}
	if err := conn.Jog(axis, distance, feed); err != nil {
		return err
	}
	for {
		state, err := conn.Status(time.Second)
		if err != nil {
			return err
		}
		v.actions <- func() { m.state = state }
		v.invalidate()
		if state != "Jog" && state != "Run" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// stopMotion cancels the jog at once. It does not wait for the background
// work, which then sees the machine come to rest.
func (v *setupView) stopMotion() {
	v.motion.cancelled.Store(true)
	if v.conn == nil {
		return
	}
	if err := v.conn.CancelJog(); err != nil {
		v.setStatus(motionProblem(err))
		return
	}
	v.setStatus(i18n.T("Stopped."))
}

func (v *setupView) startUnlock() {
	conn := v.conn
	go func() {
		err := conn.Unlock()
		state, _ := conn.Status(time.Second)
		v.actions <- func() {
			v.motion.state = state
			if err != nil {
				v.setStatus(motionProblem(err))
			}
		}
		v.invalidate()
	}()
}

func motionProblem(err error) string {
	var ce *grbl.CommandError
	if errors.As(err, &ce) {
		return i18n.Tf("The controller refused %q (error %d).", ce.Command, ce.Code)
	}
	return i18n.Tf("Moving failed: %v", err)
}

// motionRows lays out the motion test in a narrow column.
func (v *setupView) motionRows(style *ui.Style) []layout.FlexChild {
	m := &v.motion
	children := []layout.FlexChild{
		layout.Rigid(ui.HeaderLabel(style, i18n.T("Test movement")).Layout),
		layout.Rigid(mutedLabel(style, i18n.T("Moves one axis with the values of this profile, to check distance and direction. The values are sent to the controller first."))),
		spacer(8),
	}
	if !v.canMove() {
		return append(children, layout.Rigid(mutedLabel(style, i18n.T("Connect a board with the WingCut firmware to move the axes."))))
	}
	children = append(children,
		motionRow(style, i18n.T("Distance"), v.fieldWidget("jog_distance")),
		motionRow(style, i18n.T("Speed"), v.fieldWidget("jog_feed")),
		spacer(8))
	if m.moving {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			stop := ui.IconLink(style, &m.stop, ui.Close, i18n.T("Stop"))
			stop.TextColor = style.Palette.No
			stop.Size = 22
			return stop.Layout(gtx)
		}))
	} else {
		for axis := range m.jog {
			children = append(children, motionRow(style, string(machine.AxisNames[axis]), func(gtx layout.Context) layout.Dimensions {
				var links []layout.FlexChild
				for direction, sign := range []string{"−", "+"} {
					text := sign + " " + formatNumber(m.distance) + " mm"
					links = append(links,
						layout.Rigid(ui.Link(style, &m.jog[axis][direction], text).Layout),
						layout.Rigid(layout.Spacer{Width: unit.Dp(24)}.Layout))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, links...)
			}))
		}
	}
	if m.state != "" {
		children = append(children, spacer(8), motionRow(style, i18n.T("Machine state"), ui.Label(style, m.state).Layout))
	}
	if v.fields.form.IsVisible("unlock") {
		children = append(children,
			layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.T("The controller is in alarm, e.g. after a limit switch was hit."))).Layout),
			layout.Rigid(ui.IconLink(style, &m.unlock, ui.Check, i18n.T("Unlock")).Layout))
	}
	return children
}

// motionRow puts a short label before content.
func motionRow(style *ui.Style, label string, content layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(120))
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return ui.Label(style, label).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return content(gtx)
				}),
			)
		})
	})
}

func (v *setupView) fieldWidget(id string) layout.Widget {
	f := v.fields.get(id)
	return func(gtx layout.Context) layout.Dimensions { return f.layout(v.style, gtx) }
}
