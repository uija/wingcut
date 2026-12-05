// Package wing models a lifting surface (wing, horizontal or vertical
// stabilizer) as a chain of sections and computes the rib geometry.
//
// Units are millimeters and degrees. Rib coordinates have x along the chord
// from the root leading edge backwards and y upwards.
package wing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// FileExtension is the extension of saved wing files.
const FileExtension = ".wingcut"

// fileVersion is increased whenever the file format changes incompatibly.
const fileVersion = 1

// Wing is a surface made of sections. The first section starts at Root;
// every following section starts where the previous one ends.
type Wing struct {
	Name string `json:"name"`
	// Mirrored surfaces (wings, horizontal stabilizers) have a left and a
	// right half. A vertical stabilizer is not mirrored.
	Mirrored bool      `json:"mirrored"`
	Root     Rib       `json:"root"`
	Sections []Section `json:"sections"`
}

// Rib describes the airfoil at one end of a section.
type Rib struct {
	Airfoil string  `json:"airfoil"` // name in the airfoil library
	Chord   float64 `json:"chord"`   // mm
	// Thickness is the maximum thickness in % of the chord. Zero keeps the
	// airfoil's own thickness.
	Thickness float64 `json:"thickness"`
	// Mix, if set, replaces Airfoil and Thickness: the rib is a blend of
	// airfoils, as created by splitting a section between two different
	// airfoils.
	Mix []MixPart `json:"mix,omitempty"`
}

// MixPart is one airfoil of a blended rib.
type MixPart struct {
	Airfoil   string  `json:"airfoil"`
	Thickness float64 `json:"thickness"` // as Rib.Thickness
	Weight    float64 `json:"weight"`    // share of the blend, 0 … 1
}

// Mixed reports whether the rib is a blend of airfoils.
func (r Rib) Mixed() bool {
	return len(r.Mix) > 0
}

// AirfoilLabel names the rib's airfoil, e.g. "Clark Y" or
// "60 % Clark Y / 40 % NACA 2412".
func (r Rib) AirfoilLabel() string {
	if !r.Mixed() {
		return r.Airfoil
	}
	parts := make([]string, len(r.Mix))
	for i, p := range r.Mix {
		parts[i] = fmt.Sprintf("%s %% %s", strconv.FormatFloat(math.Round(p.Weight*1000)/10, 'f', -1, 64), p.Airfoil)
	}
	return strings.Join(parts, " / ")
}

// Section is one straight panel of the surface.
type Section struct {
	// Span is the length of the section measured along the surface, which
	// equals the width of the foam block.
	Span float64 `json:"span"`
	End  Rib     `json:"end"`
	// Sweep moves the leading edge at the end backwards, relative to the
	// leading edge at the start (mm).
	Sweep float64 `json:"sweep"`
	// Twist is the angle of the end rib relative to the start rib in
	// degrees. Positive values turn the nose up, washout is negative.
	Twist float64 `json:"twist"`
	// TwistPivot is the point the rib turns around, in % of the chord.
	TwistPivot float64 `json:"twist_pivot"`
	// Dihedral is the angle of the section against the horizontal in
	// degrees, absolute rather than relative to the previous section.
	Dihedral float64  `json:"dihedral"`
	Cutouts  []Cutout `json:"cutouts"`
	// InnerRib and OuterRib are the thicknesses (mm) of ribs glued to the
	// start and the end of the section. The surface stays the same; the
	// foam core gets shorter by them.
	InnerRib float64 `json:"inner_rib,omitempty"`
	OuterRib float64 `json:"outer_rib,omitempty"`
	// Sheeting is the thickness (mm) of the skin glued onto the core, e.g.
	// balsa or obeche; the core is cut smaller by it.
	Sheeting float64 `json:"sheeting,omitempty"`
	// NoseStrip and TailStrip are the depths (mm) of leading and trailing
	// edge strips; the core ends straight before them.
	NoseStrip float64 `json:"nose_strip,omitempty"`
	TailStrip float64 `json:"tail_strip,omitempty"`
}

// Skin returns what covers the section's core.
func (s Section) Skin() Skin {
	return Skin{Sheeting: s.Sheeting, NoseStrip: s.NoseStrip, TailStrip: s.TailStrip}
}

// New returns a wing with one section as a starting point.
func New() *Wing {
	return &Wing{
		Name:     "Wing",
		Mirrored: true,
		Root:     Rib{Airfoil: "Clark Y", Chord: 200},
		Sections: []Section{{
			Span:       500,
			End:        Rib{Airfoil: "Clark Y", Chord: 160},
			Sweep:      20,
			TwistPivot: 25,
		}},
	}
}

// Start returns the rib at the start of section i.
func (w *Wing) Start(i int) Rib {
	if i == 0 {
		return w.Root
	}
	return w.Sections[i-1].End
}

// Validate checks the values the geometry depends on.
func (w *Wing) Validate() error {
	var errs []error
	check := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(w.Sections) == 0 {
		check(&Error{Message: msg("the surface needs at least one section")})
	}
	check(validateRib(w.Root, -1, true))
	for i, s := range w.Sections {
		if s.Span <= 0 {
			check(&Error{Section: i, Message: msg("the span must be greater than 0")})
		}
		if s.TwistPivot < 0 || s.TwistPivot > 100 {
			check(&Error{Section: i, Message: msg("the twist pivot must be between 0 and 100 %%")})
		}
		if s.Dihedral <= -90 || s.Dihedral >= 90 {
			check(&Error{Section: i, Message: msg("the dihedral must be between -90° and 90°")})
		}
		if s.InnerRib < 0 || s.OuterRib < 0 {
			check(&Error{Section: i, Message: msg("rib thicknesses must not be negative")})
		} else if s.Span > 0 && s.InnerRib+s.OuterRib >= s.Span {
			check(&Error{Section: i, Message: msg("the ribs leave no room for the core")})
		}
		if s.Sheeting < 0 || s.NoseStrip < 0 || s.TailStrip < 0 {
			check(&Error{Section: i, Message: msg("sheeting and strips must not be negative")})
		} else if chord := min(w.Start(i).Chord, s.End.Chord); chord > 0 && s.NoseStrip+s.TailStrip >= chord {
			check(&Error{Section: i, Message: msg("the edge strips leave no room for the core")})
		}
		check(validateRib(s.End, i, false))
		for j, c := range s.Cutouts {
			check(c.validate(i, j))
		}
	}
	return errors.Join(errs...)
}

func validateRib(r Rib, section int, start bool) error {
	fail := func(atStart, atEnd Message) error {
		if start {
			return &Error{Section: section, Message: atStart}
		}
		return &Error{Section: section, Message: atEnd}
	}
	if r.Mixed() {
		sum := 0.0
		for _, p := range r.Mix {
			if p.Airfoil == "" || p.Weight <= 0 || p.Thickness < 0 || p.Thickness > 50 {
				return fail(msg("the airfoil blend at the start is invalid"), msg("the airfoil blend at the end is invalid"))
			}
			sum += p.Weight
		}
		if math.Abs(sum-1) > 1e-6 {
			return fail(msg("the airfoil blend at the start is invalid"), msg("the airfoil blend at the end is invalid"))
		}
	}
	switch {
	case r.Airfoil == "" && !r.Mixed():
		return fail(msg("no airfoil selected at the start"), msg("no airfoil selected at the end"))
	case r.Chord <= 0:
		return fail(msg("the chord at the start must be greater than 0"), msg("the chord at the end must be greater than 0"))
	case r.Thickness < 0 || r.Thickness > 50:
		return fail(msg("the thickness at the start must be between 0 and 50 %%"), msg("the thickness at the end must be between 0 and 50 %%"))
	}
	return nil
}

// Message is an English text with format arguments, kept apart so the UI can
// translate the format before filling in the arguments.
type Message struct {
	Format string
	Args   []any
}

func (m Message) String() string {
	return fmt.Sprintf(m.Format, m.Args...)
}

func msg(format string, args ...any) Message {
	return Message{Format: format, Args: args}
}

// Error is a validation error. Section is -1 for the root rib or the whole
// surface.
type Error struct {
	Section int
	Message Message
}

func (e *Error) Error() string {
	if e.Section >= 0 {
		return fmt.Sprintf("section %d: %s", e.Section+1, e.Message)
	}
	return e.Message.String()
}

type file struct {
	Version int   `json:"version"`
	Wing    *Wing `json:"wing"`
}

// Write stores the wing as JSON.
func (w *Wing) Write(out io.Writer) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(file{Version: fileVersion, Wing: w})
}

// Read loads a wing written by Write.
func Read(in io.Reader) (*Wing, error) {
	var f file
	if err := json.NewDecoder(in).Decode(&f); err != nil {
		return nil, err
	}
	if f.Version != fileVersion {
		return nil, fmt.Errorf("unsupported file version %d", f.Version)
	}
	if f.Wing == nil {
		return nil, errors.New("the file contains no surface")
	}
	return f.Wing, nil
}

// Save writes the wing to path.
func (w *Wing) Save(path string) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := w.Write(out); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Load reads a wing from path.
func Load(path string) (*Wing, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	return Read(in)
}
