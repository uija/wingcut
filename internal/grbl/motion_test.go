package grbl

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func (f *fakeGrbl) stateOr() string {
	if f.state == "" {
		return "Idle"
	}
	return f.state
}

func TestJogStatusAndCancel(t *testing.T) {
	fake := &fakeGrbl{answers: wingcutAnswers}
	c := startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	if r, err := c.Status(time.Second); err != nil || r.State != "Idle" {
		state := r.State
		t.Fatalf("state %q, %v", state, err)
	}
	if err := c.Jog(2, -10, 500); err != nil {
		t.Fatal(err)
	}
	if fake.received[0] != "$J=G91 G21 U-10.000 F500.000" {
		t.Fatalf("sent %q", fake.received[0])
	}
	if r, _ := c.Status(time.Second); r.State != "Jog" {
		state := r.State
		t.Fatalf("state %q", state)
	}
	if err := c.CancelJog(); err != nil {
		t.Fatal(err)
	}
	if r, _ := c.Status(time.Second); r.State != "Idle" {
		state := r.State
		t.Fatalf("state %q after cancel", state)
	}
	if err := c.Jog(4, 1, 1); err == nil {
		t.Fatal("jogged a fifth axis")
	}
}

func TestZeroPoint(t *testing.T) {
	answers := map[string][]string{"$#": {"[G54:1.000,0.000,0.000,0.000]", "[G55:0.000,0.000,0.000,0.000]", "[G92:5.000,0.000,0.000,0.000]", "ok"}}
	fake := &fakeGrbl{answers: answers}
	c := startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	if err := c.ClearZero(); err != nil {
		t.Fatal(err)
	}
	if err := c.SetZero([]int{1, 3}); err != nil {
		t.Fatal(err)
	}
	if err := c.JogToZero([]int{0, 1, 2, 3}, 100); err != nil {
		t.Fatal(err)
	}
	want := []string{"G10 L2 P1 X0.000 Y0.000 U0.000 V0.000", "G92.1", "G92 Y0.000 V0.000", "$J=G90 G21 X0.000 Y0.000 U0.000 V0.000 F200.000"}
	if !slices.Equal(fake.received, want) {
		t.Fatalf("sent %q", fake.received)
	}
	// G54 already 0: the EEPROM is left alone.
	answers["$#"][0] = "[G54:0.000,0.000,0.000,0.000]"
	fake = &fakeGrbl{answers: answers}
	c = startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	if err := c.ClearZero(); err != nil || !slices.Equal(fake.received, []string{"G92.1"}) {
		t.Fatalf("sent %q, %v", fake.received, err)
	}
}

// Both towers together move each at the given feed.
func TestJogAxesTogether(t *testing.T) {
	fake := &fakeGrbl{answers: wingcutAnswers}
	c := startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	if err := c.JogAxes([]int{0, 2}, 10, 300); err != nil {
		t.Fatal(err)
	}
	if fake.received[0] != "$J=G91 G21 X10.000 U10.000 F424.264" {
		t.Fatalf("sent %q", fake.received[0])
	}
}

func TestApplyWritesOnlyChanges(t *testing.T) {
	fake := &fakeGrbl{answers: wingcutAnswers}
	c := startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	written, err := c.Apply(map[int]string{100: "80.000", 101: "81.250", 3: "2", 0: "10"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"$3=2", "$101=81.250"}
	if written != 2 || !slices.Equal(fake.received, want) {
		t.Fatalf("wrote %d: %v", written, fake.received)
	}
}

func TestParseReport(t *testing.T) {
	for line, want := range map[string]Report{
		"<Idle|MPos:0.000,0.000,0.000,0.000|FS:0,0>":        {State: "Idle"},
		"<Alarm|MPos:0,0,0,0|FS:0,0|Pn:XV>":                 {State: "Alarm", Limits: "XV"},
		"<Hold:0|MPos:0,0,0,0|FS:0,0|Pn:PUH>":               {State: "Hold:0", Limits: "U"},
		"<Jog|MPos:1,2,3,4|Bf:15,127|FS:300,0|WCO:0,0,0,0>": {State: "Jog", MPos: [4]float64{1, 2, 3, 4}, HasWCO: true},
		"<Idle|MPos:10.500,-2.000,0.000,7.250|FS:0,0|WCO:5,1,0,-0.75>": {State: "Idle",
			MPos: [4]float64{10.5, -2, 0, 7.25}, WCO: [4]float64{5, 1, 0, -0.75}, HasWCO: true},
	} {
		if got := ParseReport(line); got != want {
			t.Errorf("%s: got %+v", line, got)
		}
	}
}

func TestUnlockResetsFirst(t *testing.T) {
	fake := &fakeGrbl{answers: wingcutAnswers}
	c := startFake(t, fake)
	c.waitWelcome(time.Second, time.Second)
	if err := c.Unlock(); err != nil {
		t.Fatal(err)
	}
	if len(fake.received) != 1 || fake.received[0] != "$X" {
		t.Fatalf("sent %v", fake.received)
	}
}

func TestHome(t *testing.T) {
	c := startFake(t, &fakeGrbl{answers: map[string][]string{"$H": {"ok"}}})
	c.waitWelcome(time.Second, time.Second)
	if err := c.Home(); err != nil {
		t.Fatal(err)
	}
	c = startFake(t, &fakeGrbl{answers: map[string][]string{"$H": {"ALARM:9"}}})
	c.waitWelcome(time.Second, time.Second)
	var ae *AlarmError
	if err := c.Home(); !errors.As(err, &ae) || ae.Code != 9 {
		t.Fatalf("got %v", err)
	}
}
