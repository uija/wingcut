package view

import (
	"errors"
	"log"
	"sync/atomic"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/firmware"
	"github.com/uija/wingcut/internal/grbl"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

// setupView connects to the machine and edits the machine profiles.
type setupView struct {
	style      *ui.Style
	invalidate func()
	setStatus  func(string)
	actions    chan func()

	fields     *fieldSet
	ports      []grbl.Port
	port       string
	refresh    widget.Clickable
	connect    widget.Clickable
	disconnect widget.Clickable
	install    widget.Clickable

	conn       *grbl.Conn
	connecting bool
	firmware   firmware.Status
	version    string
	problem    string // why the last connection attempt failed
	noGrbl     string // port where no GRBL answered last

	flashing bool
	progress atomic.Int32 // flashing progress in permille

	config        *config.Config
	store         *machine.Store // nil if the profile directory is unavailable
	profiles      []*machine.Profile
	profile       *machine.Profile
	profileSelect *selectField
	nameEditor    widget.Editor
	newProfile    widget.Clickable
	deleteProfile widget.Clickable
	axisCells     map[string]*[4]field

	motion      motionTest
	pad         jogPad
	zero        zeroPoint
	list        widget.List
	controlList widget.List
}

func newSetupView(style *ui.Style, cfg *config.Config, store *machine.Store, invalidate func(), setStatus func(string)) *setupView {
	v := &setupView{style: style, config: cfg, store: store, invalidate: invalidate, setStatus: setStatus,
		actions: make(chan func(), 16)}
	v.motion.distance, v.motion.feed = 10, 300
	v.pad.step, v.pad.feed, v.pad.coupled = 2, 500, true
	v.list.Axis = layout.Vertical
	v.controlList.Axis = layout.Vertical
	v.loadProfiles()
	v.refreshPorts()
	return v
}

func (v *setupView) refreshPorts() {
	ports, err := grbl.Ports()
	if err != nil {
		log.Printf("Unable to list serial ports. %v", err)
	}
	v.ports = ports
	if !v.hasPort(v.port) {
		v.port = ""
		if len(ports) > 0 {
			v.port = ports[0].Name
		}
	}
	v.buildFields()
}

func (v *setupView) hasPort(name string) bool {
	for _, p := range v.ports {
		if p.Name == name {
			return true
		}
	}
	return false
}

func (v *setupView) buildFields() {
	fs := newFieldSet()
	names := make([]string, len(v.ports))
	labels := make([]string, len(v.ports))
	for i, p := range v.ports {
		names[i], labels[i] = p.Name, p.Label
	}
	fs.choice("port", "Port", names, labels, true, v.port, func(name string) { v.port = name }).width = 420
	fs.form.AddButton("refresh", &v.refresh, v.refreshPorts)
	fs.form.AddButton("connect", &v.connect, v.startConnect)
	fs.form.AddButton("disconnect", &v.disconnect, v.close)
	fs.form.AddButton("install", &v.install, v.startFlash)
	idle := func() bool { return v.conn == nil && !v.connecting && !v.flashing }
	fs.form.SetVisibleFunc("port", func() bool { return idle() && len(v.ports) > 0 })
	fs.form.SetVisibleFunc("refresh", idle)
	fs.form.SetVisibleFunc("connect", func() bool { return idle() && v.port != "" })
	fs.form.SetVisibleFunc("disconnect", func() bool { return v.conn != nil })
	fs.form.SetVisibleFunc("install", v.offersFirmware)
	v.profileFields(fs)
	v.motionFields(fs)
	v.jogPadFields(fs)
	v.zeroPointFields(fs)
	v.fields = fs
}

// offersFirmware tells whether the board lacks the WingCut firmware, so
// that installing it makes sense.
func (v *setupView) offersFirmware() bool {
	switch {
	case v.connecting || v.flashing || v.port == "":
		return false
	case v.conn != nil:
		return v.firmware != firmware.Current
	}
	return v.noGrbl == v.port
}

// startFlash writes the WingCut firmware onto the board in the background
// and connects again afterwards.
func (v *setupView) startFlash() {
	port := v.port
	if v.conn != nil {
		// The bootloader needs the port.
		v.conn.Close()
		v.conn = nil
	}
	v.flashing, v.problem = true, ""
	v.progress.Store(0)
	v.setStatus(i18n.Tf("Installing the WingCut firmware on %s…", port))
	go func() {
		err := grbl.Flash(port, func(share float64) {
			v.progress.Store(int32(share * 1000))
			v.invalidate()
		})
		v.actions <- func() { v.flashed(port, err) }
		v.invalidate()
	}()
}

func (v *setupView) flashed(port string, err error) {
	v.flashing = false
	if err != nil {
		v.problem = i18n.Tf("Installing the firmware on %s failed: %v", port, err)
		v.noGrbl = port // offer to try again
		v.setStatus(v.problem)
		return
	}
	v.port = port
	v.startConnect()
}

// startConnect opens the port in the background: the board resets and
// takes a moment to greet.
func (v *setupView) startConnect() {
	port := v.port
	v.connecting, v.problem = true, ""
	v.setStatus(i18n.Tf("Connecting to %s…", port))
	go func() {
		conn, err := grbl.Open(port)
		status, version := firmware.Unknown, ""
		if err == nil {
			status, version, err = conn.Firmware()
			if err != nil {
				conn.Close()
				conn = nil
			}
			if err == nil && status == firmware.Current {
				// No zero point from an earlier session: the towers may have
				// been moved since. In alarm GRBL refuses this; opening the
				// port reset the board then, which forgot G92 anyway.
				if err := conn.ClearZero(); err != nil {
					log.Printf("Unable to clear the zero point. %v", err)
				}
			}
		}
		v.actions <- func() { v.connected(port, conn, status, version, err) }
		v.invalidate()
	}()
}

func (v *setupView) connected(port string, conn *grbl.Conn, status firmware.Status, version string, err error) {
	v.connecting = false
	v.firmware, v.version, v.noGrbl = status, version, ""
	switch {
	case errors.Is(err, grbl.ErrNoGrbl):
		// Something answers, or nothing does: either way not GRBL.
		v.noGrbl = port
		v.problem = i18n.Tf("No GRBL answers on %s. The board may need the WingCut firmware.", port)
		v.setStatus(v.problem)
		return
	case err != nil:
		v.problem = i18n.Tf("Unable to connect to %s: %v", port, err)
		v.setStatus(v.problem)
		return
	}
	v.conn = conn
	v.setStatus(i18n.Tf("Connected to %s.", port))
	v.motion.report, v.motion.wco = grbl.Report{}, [4]float64{}
	if status == firmware.Current {
		go v.pollStatus(conn)
	}
	go func() {
		<-conn.Gone()
		v.actions <- func() {
			if v.conn == conn {
				v.conn = nil
				v.setStatus(i18n.Tf("The connection to %s was lost.", port))
			}
		}
		v.invalidate()
	}()
}

func (v *setupView) close() {
	if v.conn == nil {
		return
	}
	conn := v.conn
	v.conn = nil
	if err := conn.Close(); err != nil {
		log.Printf("Unable to close the connection. %v", err)
	}
	v.setStatus(i18n.T("Disconnected."))
}

func (v *setupView) Update(gtx layout.Context) {
	for {
		select {
		case action := <-v.actions:
			action()
			continue
		default:
		}
		break
	}
	v.fields.update(gtx)
}

func (v *setupView) Layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	v.fields.form.LayoutInputLayer(gtx)
	children := []layout.FlexChild{
		layout.Rigid(ui.PageTitle(style, i18n.T("Setup"), gtx).Layout),
		spacer(12),
	}
	children = append(children, v.connectionRows(style)...)
	// The motion test sits next to the profile, so values and their test
	// are on screen together.
	profile := append([]layout.FlexChild{layout.Rigid(ui.HeaderLabel(style, i18n.T("Machine profile")).Layout), spacer(4)}, v.profileRows(style)...)
	motion := v.motionRows(style)
	children = append(children, spacer(20), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, profile...)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(40)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(520)))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, motion...)
			}),
		)
	}))
	list := material.List(style.Theme, &v.list)
	return list.Layout(gtx, len(children), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children[i])
	})
}

// firmwareLine describes the firmware found on the board.
func (v *setupView) firmwareLine() layout.Widget {
	style := v.style
	switch {
	case v.conn != nil && v.firmware == firmware.Current:
		return ui.ColorLabel(style.Palette.Yes, ui.Label(style, i18n.Tf("WingCut firmware (GRBL-Mega-5X %s)", v.version))).Layout
	case v.conn != nil && v.firmware == firmware.Other:
		return ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.Tf("The board runs GRBL-Mega-5X %s, which is not the WingCut firmware.", v.version))).Layout
	case v.conn != nil:
		return ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.T("The board runs a GRBL that is not the WingCut firmware."))).Layout
	case v.problem != "":
		return ui.ColorLabel(style.Palette.No, ui.Label(style, v.problem)).Layout
	}
	return nil
}

// connectionRows choose the port, connect and show the firmware found,
// with the offer to install the WingCut firmware.
func (v *setupView) connectionRows(style *ui.Style) []layout.FlexChild {
	children := []layout.FlexChild{
		layout.Rigid(ui.HeaderLabel(style, i18n.T("Connection")).Layout),
		spacer(4),
	}
	switch {
	case v.conn != nil:
		children = append(children, layout.Rigid(ui.Label(style, i18n.Tf("Connected to %s", v.port)).Layout))
	case v.flashing:
		percent := v.progress.Load() / 10
		children = append(children, layout.Rigid(ui.Label(style, i18n.Tf("Installing the WingCut firmware on %s: %d %%", v.port, percent)).Layout),
			spacer(4), layout.Rigid(mutedLabel(style, i18n.T("Do not unplug the board."))))
	case len(v.ports) == 0:
		children = append(children, layout.Rigid(mutedLabel(style, i18n.T("No serial port found. Connect the board via USB and refresh."))))
	default:
		children = append(children, v.fields.rows(style, "port")...)
	}
	children = append(children, spacer(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		var links []layout.FlexChild
		add := func(id string, click *widget.Clickable, icon *widget.Icon, text string) {
			if !v.fields.form.IsVisible(id) {
				return
			}
			links = append(links,
				layout.Rigid(ui.IconLink(style, click, icon, text).Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout))
		}
		add("connect", &v.connect, ui.Connect, i18n.T("Connect"))
		add("disconnect", &v.disconnect, ui.Close, i18n.T("Disconnect"))
		add("refresh", &v.refresh, ui.Refresh, i18n.T("Refresh ports"))
		if v.connecting {
			links = append(links, layout.Rigid(mutedLabel(style, i18n.T("Connecting…"))))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, links...)
	}))
	if line := v.firmwareLine(); line != nil {
		children = append(children, spacer(8), layout.Rigid(line))
	}
	if v.fields.form.IsVisible("install") {
		children = append(children, spacer(8),
			layout.Rigid(ui.IconLink(style, &v.install, ui.Install, i18n.T("Install WingCut firmware")).Layout),
			spacer(4),
			layout.Rigid(mutedLabel(style, i18n.T("Replaces the firmware on the board. GRBL settings may be reset to their defaults."))))
	}
	return children
}
