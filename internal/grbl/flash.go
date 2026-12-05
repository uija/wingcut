package grbl

import (
	"time"

	"github.com/uija/wingcut/internal/firmware"
	"go.bug.st/serial"
)

// Flash writes the WingCut firmware onto the board at the serial port name.
// The port must not be open elsewhere. progress gets the share done, 0 to 1.
func Flash(name string, progress func(float64)) error {
	image, err := firmware.Image()
	if err != nil {
		return err
	}
	port, err := serial.Open(name, &serial.Mode{BaudRate: BaudRate})
	if err != nil {
		return err
	}
	defer port.Close()
	// Pulse DTR/RTS to reset the board into its bootloader, as avrdude does.
	for _, step := range []struct {
		on    bool
		pause time.Duration
	}{{false, 250 * time.Millisecond}, {true, 50 * time.Millisecond}} {
		if err := port.SetDTR(step.on); err != nil {
			return err
		}
		if err := port.SetRTS(step.on); err != nil {
			return err
		}
		time.Sleep(step.pause)
	}
	if err := port.ResetInputBuffer(); err != nil {
		return err
	}
	return firmware.NewProgrammer(port).Flash(image, progress)
}
