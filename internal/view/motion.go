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
// the user can check distance, direction and limit switches on the machine.
type motionTest struct {
	distance float64 // mm
	feed     float64 // mm/min
	jog      [4][2]widget.Clickable
	stop     widget.Clickable
	unlock   widget.Clickable
	home     widget.Clickable

	moving    bool
	cancelled atomic.Bool
	accepted  time.Time   // when GRBL accepted the current jog
	report    grbl.Report // the latest status report
	// wco is the latest work coordinate offset; reports carry it only now
	// and then.
	wco [4]float64
	// unprotected means the current jog runs with hard limits off, to move
	// away from a triggered limit switch.
	unprotected bool
	// homing means the homing cycle runs; it ends when $H is answered.
	homing bool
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
			fs.form.AddButton(jogID(axis, direction), &m.jog[axis][direction], func() { v.startJog([]int{axis}, sign*m.distance, m.feed) })
			fs.form.SetVisibleFunc(jogID(axis, direction), func() bool { return v.canMove() && !m.moving })
		}
	}
	fs.form.AddButton("stop", &m.stop, v.stopMotion)
	fs.form.AddButton("unlock", &m.unlock, v.startUnlock)
	fs.form.AddButton("home", &m.home, v.startHoming)
	fs.form.SetVisibleFunc("home", func() bool { return v.canMove() && !m.moving && v.profile.HomingSettings()[22] == "1" })
	fs.form.SetVisibleFunc("stop", func() bool { return v.canMove() && m.moving })
	fs.form.SetVisibleFunc("unlock", func() bool {
		return v.canMove() && !m.moving && strings.HasPrefix(m.report.State, "Alarm")
	})
}

func jogID(axis, direction int) string {
	return "jog_" + string(machine.AxisNames[axis]) + []string{"-", "+"}[direction]
}

// pollStatus asks for status reports while conn is open, so the machine
// state and the limit switches show live.
func (v *setupView) pollStatus(conn *grbl.Conn) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-conn.Gone():
			return
		case <-ticker.C:
		}
		asked := time.Now()
		report, err := conn.Status(time.Second)
		if err != nil {
			continue // closed: noticed above; no answer: ask again
		}
		v.actions <- func() { v.reported(conn, report, asked) }
		v.invalidate()
	}
}

// reported takes a status report asked for at the given time. A jog ends
// with the first report asked after GRBL accepted it that no longer shows
// motion; earlier reports may predate the jog.
func (v *setupView) reported(conn *grbl.Conn, report grbl.Report, asked time.Time) {
	if v.conn != conn {
		return
	}
	m := &v.motion
	m.report = report
	if report.HasWCO {
		m.wco = report.WCO
	}
	if m.moving && !m.accepted.IsZero() && asked.After(m.accepted) && report.State != "Jog" && report.State != "Run" {
		m.moving = false
	}
}

// startJog writes the profile's motion settings to the controller and
// moves the axes together by distance mm at feed mm/min. The status
// reports tell when the motion ends.
func (v *setupView) startJog(axes []int, distance, feed float64) {
	v.startMotion(func(c *grbl.Conn) error { return c.JogAxes(axes, distance, feed) })
}

// startMotion writes the profile's motion settings to the controller and
// sends the jog motion move.
func (v *setupView) startMotion(move func(*grbl.Conn) error) {
	m := &v.motion
	if !v.canMove() || m.moving {
		return
	}
	conn, settings := v.conn, v.profile.MotionSettings()
	// A triggered switch would stop any move at once, also the one away
	// from it: that move runs without hard limits.
	m.unprotected = m.report.Limits != "" && settings[21] == "1"
	if m.unprotected {
		settings[21] = "0"
	}
	m.moving, m.accepted = true, time.Time{}
	m.cancelled.Store(false)
	go func() {
		sent, err := v.jog(conn, settings, move)
		accepted := time.Now()
		v.actions <- func() {
			if err != nil || !sent {
				m.moving = false
			} else {
				m.accepted = accepted
			}
			if err != nil {
				v.setStatus(motionProblem(err))
			}
		}
		v.invalidate()
	}()
}

// jog sends the settings and the motion; sent is false if the user stopped
// before the motion was sent.
func (v *setupView) jog(conn *grbl.Conn, settings map[int]string, move func(*grbl.Conn) error) (sent bool, err error) {
	written, err := conn.Apply(settings)
	if err != nil {
		return false, err
	}
	if written > 0 {
		v.actions <- func() { v.setStatus(i18n.Tf("%d settings sent to the controller.", written)) }
	}
	if v.motion.cancelled.Load() {
		return false, nil
	}
	return true, move(conn)
}

// stopMotion cancels the jog at once. The status reports then show the
// machine come to rest.
func (v *setupView) stopMotion() {
	v.motion.cancelled.Store(true)
	if v.conn == nil {
		return
	}
	if v.motion.homing {
		// Only a reset stops homing; GRBL is in alarm afterwards.
		if err := v.conn.Abort(); err != nil {
			v.setStatus(motionProblem(err))
			return
		}
		v.setStatus(i18n.T("Stopped."))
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
		v.actions <- func() {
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
	var ae *grbl.AlarmError
	if errors.As(err, &ae) {
		return i18n.Tf("The controller raised alarm %d during %q.", ae.Code, ae.Command)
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
		children = append(children, v.stopLink(style))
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
	children = append(children, v.stateRows(style)...)
	if m.report.Limits != "" && v.profile.MotionSettings()[21] == "1" && !m.moving {
		children = append(children, layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style,
			i18n.T("A limit switch is triggered. The next move runs without limit switch protection: move away from the switch."))).Layout))
	}
	return append(children, v.unlockRows(style)...)
}

// stopLink stops any motion: a jog or the homing cycle.
func (v *setupView) stopLink(style *ui.Style) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		stop := ui.IconLink(style, &v.motion.stop, ui.Close, i18n.T("Stop"))
		stop.TextColor = style.Palette.No
		stop.Size = 22
		return stop.Layout(gtx)
	})
}

// stateRows show the machine state and the triggered limit switches live.
func (v *setupView) stateRows(style *ui.Style) []layout.FlexChild {
	m := &v.motion
	if m.report.State == "" {
		return nil
	}
	limits := mutedLabel(style, i18n.T("none triggered"))
	if m.report.Limits != "" {
		limits = ui.ColorLabel(style.Palette.No, ui.Label(style, spaced(m.report.Limits))).Layout
	}
	return []layout.FlexChild{spacer(8),
		motionRow(style, i18n.T("Machine state"), ui.Label(style, m.report.State).Layout),
		motionRow(style, i18n.T("Limit switches"), limits)}
}

// unlockRows offer to leave the alarm state.
func (v *setupView) unlockRows(style *ui.Style) []layout.FlexChild {
	if !v.fields.form.IsVisible("unlock") {
		return nil
	}
	return []layout.FlexChild{
		layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.T("The controller is in alarm, e.g. after a limit switch was hit."))).Layout),
		layout.Rigid(ui.IconLink(style, &v.motion.unlock, ui.Check, i18n.T("Unlock")).Layout)}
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

// spaced puts spaces between axis letters: "XU" becomes "X U".
func spaced(letters string) string {
	return strings.Join(strings.Split(letters, ""), " ")
}

// startHoming writes the profile's settings and runs the homing cycle.
// Afterwards the machine stays where homing left it.
func (v *setupView) startHoming() {
	m := &v.motion
	if !v.canMove() || m.moving {
		return
	}
	conn, settings := v.conn, v.profile.MotionSettings()
	m.moving, m.homing, m.accepted = true, true, time.Time{}
	m.cancelled.Store(false)
	go func() {
		_, err := conn.Apply(settings)
		if err == nil && !m.cancelled.Load() {
			err = conn.Home()
		}
		v.actions <- func() {
			m.moving, m.homing = false, false
			switch {
			case err == nil && !m.cancelled.Load():
				v.setStatus(i18n.T("Homing done."))
			case err != nil && !m.cancelled.Load():
				v.setStatus(motionProblem(err))
			}
		}
		v.invalidate()
	}()
}
