package grbl

import (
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
	if state, err := c.Status(time.Second); err != nil || state != "Idle" {
		t.Fatalf("state %q, %v", state, err)
	}
	if err := c.Jog(2, -10, 500); err != nil {
		t.Fatal(err)
	}
	if fake.received[0] != "$J=G91 G21 U-10.000 F500.000" {
		t.Fatalf("sent %q", fake.received[0])
	}
	if state, _ := c.Status(time.Second); state != "Jog" {
		t.Fatalf("state %q", state)
	}
	if err := c.CancelJog(); err != nil {
		t.Fatal(err)
	}
	if state, _ := c.Status(time.Second); state != "Idle" {
		t.Fatalf("state %q after cancel", state)
	}
	if err := c.Jog(4, 1, 1); err == nil {
		t.Fatal("jogged a fifth axis")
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
