package grbl

import (
	"bufio"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/uija/wingcut/internal/firmware"
)

// fakeGrbl answers like the controller on the other end of a pipe.
type fakeGrbl struct {
	conn net.Conn
	// greetOnReset delays the greeting until a soft reset arrives, like a
	// board without auto reset.
	greetOnReset bool
	answers      map[string][]string
	// state is reported on "?"; jogging sets it to Jog, cancel to Idle.
	state    string
	received []string // commands not in answers, answered with ok
}

func startFake(t *testing.T, fake *fakeGrbl) *Conn {
	t.Helper()
	app, board := net.Pipe()
	fake.conn = board
	go fake.run()
	c := newConn(app)
	t.Cleanup(func() { c.Close(); board.Close() })
	return c
}

func (f *fakeGrbl) say(lines ...string) {
	for _, l := range lines {
		f.conn.Write([]byte(l + "\r\n"))
	}
}

func (f *fakeGrbl) run() {
	if !f.greetOnReset {
		f.say("", "Grbl 1.2i ['$' for help]")
	}
	reader := bufio.NewReader(f.conn)
	var line []byte
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		switch b {
		case '?':
			f.say("<" + f.stateOr() + "|MPos:0.000,0.000,0.000,0.000|FS:0,0>")
		case 0x85:
			f.state = "Idle"
		case 0x18:
			f.say("Grbl 1.2i ['$' for help]")
		case '\n':
			command := strings.TrimSpace(string(line))
			line = line[:0]
			if answer, ok := f.answers[command]; ok {
				f.say(answer...)
			} else if strings.HasPrefix(command, "$") || strings.HasPrefix(command, "G") {
				f.received = append(f.received, command)
				if strings.HasPrefix(command, "$J=") {
					f.state = "Jog"
				}
				f.say("ok")
			}
		default:
			line = append(line, b)
		}
	}
}

var wingcutAnswers = map[string][]string{
	"$I": {"[VER:" + firmware.Version + ":]", "[AXS:4:XYUV]", "[OPT:VNMHL,35,254,4]", "ok"},
	"$$": {"$0=10", "$100=80.000", "$101=80.000", "$102=80.000", "$103=80.000", "$22=0", "ok"},
	"G1": {"<Idle|MPos:0.000,0.000,0.000,0.000|FS:0,0>", "error:22"},
}

func TestWelcomeAndFirmware(t *testing.T) {
	c := startFake(t, &fakeGrbl{answers: wingcutAnswers})
	if err := c.waitWelcome(time.Second, time.Second); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.Welcome, "Grbl 1.2i") {
		t.Fatalf("welcome %q", c.Welcome)
	}
	status, version, err := c.Firmware()
	if err != nil || status != firmware.Current || version != firmware.Version {
		t.Fatalf("status %v, version %q, %v", status, version, err)
	}
}

func TestSoftResetWhenTheBoardDoesNotGreet(t *testing.T) {
	c := startFake(t, &fakeGrbl{greetOnReset: true, answers: wingcutAnswers})
	if err := c.waitWelcome(50*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestNoGrbl(t *testing.T) {
	app, board := net.Pipe()
	defer board.Close()
	go func() {
		// Some other firmware: talks, but never greets like GRBL, and
		// ignores Ctrl-X.
		board.Write([]byte("start\r\necho: Marlin\r\n"))
		buf := make([]byte, 16)
		for {
			if _, err := board.Read(buf); err != nil {
				return
			}
		}
	}()
	c := newConn(app)
	defer c.Close()
	if err := c.waitWelcome(50*time.Millisecond, 50*time.Millisecond); !errors.Is(err, ErrNoGrbl) {
		t.Fatalf("got %v", err)
	}
}

func TestSettingsAndErrors(t *testing.T) {
	c := startFake(t, &fakeGrbl{answers: wingcutAnswers})
	c.waitWelcome(time.Second, time.Second)
	settings, err := c.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if settings[100] != "80.000" || settings[22] != "0" || len(settings) != 6 {
		t.Fatalf("settings %v", settings)
	}
	_, err = c.Command("G1", time.Second)
	var ce *CommandError
	if !errors.As(err, &ce) || ce.Code != 22 {
		t.Fatalf("got %v", err)
	}
	if _, err := c.Command("unknown", 50*time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestOtherFirmware(t *testing.T) {
	answers := map[string][]string{"$I": {"[VER:1.1h.20190825:]", "[OPT:V,15,128]", "ok"}}
	c := startFake(t, &fakeGrbl{answers: answers})
	c.waitWelcome(time.Second, time.Second)
	status, version, err := c.Firmware()
	if err != nil || status != firmware.Unknown || version != "1.1h.20190825" {
		t.Fatalf("status %v, version %q, %v", status, version, err)
	}
}

func TestGoneWhenTheLineStops(t *testing.T) {
	app, board := net.Pipe()
	c := newConn(app)
	defer c.Close()
	board.Close()
	select {
	case <-c.Gone():
	case <-time.After(time.Second):
		t.Fatal("unplugging not noticed")
	}
}
