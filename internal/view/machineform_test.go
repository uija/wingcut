package view

import (
	"bufio"
	"image"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/uija/wingcut/internal/firmware"
	"github.com/uija/wingcut/internal/grbl"
)

func TestSetupSavesProfileOnFirstChange(t *testing.T) {
	v, _ := testSetup(t)
	if v.profile == nil || v.profile.ID() != "" || v.config.Machine != "" {
		t.Fatal("starting profile missing or saved without a change")
	}
	cell := v.axisCells["steps"][2].(*numberField)
	cell.editor.SetText("81,5")
	cell.changed()
	if v.profile.Axes[2].StepsPerMM != 81.5 || v.profile.ID() == "" || v.config.Machine != v.profile.ID() {
		t.Fatalf("value %v, id %q, active %q", v.profile.Axes[2].StepsPerMM, v.profile.ID(), v.config.Machine)
	}
	profiles, err := v.store.List()
	if err != nil || len(profiles) != 1 || profiles[0].Axes[2].StepsPerMM != 81.5 {
		t.Fatalf("stored %d profiles, %v", len(profiles), err)
	}
	if v.profileSelect.values[0] != v.profile.ID() {
		t.Fatal("choice still points to the unsaved profile")
	}
}

func TestSetupSeveralProfiles(t *testing.T) {
	v, _ := testSetup(t)
	first := v.profile
	v.addProfile()
	if len(v.profiles) != 2 || v.profile == first || v.profile.Name != "Machine 2" || v.config.Machine != v.profile.ID() {
		t.Fatalf("new profile %q, active %q", v.profile.Name, v.config.Machine)
	}
	if !v.fields.form.IsVisible("delete_profile") {
		t.Fatal("no way to delete")
	}
	v.nameEditor.SetText("Keller")
	v.profile.Name = v.nameEditor.Text()
	v.renamed()
	if v.profileSelect.box.Options()[1] != "Keller" {
		t.Fatalf("options %v", v.profileSelect.box.Options())
	}
	second := v.profile
	v.selectProfile(first.ID())
	if v.profile != first || v.config.Machine != first.ID() {
		t.Fatal("not switched")
	}
	v.removeProfile(second)
	if len(v.profiles) != 1 || v.fields.form.IsVisible("delete_profile") {
		t.Fatal("not deleted, or the last one could be deleted")
	}
}

func TestSetupHeatUpOnlyForManualWire(t *testing.T) {
	v, _ := testSetup(t)
	if !v.fields.form.IsVisible("heat_up") {
		t.Fatal("heat-up hidden for manual wire")
	}
	v.profile.Wire = "pwm"
	if v.fields.form.IsVisible("heat_up") {
		t.Fatal("heat-up shown for PWM")
	}
}

// fakeBoard answers jogging like GRBL: settings, jog and status reports.
func fakeBoard(t *testing.T, board net.Conn, sent chan<- string) {
	state := "Idle"
	reader := bufio.NewReader(board)
	var line []byte
	say := func(s string) { board.Write([]byte(s + "\r\n")) }
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		switch b {
		case '?':
			say("<" + state + "|MPos:0,0,0,0|FS:0,0>")
		case 0x85:
			state = "Idle"
			sent <- "cancel"
		case 0x18:
			sent <- "reset"
			if state == "Home" {
				say("ALARM:6")
			}
			state = "Alarm"
			say("Grbl 1.2i ['$' for help]")
		case '\n':
			command := strings.TrimSpace(string(line))
			line = line[:0]
			if command == "$$" {
				say("$100=250.000")
			} else {
				sent <- command
			}
			if strings.HasPrefix(command, "$J=") {
				state = "Jog"
			}
			if command == "$H" {
				state = "Home" // runs until reset
				continue
			}
			say("ok")
		default:
			line = append(line, b)
		}
	}
}

func TestSetupJogsAndStops(t *testing.T) {
	v, status := testSetup(t)
	if v.canMove() {
		t.Fatal("movable without connection")
	}
	app, board := net.Pipe()
	defer board.Close()
	sent := make(chan string, 64)
	go fakeBoard(t, board, sent)
	conn := grbl.Attach(app)
	defer conn.Close()
	v.connected("/dev/ttyUSB0", conn, firmware.Current, firmware.Version, nil)
	if !v.canMove() || !v.fields.form.IsVisible("jog_X+") || v.fields.form.IsVisible("stop") {
		t.Fatal("jog not offered")
	}
	v.startJog([]int{1}, -v.motion.distance, v.motion.feed)
	if !v.motion.moving || !v.fields.form.IsVisible("stop") || v.fields.form.IsVisible("jog_X+") {
		t.Fatal("no stop while moving")
	}
	var commands []string
	for c := range sent {
		commands = append(commands, c)
		if strings.HasPrefix(c, "$J=") {
			break
		}
	}
	want := []string{"$1=255", "$3=0", "$5=0", "$20=0", "$21=1", "$22=1", "$23=15", "$24=50.000", "$25=500.000", "$27=2.000", "$40=1", "$41=2", "$42=5", "$43=6", "$44=0", "$45=10", "$46=5", "$47=0"}
	if !slices.Equal(commands[:len(want)], want) || commands[len(commands)-1] != "$J=G91 G21 Y-10.000 F300.000" {
		t.Fatalf("sent %v", commands)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(800, 600))}
	v.Update(gtx) // show what happened so far
	v.stopMotion()
	if <-sent != "cancel" {
		t.Fatal("no jog cancel")
	}
	deadline := time.Now().Add(2 * time.Second)
	for v.motion.moving && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		v.Update(gtx)
	}
	if v.motion.moving || v.motion.report.State != "Idle" || !strings.Contains(*status, "Stopped") {
		t.Fatalf("moving %v, state %q, status %q", v.motion.moving, v.motion.report.State, *status)
	}
}

func TestSetupSendsLimitSettingsAtOnce(t *testing.T) {
	v, _ := testSetup(t)
	app, board := net.Pipe()
	defer board.Close()
	sent := make(chan string, 64)
	go fakeBoard(t, board, sent)
	conn := grbl.Attach(app)
	defer conn.Close()
	v.connected("/dev/ttyUSB0", conn, firmware.Current, firmware.Version, nil)
	// Y's switch is a normally closed one on Z-max.
	choice := v.axisCells["limit_input"][1].(*selectField)
	choice.box.SetSelected(6)
	v.profile.Axes[1].LimitInput = 6
	v.profile.Axes[1].NormallyClosed = true
	v.limitsChanged()
	var got []string
	for len(got) < 7 {
		select {
		case c := <-sent:
			got = append(got, c)
		case <-time.After(2 * time.Second):
			t.Fatalf("sent only %v", got)
		}
	}
	want := []string{"$5=0", "$21=1", "$40=1", "$41=6", "$42=5", "$43=6", "$44=2"}
	if !slices.Equal(got, want) {
		t.Fatalf("sent %v", got)
	}
	profiles, _ := v.store.List()
	if len(profiles) != 1 || profiles[0].Axes[1].LimitInput != 6 {
		t.Fatal("not saved")
	}
}

func TestSetupHomingStops(t *testing.T) {
	v, status := testSetup(t)
	app, board := net.Pipe()
	defer board.Close()
	sent := make(chan string, 64)
	go fakeBoard(t, board, sent)
	conn := grbl.Attach(app)
	defer conn.Close()
	v.connected("/dev/ttyUSB0", conn, firmware.Current, firmware.Version, nil)
	if !v.fields.form.IsVisible("home") {
		t.Fatal("no homing button")
	}
	v.startHoming()
	for c := ""; c != "$H"; {
		select {
		case c = <-sent:
		case <-time.After(2 * time.Second):
			t.Fatal("no $H")
		}
	}
	v.stopMotion()
	if c := <-sent; c != "reset" {
		t.Fatalf("sent %q", c)
	}
	deadline := time.After(2 * time.Second)
	for v.motion.homing {
		select {
		case action := <-v.actions:
			action()
		case <-deadline:
			t.Fatal("homing did not end")
		}
	}
	if *status != "Stopped." {
		t.Fatalf("status %q", *status)
	}
}
