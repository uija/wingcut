package view

import (
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/firmware"
	"github.com/uija/wingcut/internal/grbl"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/style"
	"github.com/uija/wingcut/internal/ui/plot"
	"github.com/uija/wingcut/internal/wing"
)

// TestRenderPreviews writes the previews as PNG images for a visual check:
//
//	RENDER_DIR=/some/dir go test ./internal/view -run RenderPreviews
func TestRenderPreviews(t *testing.T) {
	out := os.Getenv("RENDER_DIR")
	if out == "" {
		t.Skip()
	}
	st := &style.Style
	st.Theme = material.NewTheme()
	shapes := testShapes(t)
	views := map[string]plot.View{
		"ribs0.png":          ribView(st, shapes, 0),
		"ribs1.png":          ribView(st, shapes, 1),
		"planform.png":       planformView(st, shapes, true, 1),
		"wireframe.png":      wireframeView(st, shapes, true, 1, newCamera(-25, 20)),
		"wireframe-span.png": wireframeView(st, shapes, false, 1, newCamera(-70, 15)),
		"ribs-skin.png": ribView(st, testShapesWith(t, func(w *wing.Wing) {
			w.Sections[0].Sheeting, w.Sections[0].NoseStrip, w.Sections[0].TailStrip = 2, 8, 15
			w.Sections[0].Cutouts = append(w.Sections[0].Cutouts, wing.Cutout{Shape: wing.Rectangular, Position: 40, PositionUnit: wing.Percent, Width: 10, Height: 3, Placement: wing.TopBottom})
		}), 0),
	}
	for name, v := range views {
		size := image.Pt(900, 500)
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Fatal(err)
		}
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(size)}
		paint.Fill(gtx.Ops, st.Palette.Window)
		v.Padding = 16
		v.Layout(gtx)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		win.Release()
	}
}

// TestRenderShell writes the whole window with the design area as PNG.
func TestRenderShell(t *testing.T) {
	out := os.Getenv("RENDER_DIR")
	if out == "" {
		t.Skip()
	}
	cfg, err := config.LoadFile(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	shell := NewShell(cfg, func() {}, func() {})
	shell.design.selected = 0
	shell.design.wing.Sections[0].Cutouts = []wing.Cutout{
		{Shape: wing.Round, Position: 30, PositionUnit: wing.Percent, Diameter: 8, Placement: wing.Center, Joiner: true},
		{Shape: wing.Rectangular, Position: 35, PositionUnit: wing.Percent, Width: 8, Height: 2, Placement: wing.TopBottom},
	}
	// A split between two airfoils shows the blended rib.
	shell.design.wing.Sections[0].End.Airfoil = "NACA 2412"
	if _, err := shell.design.wing.Split(0, 200, shell.design.library); err != nil {
		t.Fatal(err)
	}
	shell.design.buildEditor()
	shell.design.validate()
	turned := shell.design.preview.nav(preview3D)
	turned.Azimuth, turned.Elevation = 30, 35
	type shot struct {
		mode        previewMode
		sectionOnly bool
	}
	for _, sh := range []shot{{previewRibs, false}, {previewPlanform, false}, {preview3D, false}, {preview3D, true}} {
		mode := sh.mode
		shell.design.preview.mode = mode
		shell.design.preview.sectionOnly = sh.sectionOnly
		size := image.Pt(1280, 800)
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Fatal(err)
		}
		var ops op.Ops
		// Two frames: the first registers input, the second shows the state.
		for range 2 {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(size), Now: time.Now()}
			shell.Layout(gtx)
		}
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("shell-%d%s.png", mode, map[bool]string{true: "-section"}[shell.design.preview.sectionOnly])))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		win.Release()
	}
}

// TestRenderSetup writes the control and setup areas after a failed
// connection attempt (control.png, setup.png) and while connected to a
// board with the WingCut firmware (setup-connected.png,
// control-connected.png, control-connected-lower.png).
func TestRenderSetup(t *testing.T) {
	out := os.Getenv("RENDER_DIR")
	if out == "" {
		t.Skip()
	}
	dir := t.TempDir()
	cfg, err := config.LoadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	shell := NewShell(cfg, func() {}, func() {})
	shell.active = shell.areas[1]
	setup := shell.setup
	// Start from the starting profile, not from the user's profiles.
	if setup.store, err = machine.Open(filepath.Join(dir, "machines")); err != nil {
		t.Fatal(err)
	}
	setup.loadProfiles()
	setup.ports = []grbl.Port{{Name: "/dev/ttyUSB0", Label: "/dev/ttyUSB0 (Arduino Mega 2560)", USB: true}, {Name: "/dev/ttyS0", Label: "/dev/ttyS0"}}
	setup.port = "/dev/ttyUSB0"
	setup.buildFields()
	setup.connected("/dev/ttyUSB0", nil, firmware.Unknown, "", grbl.ErrNoGrbl)
	shell.active = shell.areas[2]
	renderShell(t, shell, filepath.Join(out, "control.png"))
	shell.active = shell.areas[1]
	renderShell(t, shell, filepath.Join(out, "setup.png"))

	app, board := net.Pipe()
	defer board.Close()
	conn := grbl.Attach(app)
	defer conn.Close()
	setup.connected("/dev/ttyUSB0", conn, firmware.Current, firmware.Version, nil)
	setup.reported(conn, grbl.ParseReport("<Idle|MPos:120.000,35.500,118.250,35.500|FS:0,0|Pn:V|WCO:20,5.5,18.25,5.5>"), time.Now())
	renderShell(t, shell, filepath.Join(out, "setup-connected.png"))
	shell.active = shell.areas[2]
	renderShell(t, shell, filepath.Join(out, "control-connected.png"))
	// The lower part: zero point and homing.
	setup.controlList.Position.First = 14
	renderShell(t, shell, filepath.Join(out, "control-connected-lower.png"))
}

func renderShell(t *testing.T, shell *Shell, file string) {
	t.Helper()
	size := image.Pt(1280, 800)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Release()
	var ops op.Ops
	for range 2 {
		ops.Reset()
		shell.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(size), Now: time.Now()})
	}
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
