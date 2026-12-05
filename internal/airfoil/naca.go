package airfoil

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Limits of the NACA 4-digit parameters.
const (
	NACAMaxCamber       = 9
	NACAMaxCamberPos    = 9
	NACAMinThickness    = 1
	NACAMaxThickness    = 40
	NACADefaultPoints   = 80
	nacaTrailingEdgeEnd = -0.1015 // standard coefficient, slightly open trailing edge
)

// NACA4 describes a NACA 4-digit airfoil such as 2412: camber 2 % of the
// chord at 40 % of the chord, thickness 12 % of the chord.
type NACA4 struct {
	Camber    int // maximum camber in % of the chord (first digit)
	CamberPos int // position of maximum camber in tenths of the chord (second digit)
	Thickness int // maximum thickness in % of the chord (last two digits)
}

// ParseNACA4 reads codes like "2412", "NACA 2412" or "naca0012".
func ParseNACA4(code string) (NACA4, error) {
	digits := strings.TrimSpace(strings.ToUpper(code))
	digits = strings.TrimSpace(strings.TrimPrefix(digits, "NACA"))
	if len(digits) != 4 {
		return NACA4{}, &ParseError{Message: msg("a NACA 4-digit code has exactly four digits")}
	}
	value, err := strconv.Atoi(digits)
	if err != nil || value < 0 {
		return NACA4{}, &ParseError{Message: msg("a NACA 4-digit code has exactly four digits")}
	}
	n := NACA4{Camber: value / 1000, CamberPos: value / 100 % 10, Thickness: value % 100}
	return n, n.Validate()
}

// Validate checks the parameter ranges.
func (n NACA4) Validate() error {
	switch {
	case n.Camber < 0 || n.Camber > NACAMaxCamber:
		return &ParseError{Message: msg("the camber must be between 0 and %d", NACAMaxCamber)}
	case n.CamberPos < 0 || n.CamberPos > NACAMaxCamberPos:
		return &ParseError{Message: msg("the camber position must be between 0 and %d", NACAMaxCamberPos)}
	case n.Camber > 0 && n.CamberPos == 0:
		return &ParseError{Message: msg("a cambered airfoil needs a camber position of at least 1")}
	case n.Thickness < NACAMinThickness || n.Thickness > NACAMaxThickness:
		return &ParseError{Message: msg("the thickness must be between %d and %d", NACAMinThickness, NACAMaxThickness)}
	}
	return nil
}

// Code returns the four digits, for example "2412".
func (n NACA4) Code() string {
	return fmt.Sprintf("%d%d%02d", n.Camber, n.CamberPos, n.Thickness)
}

// Name returns the display name, for example "NACA 2412".
func (n NACA4) Name() string {
	return "NACA " + n.Code()
}

// Airfoil computes the contour with pointsPerSide points on each surface,
// spaced densely at leading and trailing edge.
func (n NACA4) Airfoil(pointsPerSide int) (*Airfoil, error) {
	if err := n.Validate(); err != nil {
		return nil, err
	}
	pointsPerSide = max(pointsPerSide, MinPoints)
	m := float64(n.Camber) / 100
	p := float64(n.CamberPos) / 10
	t := float64(n.Thickness) / 100

	upper := make([]Point, pointsPerSide+1)
	lower := make([]Point, pointsPerSide+1)
	for i := 0; i <= pointsPerSide; i++ {
		// Cosine spacing.
		x := (1 - math.Cos(math.Pi*float64(i)/float64(pointsPerSide))) / 2
		yt := 5 * t * (0.2969*math.Sqrt(x) - 0.1260*x - 0.3516*x*x + 0.2843*x*x*x + nacaTrailingEdgeEnd*x*x*x*x)
		yc, slope := camberLine(m, p, x)
		theta := math.Atan(slope)
		upper[i] = Point{x - yt*math.Sin(theta), yc + yt*math.Cos(theta)}
		lower[i] = Point{x + yt*math.Sin(theta), yc - yt*math.Cos(theta)}
	}

	points := make([]Point, 0, 2*pointsPerSide+1)
	for i := pointsPerSide; i >= 0; i-- {
		points = append(points, upper[i])
	}
	points = append(points, lower[1:]...)
	return &Airfoil{Name: n.Name(), Points: points}, nil
}

func camberLine(m, p, x float64) (y, slope float64) {
	if m == 0 || p == 0 {
		return 0, 0
	}
	if x < p {
		return m / (p * p) * (2*p*x - x*x), 2 * m / (p * p) * (p - x)
	}
	return m / ((1 - p) * (1 - p)) * ((1 - 2*p) + 2*p*x - x*x), 2 * m / ((1 - p) * (1 - p)) * (p - x)
}
