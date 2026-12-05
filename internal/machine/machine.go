// Package machine holds the machine profiles: the dimensions and drive
// settings of a hot wire foam cutter, one file per profile.
package machine

import (
	"fmt"
	"strconv"
)

// AxisNames are the axes in GRBL order: X/Y on the left tower
// (horizontal/vertical), U/V on the right one.
const AxisNames = "XYUV"

// Axis holds the settings of one axis.
type Axis struct {
	// Travel is the usable length in mm.
	Travel float64 `json:"travel"`
	// StepsPerMM is what the motor needs for one mm of travel.
	StepsPerMM float64 `json:"steps_per_mm"`
	// Invert reverses the direction of travel.
	Invert bool `json:"invert"`
	// LimitSwitch tells whether the axis has a limit switch.
	LimitSwitch bool `json:"limit_switch"`
	// MaxRate is the highest speed in mm/min.
	MaxRate float64 `json:"max_rate"`
	// Acceleration is in mm/s².
	Acceleration float64 `json:"acceleration"`
}

// Wire tells how the hot wire is switched.
type Wire string

const (
	// WireManual means the user switches the power supply when asked.
	WireManual Wire = "manual"
	// WireSwitched means the software switches it on and off.
	WireSwitched Wire = "switched"
	// WirePWM means the software also sets the power.
	WirePWM Wire = "pwm"
)

// Wires lists the wire controls in the order they are offered.
var Wires = []Wire{WireManual, WireSwitched, WirePWM}

// Profile describes one machine.
type Profile struct {
	Name string  `json:"name"`
	Axes [4]Axis `json:"axes"`
	// PortalDistance is the distance between the towers in mm.
	PortalDistance float64 `json:"portal_distance"`
	Wire           Wire    `json:"wire"`
	// HeatUp is the time in s the wire needs after switching on by hand.
	HeatUp float64 `json:"heat_up"`
	// LimitsNormallyClosed means the limit switches open when pressed. GRBL
	// inverts all limit inputs together ($5).
	LimitsNormallyClosed bool `json:"limits_normally_closed"`

	id string // file name without extension, fixed when first saved
}

// ID identifies the profile in the store. It stays the same when the
// profile is renamed. Empty until the profile is saved.
func (p *Profile) ID() string {
	return p.id
}

// New returns a profile with starting values: GT2 belt on a 20 tooth
// pulley, 200 step motors at 1/16 microstepping.
func New(name string) *Profile {
	axis := Axis{StepsPerMM: 80, MaxRate: 1000, Acceleration: 50}
	p := &Profile{Name: name, PortalDistance: 1000, Wire: WireManual, HeatUp: 10}
	for i := range p.Axes {
		p.Axes[i] = axis
		p.Axes[i].Travel = 500
		if i%2 == 1 { // vertical
			p.Axes[i].Travel = 300
		}
	}
	return p
}

// MotionSettings are the GRBL settings the profile defines for moving the
// axes: steps/mm ($100+), max rate ($110+), acceleration ($120+), travel
// ($130+), the direction invert mask ($3), soft limits off ($20),
// motors kept powered ($1) and hard limits ($21).
func (p *Profile) MotionSettings() map[int]string {
	settings := map[int]string{}
	invert := 0
	for i, a := range p.Axes {
		settings[100+i] = number(a.StepsPerMM)
		settings[110+i] = number(a.MaxRate)
		settings[120+i] = number(a.Acceleration)
		settings[130+i] = number(a.Travel)
		if a.Invert {
			invert |= 1 << i
		}
	}
	settings[3] = strconv.Itoa(invert)
	// Soft limits ($20) need a homed machine: without homing GRBL takes the
	// position at power-on as 0 and refuses moves in one direction (error
	// 15). They stay off until homing is set up.
	settings[20] = "0"
	// Keep the motors powered after a move ($1=255): the wire must hold its
	// position, and GRBL would otherwise switch the drivers off after 25 ms.
	settings[1] = "255"
	// Hard limits ($21) stop the machine at a limit switch; on as soon as
	// one axis has one.
	settings[5] = LimitInvert(p.LimitsNormallyClosed)
	settings[21] = "0"
	for _, a := range p.Axes {
		if a.LimitSwitch {
			settings[21] = "1"
		}
	}
	return settings
}

// number formats like GRBL reports settings, with three decimals.
func number(v float64) string {
	return fmt.Sprintf("%.3f", v)
}

// LimitInvert is the value of $5 for normally closed switches or not.
func LimitInvert(normallyClosed bool) string {
	if normallyClosed {
		return "1"
	}
	return "0"
}
