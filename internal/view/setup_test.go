package view

import (
	"errors"
	"image"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/firmware"
	"github.com/uija/wingcut/internal/grbl"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

func testSetup(t *testing.T) (*setupView, *string) {
	t.Helper()
	status := new(string)
	dir := t.TempDir()
	cfg, err := config.LoadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := machine.Open(filepath.Join(dir, "machines"))
	if err != nil {
		t.Fatal(err)
	}
	v := newSetupView(&ui.Style{Theme: material.NewTheme()}, cfg, store, func() {}, func(s string) { *status = s })
	v.ports = []grbl.Port{{Name: "/dev/ttyUSB0", Label: "/dev/ttyUSB0 (Arduino Mega 2560)", USB: true}}
	v.port = "/dev/ttyUSB0"
	v.buildFields()
	return v, status
}

func TestSetupShowsWhyConnectingFailed(t *testing.T) {
	v, status := testSetup(t)
	v.connected("/dev/ttyUSB0", nil, firmware.Unknown, "", grbl.ErrNoGrbl)
	if v.conn != nil || !strings.Contains(v.problem, "No GRBL") || *status != v.problem {
		t.Fatalf("problem %q, status %q", v.problem, *status)
	}
	if v.firmwareLine() == nil || !v.fields.form.IsVisible("connect") {
		t.Fatal("no message or no way to try again")
	}
	v.connected("/dev/ttyUSB0", nil, firmware.Unknown, "", errors.New("permission denied"))
	if !strings.Contains(v.problem, "permission denied") {
		t.Fatalf("problem %q", v.problem)
	}
}

func TestSetupNoticesUnplugging(t *testing.T) {
	v, status := testSetup(t)
	app, board := net.Pipe()
	conn := grbl.Attach(app)
	v.connected("/dev/ttyUSB0", conn, firmware.Current, firmware.Version, nil)
	if v.conn != conn || v.fields.form.IsVisible("connect") || !v.fields.form.IsVisible("disconnect") {
		t.Fatal("not shown as connected")
	}
	board.Close()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(800, 600))}
	deadline := time.Now().Add(time.Second)
	for v.conn != nil && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		v.Update(gtx)
	}
	if v.conn != nil || !strings.Contains(*status, "lost") {
		t.Fatalf("unplugging not noticed, status %q", *status)
	}
}

func TestSetupOffersTheFirmware(t *testing.T) {
	v, _ := testSetup(t)
	if v.offersFirmware() {
		t.Fatal("offered before connecting")
	}
	v.connected("/dev/ttyUSB0", nil, firmware.Unknown, "", grbl.ErrNoGrbl)
	if !v.offersFirmware() {
		t.Fatal("not offered without GRBL")
	}
	v.port = "/dev/ttyUSB1"
	if v.offersFirmware() {
		t.Fatal("offered for another port")
	}
	v.port = "/dev/ttyUSB0"
	v.connected("/dev/ttyUSB0", nil, firmware.Unknown, "", errors.New("permission denied"))
	if v.offersFirmware() {
		t.Fatal("offered when the port could not be opened")
	}

	app, board := net.Pipe()
	defer board.Close()
	conn := grbl.Attach(app)
	defer conn.Close()
	v.connected("/dev/ttyUSB0", conn, firmware.Other, "1.2h", nil)
	if !v.offersFirmware() {
		t.Fatal("not offered for other firmware")
	}
	v.firmware = firmware.Current
	if v.offersFirmware() {
		t.Fatal("offered although the firmware is current")
	}
}

func TestSetupOffersFlashingAgainAfterFailure(t *testing.T) {
	v, status := testSetup(t)
	v.flashing = true
	if v.offersFirmware() || v.fields.form.IsVisible("connect") {
		t.Fatal("actions shown while flashing")
	}
	v.flashed("/dev/ttyUSB0", firmware.ErrNoBootloader)
	if v.flashing || !v.offersFirmware() || !strings.Contains(*status, "failed") {
		t.Fatalf("status %q", *status)
	}
}

// The offset to the zero point comes only with some reports; the position
// keeps it until the next one.
func TestPositionKeepsTheOffset(t *testing.T) {
	v, _ := testSetup(t)
	app, board := net.Pipe()
	defer board.Close()
	conn := grbl.Attach(app)
	defer conn.Close()
	v.conn = conn
	v.reported(conn, grbl.ParseReport("<Idle|MPos:30,10,0,0|FS:0,0|WCO:20,5,0,-2>"), time.Now())
	v.reported(conn, grbl.ParseReport("<Jog|MPos:31,10,0,0|FS:300,0>"), time.Now())
	want := [4]float64{11, 5, 0, 2}
	for axis, w := range want {
		if got := v.motion.position(axis); got != w {
			t.Errorf("axis %d at %v, want %v", axis, got, w)
		}
	}
}

// Coupled, a cross moves both towers; alone only its own.
func TestJogPadAxes(t *testing.T) {
	p := &jogPad{coupled: true}
	for _, c := range []struct {
		coupled          bool
		tower, direction int
		axes             []int
		sign             float64
	}{
		{true, 0, padUp, []int{1, 3}, 1},
		{true, 1, padLeft, []int{0, 2}, -1},
		{false, 0, padRight, []int{0}, 1},
		{false, 1, padDown, []int{3}, -1},
		{false, 1, padRight, []int{2}, 1},
	} {
		p.coupled = c.coupled
		axes, sign := p.motion(c.tower, c.direction)
		if !slices.Equal(axes, c.axes) || sign != c.sign {
			t.Errorf("%+v: got %v %v", c, axes, sign)
		}
	}
}

func TestAxesName(t *testing.T) {
	for want, axes := range map[string][]int{"X": {0}, "YV": {1, 3}, "all axes": allAxes} {
		if got := axesName(axes); got != want {
			t.Errorf("%v: got %q", axes, got)
		}
	}
}
