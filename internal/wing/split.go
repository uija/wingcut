package wing

import (
	"errors"
	"slices"
	"sort"
)

// ErrSplitPosition is returned when the split position is not inside the
// section.
var ErrSplitPosition = errors.New("the split position must be inside the section")

// Split divides section i at the distance at (mm along the span from the
// section's start) into two sections that together keep the geometry:
// chord, sweep, twist and airfoil change linearly as the wire cuts them.
// Glued ribs stay at the ends of the original section.
// The new rib between both is a blend if the section's ribs use different
// airfoils. Joiners stay in the first part only, since a straight rod
// cannot restart in the second; it reports how many were not copied.
func (w *Wing) Split(i int, at float64, src AirfoilSource) (droppedJoiners int, err error) {
	if i < 0 || i >= len(w.Sections) {
		return 0, ErrSplitPosition
	}
	s := w.Sections[i]
	if at <= s.InnerRib || at >= s.Span-s.OuterRib {
		return 0, ErrSplitPosition
	}
	f := at / s.Span
	middle, err := splitRib(w.Start(i), s.End, f, src)
	if err != nil {
		return 0, err
	}

	first, second := s, s
	first.Span, second.Span = at, s.Span-at
	first.End = middle
	// The glued ribs stay at the outer ends of the original section.
	first.OuterRib, second.InnerRib = 0, 0
	first.Sweep, second.Sweep = s.Sweep*f, s.Sweep*(1-f)
	first.Twist, second.Twist = s.Twist*f, s.Twist*(1-f)
	first.Cutouts = slices.Clone(s.Cutouts)
	second.Cutouts = nil
	for _, c := range s.Cutouts {
		if c.Joiner && c.placement() == Center {
			droppedJoiners++
			continue
		}
		second.Cutouts = append(second.Cutouts, c)
	}
	w.Sections = slices.Insert(slices.Delete(w.Sections, i, i+1), i, first, second)
	return droppedJoiners, nil
}

// splitRib returns the rib at fraction f between start and end.
func splitRib(start, end Rib, f float64, src AirfoilSource) (Rib, error) {
	chord := start.Chord + f*(end.Chord-start.Chord)
	// The cut surface is linear in mm, so in the normalized airfoil the end
	// rib's share is weighted with its chord.
	weight := f * end.Chord / chord

	var parts []MixPart
	add := func(p MixPart) {
		for k := range parts {
			if parts[k].Airfoil == p.Airfoil && parts[k].Thickness == p.Thickness {
				parts[k].Weight += p.Weight
				return
			}
		}
		parts = append(parts, p)
	}
	for _, p := range mixParts(start) {
		p.Weight *= 1 - weight
		add(p)
	}
	for _, p := range mixParts(end) {
		p.Weight *= weight
		add(p)
	}

	rib := Rib{Chord: chord}
	if len(parts) == 1 {
		rib.Airfoil, rib.Thickness = parts[0].Airfoil, parts[0].Thickness
		return rib, nil
	}
	if sameAirfoil(parts) {
		// Blending one airfoil at different thicknesses is that airfoil at
		// the blended thickness, since thickness scales around the camber.
		thickness := 0.0
		for _, p := range parts {
			t := p.Thickness
			if t == 0 {
				a, err := src.Load(p.Airfoil)
				if err != nil {
					return Rib{}, err
				}
				own, _ := a.Thickness()
				t = own * 100
			}
			thickness += p.Weight * t
		}
		rib.Airfoil, rib.Thickness = parts[0].Airfoil, thickness
		return rib, nil
	}
	sort.SliceStable(parts, func(a, b int) bool { return parts[a].Weight > parts[b].Weight })
	rib.Airfoil, rib.Mix = parts[0].Airfoil, parts
	return rib, nil
}

func mixParts(r Rib) []MixPart {
	if r.Mixed() {
		return slices.Clone(r.Mix)
	}
	return []MixPart{{Airfoil: r.Airfoil, Thickness: r.Thickness, Weight: 1}}
}

func sameAirfoil(parts []MixPart) bool {
	for _, p := range parts {
		if p.Airfoil != parts[0].Airfoil {
			return false
		}
	}
	return true
}
