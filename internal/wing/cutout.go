package wing

// Shape is the cross section of a cutout.
type Shape string

const (
	Round       Shape = "round"
	Rectangular Shape = "rectangular"
)

// Placement tells where a cutout sits in the airfoil.
type Placement string

const (
	Center    Placement = "center"     // inside the airfoil, e.g. a joiner
	Top       Placement = "top"        // channel at the upper surface, e.g. a spar cap
	Bottom    Placement = "bottom"     // channel at the lower surface
	TopBottom Placement = "top_bottom" // channels at both surfaces
)

// Unit of the chordwise position.
type Unit string

const (
	Percent    Unit = "percent"
	Millimeter Unit = "mm"
)

// Cutout is a hole or channel running through a section, e.g. for a spar
// or a joiner.
type Cutout struct {
	Shape Shape `json:"shape"`
	// Position of the cutout's center, measured from the leading edge
	// (nose) of the start rib.
	Position     float64 `json:"position"`
	PositionUnit Unit    `json:"position_unit"`
	Diameter     float64 `json:"diameter,omitempty"` // round
	Width        float64 `json:"width,omitempty"`    // rectangular, along the chord
	Height       float64 `json:"height,omitempty"`   // rectangular
	// Placement is always Center for round cutouts.
	Placement Placement `json:"placement"`
	// Offset moves a centered cutout up (positive) or down, in mm.
	Offset float64 `json:"offset,omitempty"`
	// Joiner marks a centered cutout for a straight joiner rod. The rod
	// stays straight while the section is tilted by its dihedral, so the
	// cutout moves relative to the ribs.
	Joiner bool `json:"joiner,omitempty"`
	// EntryFromTop selects whether the wire enters a centered cutout from
	// the upper or the lower surface.
	EntryFromTop bool `json:"entry_from_top,omitempty"`
}

func (c Cutout) placement() Placement {
	if c.Shape == Round {
		return Center
	}
	return c.Placement
}

func (c Cutout) validate(section, index int) error {
	fail := func(m Message) error {
		return &Error{Section: section, Message: msg("cutout %d: %s", index+1, m)}
	}
	switch c.Shape {
	case Round:
		if c.Diameter <= 0 {
			return fail(msg("the diameter must be greater than 0"))
		}
	case Rectangular:
		if c.Width <= 0 || c.Height <= 0 {
			return fail(msg("width and height must be greater than 0"))
		}
		switch c.Placement {
		case Center, Top, Bottom, TopBottom:
		default:
			return fail(msg("unknown placement %q", c.Placement))
		}
	default:
		return fail(msg("unknown shape %q", c.Shape))
	}
	switch c.PositionUnit {
	case Percent:
		if c.Position < 0 || c.Position > 100 {
			return fail(msg("the position must be between 0 and 100 %%"))
		}
	case Millimeter:
		if c.Position < 0 {
			return fail(msg("the position must not be negative"))
		}
	default:
		return fail(msg("unknown unit %q", c.PositionUnit))
	}
	return nil
}
