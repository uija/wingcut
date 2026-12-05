package grbl

import (
	"fmt"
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

// Status asks for a status report and returns the machine state, e.g.
// "Idle", "Jog", "Run", "Hold:0" or "Alarm".
func (c *Conn) Status(timeout time.Duration) (string, error) {
	select {
	case <-c.reports: // drop an old report
	default:
	}
	if err := c.write([]byte{realtimeStatus}); err != nil {
		return "", err
	}
	select {
	case report := <-c.reports:
		state, _, _ := strings.Cut(strings.Trim(report, "<>"), "|")
		return state, nil
	case <-c.gone:
		return "", ErrClosed
	case <-time.After(timeout):
		return "", ErrTimeout
	}
}

// Jog moves the axis (0–3, in firmware.Axes order) by distance mm at feed
// mm/min. It returns when GRBL has accepted the motion, not when it ends.
func (c *Conn) Jog(axis int, distance, feed float64) error {
	if axis < 0 || axis >= len(firmware.Axes) {
		return fmt.Errorf("no axis %d", axis)
	}
	command := fmt.Sprintf("$J=G91 G21 %c%s F%s", firmware.Axes[axis], decimal(distance), decimal(feed))
	_, err := c.Command(command, 2*time.Second)
	return err
}

// CancelJog stops a jog motion at once, decelerating as set for the axis,
// and drops queued jog motions.
func (c *Conn) CancelJog() error {
	return c.write([]byte{realtimeJogCancel})
}

// Unlock leaves the alarm state ($X).
func (c *Conn) Unlock() error {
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
