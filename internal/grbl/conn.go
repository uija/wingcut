// Package grbl talks to a GRBL controller over a serial line.
package grbl

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/uija/wingcut/internal/firmware"
	"go.bug.st/serial"
)

// BaudRate is GRBL's default serial speed.
const BaudRate = 115200

var (
	// ErrNoGrbl means the board did not greet like GRBL.
	ErrNoGrbl = errors.New("no GRBL answer")
	// ErrTimeout means a command got no answer in time.
	ErrTimeout = errors.New("no answer from the controller")
	// ErrClosed means the connection is gone.
	ErrClosed = errors.New("connection closed")
)

// CommandError is GRBL's "error:N" answer.
type CommandError struct {
	Command string
	Code    int
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("%s: GRBL error %d", e.Command, e.Code)
}

// AlarmError is GRBL's "ALARM:N" message, e.g. when a homing cycle fails
// or is aborted.
type AlarmError struct {
	Command string
	Code    int
}

func (e *AlarmError) Error() string {
	return fmt.Sprintf("%s: GRBL alarm %d", e.Command, e.Code)
}

// Conn is an open connection. Commands are sent one at a time.
type Conn struct {
	port    io.ReadWriteCloser
	lines   chan string
	done    chan struct{}
	gone    chan struct{}
	command sync.Mutex  // one command at a time
	writing sync.Mutex  // one write at a time
	reports chan string // latest status report
	once    sync.Once

	// Welcome is GRBL's greeting, e.g. "Grbl 1.2i ['$' for help]".
	Welcome string
}

// Open connects to the serial port name. Opening resets an Arduino Mega;
// Open waits for GRBL's greeting.
func Open(name string) (*Conn, error) {
	port, err := serial.Open(name, &serial.Mode{BaudRate: BaudRate})
	if err != nil {
		return nil, err
	}
	c := newConn(port)
	if err := c.waitWelcome(3*time.Second, 2*time.Second); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Attach uses an already open line, e.g. a pipe to a simulated controller.
func Attach(port io.ReadWriteCloser) *Conn {
	return newConn(port)
}

func newConn(port io.ReadWriteCloser) *Conn {
	c := &Conn{port: port, lines: make(chan string, 64), reports: make(chan string, 1), done: make(chan struct{}), gone: make(chan struct{})}
	go c.read()
	return c
}

func (c *Conn) read() {
	defer close(c.gone)
	scanner := bufio.NewScanner(c.port)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "<") {
			// Status reports go aside; only the latest counts.
			select {
			case <-c.reports:
			default:
			}
			c.reports <- line
			continue
		}
		select {
		case c.lines <- line:
		case <-c.done:
			return
		}
	}
	close(c.lines)
}

// Gone is closed when the line stops, e.g. because the board was unplugged
// or Close was called.
func (c *Conn) Gone() <-chan struct{} {
	return c.gone
}

// waitWelcome waits for the greeting after the reset that opening the port
// causes. Boards that do not reset get a soft reset (Ctrl-X) after first.
func (c *Conn) waitWelcome(first, second time.Duration) error {
	if c.awaitWelcome(first) {
		return nil
	}
	if err := c.write([]byte{0x18}); err != nil {
		return err
	}
	if c.awaitWelcome(second) {
		return nil
	}
	return ErrNoGrbl
}

func (c *Conn) awaitWelcome(timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return false
			}
			if strings.HasPrefix(line, "Grbl ") {
				c.Welcome = line
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// Command sends one line and returns the lines GRBL answers before "ok".
func (c *Conn) Command(command string, timeout time.Duration) ([]string, error) {
	c.command.Lock()
	defer c.command.Unlock()
	if err := c.write([]byte(command + "\n")); err != nil {
		return nil, err
	}
	var answer []string
	deadline := time.After(timeout)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return answer, ErrClosed
			}
			switch {
			case line == "ok":
				return answer, nil
			case strings.HasPrefix(line, "error:"):
				code := 0
				fmt.Sscanf(line, "error:%d", &code)
				return answer, &CommandError{Command: command, Code: code}
			case strings.HasPrefix(line, "ALARM:"):
				code := 0
				fmt.Sscanf(line, "ALARM:%d", &code)
				return answer, &AlarmError{Command: command, Code: code}
			default:
				answer = append(answer, line)
			}
		case <-deadline:
			return answer, ErrTimeout
		}
	}
}

// Firmware asks for the build info and tells whether the board runs the
// firmware WingCut ships.
func (c *Conn) Firmware() (firmware.Status, string, error) {
	lines, err := c.Command("$I", 2*time.Second)
	if err != nil {
		var ce *CommandError
		if errors.As(err, &ce) {
			// GRBL, but without the build info command WingCut needs.
			return firmware.Unknown, "", nil
		}
		return firmware.Unknown, "", err
	}
	status, version := firmware.Identify(lines)
	return status, version, nil
}

// Settings reads all "$n=value" settings.
func (c *Conn) Settings() (map[int]string, error) {
	lines, err := c.Command("$$", 2*time.Second)
	if err != nil {
		return nil, err
	}
	settings := map[int]string{}
	for _, line := range lines {
		var number int
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.HasPrefix(key, "$") {
			continue
		}
		if _, err := fmt.Sscanf(key, "$%d", &number); err == nil {
			settings[number] = strings.TrimSpace(value)
		}
	}
	return settings, nil
}

// Close ends the connection.
func (c *Conn) Close() error {
	var err error
	c.once.Do(func() {
		close(c.done)
		err = c.port.Close()
	})
	return err
}
