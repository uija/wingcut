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

// LimitInputs names the RAMPS endstop connectors an axis can read, in the
// numbering of the WingCut firmware ($40+); 0 is none.
var LimitInputs = []string{"none", "X-min", "X-max", "Y-min", "Y-max", "Z-min", "Z-max", "D42", "D40"}

// Axis holds the settings of one axis.
type Axis struct {
	// Travel is the usable length in mm.
	Travel float64 `json:"travel"`
	// StepsPerMM is what the motor needs for one mm of travel.
	StepsPerMM float64 `json:"steps_per_mm"`
	// Invert reverses the direction of travel.
	Invert bool `json:"invert"`
	// LimitInput is the endstop connector of the axis' limit switch, an
	// index into LimitInputs; 0 means the axis has none.
	LimitInput int `json:"limit_input"`
	// NormallyClosed means the limit switch opens when pressed.
	NormallyClosed bool `json:"normally_closed"`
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

	id string // file name without extension, fixed when first saved
}

// ID identifies the profile in the store. It stays the same when the
// profile is renamed. Empty until the profile is saved.
func (p *Profile) ID() string {
	return p.id
}

// defaultLimitInputs are the connectors the WingCut firmware assumes: the
// left tower's switches on X-min/X-max, the right tower's on Z-min/Z-max.
var defaultLimitInputs = [4]int{1, 2, 5, 6}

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
		p.Axes[i].LimitInput = defaultLimitInputs[i]
	}
	return p
}

// MotionSettings are the GRBL settings the profile defines for moving the
// axes: steps/mm ($100+), max rate ($110+), acceleration ($120+), travel
// ($130+), the direction invert mask ($3), soft limits off ($20), motors
// kept powered ($1) and the limit switches (see LimitSettings).
func (p *Profile) MotionSettings() map[int]string {
	settings := p.LimitSettings()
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
	return settings
}

// LimitSettings are the limit switch settings of the WingCut firmware: the
// connector per axis ($40+), the normally closed axes ($44), the global
// inversion off ($5) and hard limits ($21), on as soon as one axis has a
// switch.
func (p *Profile) LimitSettings() map[int]string {
	settings := map[int]string{5: "0", 21: "0"}
	closed := 0
	for i, a := range p.Axes {
		settings[40+i] = strconv.Itoa(a.LimitInput)
		if a.NormallyClosed {
			closed |= 1 << i
		}
		if a.LimitInput != 0 {
			settings[21] = "1"
		}
	}
	settings[44] = strconv.Itoa(closed)
	return settings
}

// number formats like GRBL reports settings, with three decimals.
func number(v float64) string {
	return fmt.Sprintf("%.3f", v)
}
