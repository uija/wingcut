package grbl

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/uija/wingcut/internal/firmware"
)

// Realtime commands, executed by GRBL at once instead of queued.
const (
	realtimeStatus    = '?'
	realtimeJogCancel = 0x85
)

// write sends data to the controller. Realtime bytes may be sent while a
// command waits for its answer.
func (c *Conn) write(data []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.port.Write(data)
	return err
}

// Report is a status report.
type Report struct {
	// State is e.g. "Idle", "Jog", "Run", "Hold:0" or "Alarm".
	State string
	// Limits are the letters of the axes whose limit switch is triggered.
	Limits string
	// MPos is the machine position in mm, in firmware.Axes order.
	MPos [4]float64
	// WCO is the work coordinate offset; GRBL sends it only now and then,
	// HasWCO tells whether this report carries it. The position relative
	// to the work zero is MPos − WCO.
	WCO    [4]float64
	HasWCO bool
}

// ParseReport reads a report such as "<Idle|MPos:0,0,0,0|FS:0,0|Pn:XU>".
func ParseReport(line string) Report {
	fields := strings.Split(strings.Trim(line, "<>"), "|")
	r := Report{State: fields[0]}
	for _, f := range fields[1:] {
		if values, ok := strings.CutPrefix(f, "MPos:"); ok {
			r.MPos = parseAxes(values)
		}
		if values, ok := strings.CutPrefix(f, "WCO:"); ok {
			r.WCO, r.HasWCO = parseAxes(values), true
		}
		if pins, ok := strings.CutPrefix(f, "Pn:"); ok {
			for _, p := range pins {
				if strings.ContainsRune(firmware.Axes, p) {
					r.Limits += string(p)
				}
			}
		}
	}
	return r
}

// parseAxes reads comma separated values such as "1.000,2.5,0,0".
func parseAxes(values string) [4]float64 {
	var axes [4]float64
	for i, v := range strings.Split(values, ",") {
		if i < len(axes) {
			axes[i], _ = strconv.ParseFloat(v, 64)
		}
	}
	return axes
}

// Status asks for a status report.
func (c *Conn) Status(timeout time.Duration) (Report, error) {
	select {
	case <-c.reports: // drop an old report
	default:
	}
	if err := c.write([]byte{realtimeStatus}); err != nil {
		return Report{}, err
	}
	select {
	case report := <-c.reports:
		return ParseReport(report), nil
	case <-c.gone:
		return Report{}, ErrClosed
	case <-time.After(timeout):
		return Report{}, ErrTimeout
	}
}

// Jog moves the axis (0–3, in firmware.Axes order) by distance mm at feed
// mm/min. It returns when GRBL has accepted the motion, not when it ends.
func (c *Conn) Jog(axis int, distance, feed float64) error {
	return c.JogAxes([]int{axis}, distance, feed)
}

// JogAxes moves the axes together, each by distance mm at feed mm/min.
// GRBL's feed is that of the combined motion, so it is raised by √n for n
// axes: a tower then moves as fast alone as together with the other.
func (c *Conn) JogAxes(axes []int, distance, feed float64) error {
	return c.jog("G91", axes, distance, feed)
}

// JogToZero moves the axes to the zero point at about feed mm/min (see
// JogAxes). Like any jog, CancelJog stops it.
func (c *Conn) JogToZero(axes []int, feed float64) error {
	return c.jog("G90", axes, 0, feed)
}

// jog sends a jog motion in the given distance mode: G91 relative, G90 to
// the position value in work coordinates.
func (c *Conn) jog(mode string, axes []int, value, feed float64) error {
	words, err := axisWords(axes, value)
	if err != nil {
		return err
	}
	command := "$J=" + mode + " G21" + words + " F" + decimal(feed*math.Sqrt(float64(len(axes))))
	_, err = c.Command(command, 2*time.Second)
	return err
}

// axisWords writes " X<value> U<value>" for the axes.
func axisWords(axes []int, value float64) (string, error) {
	words := ""
	for _, axis := range axes {
		if axis < 0 || axis >= len(firmware.Axes) {
			return "", fmt.Errorf("no axis %d", axis)
		}
		words += fmt.Sprintf(" %c%s", firmware.Axes[axis], decimal(value))
	}
	return words, nil
}

// SetZero makes the current position the zero point of the axes. It uses
// G92, which GRBL keeps only in memory: the zero point is gone after the
// board was off, when the towers may have been moved by hand.
func (c *Conn) SetZero(axes []int) error {
	words, err := axisWords(axes, 0)
	if err != nil {
		return err
	}
	_, err = c.Command("G92"+words, 2*time.Second)
	return err
}

// ClearZero forgets any zero point: the G92 offset, and an offset in the
// stored work coordinates G54, which only an earlier program can have
// written. G54 is written only when it is not 0 already, as it lives in
// the EEPROM.
func (c *Conn) ClearZero() error {
	lines, err := c.Command("$#", 2*time.Second)
	if err != nil {
		return err
	}
	for _, line := range lines {
		values, ok := strings.CutPrefix(strings.Trim(line, "[]"), "G54:")
		if ok && parseAxes(values) != [4]float64{} {
			words, _ := axisWords([]int{0, 1, 2, 3}, 0)
			if _, err := c.Command("G10 L2 P1"+words, 2*time.Second); err != nil {
				return err
			}
		}
	}
	_, err = c.Command("G92.1", 2*time.Second)
	return err
}

// CancelJog stops a jog motion at once, decelerating as set for the axis,
// and drops queued jog motions.
func (c *Conn) CancelJog() error {
	return c.write([]byte{realtimeJogCancel})
}

// Unlock leaves the alarm state: a soft reset first, which GRBL needs after
// a hard limit was hit, then $X.
func (c *Conn) Unlock() error {
	if err := c.Reset(); err != nil {
		return err
	}
	_, err := c.Command("$X", 2*time.Second)
	return err
}

// Apply writes the settings that differ from those on the controller and
// returns how many it wrote.
func (c *Conn) Apply(settings map[int]string) (int, error) {
	current, err := c.Settings()
	if err != nil {
		return 0, err
	}
	numbers := make([]int, 0, len(settings))
	for n := range settings {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	written := 0
	for _, n := range numbers {
		if sameValue(current[n], settings[n]) {
			continue
		}
		if _, err := c.Command(fmt.Sprintf("$%d=%s", n, settings[n]), 2*time.Second); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

func sameValue(a, b string) bool {
	x, errX := strconv.ParseFloat(a, 64)
	y, errY := strconv.ParseFloat(b, 64)
	if errX != nil || errY != nil {
		return a == b
	}
	return x == y
}

func decimal(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

// Reset sends a soft reset (Ctrl-X) and waits for GRBL to greet again. It
// stops any motion; GRBL keeps its settings but forgets the position.
func (c *Conn) Reset() error {
	c.command.Lock()
	defer c.command.Unlock()
	if err := c.write([]byte{0x18}); err != nil {
		return err
	}
	if !c.awaitWelcome(3 * time.Second) {
		return ErrTimeout
	}
	return nil
}

// Home runs the homing cycle ($H) and returns when it has ended. Each axis
// moves to its limit switch and back by the pull-off distance; that point
// becomes the machine's 0. A failed or aborted cycle ends in an
// *AlarmError.
func (c *Conn) Home() error {
	_, err := c.Command("$H", 5*time.Minute)
	return err
}

// Abort stops everything at once with a soft reset (Ctrl-X), also a
// running homing cycle. GRBL then needs Unlock.
func (c *Conn) Abort() error {
	return c.write([]byte{0x18})
}
