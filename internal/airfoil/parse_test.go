package airfoil

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

// symmetric returns a symmetric 12 % airfoil in Selig order with n points
// per surface, scaled by chord.
func symmetric(n int, chord float64) []Point {
	thickness := func(x float64) float64 {
		return 5 * 0.12 * (0.2969*math.Sqrt(x) - 0.1260*x - 0.3516*x*x + 0.2843*x*x*x - 0.1036*x*x*x*x)
	}
	var points []Point
	for i := n; i >= 0; i-- {
		x := float64(i) / float64(n)
		points = append(points, Point{x * chord, thickness(x) * chord})
	}
	for i := 1; i <= n; i++ {
		x := float64(i) / float64(n)
		points = append(points, Point{x * chord, -thickness(x) * chord})
	}
	return points
}

func selig(name string, points []Point) string {
	var b strings.Builder
	if name != "" {
		fmt.Fprintln(&b, name)
	}
	for _, p := range points {
		fmt.Fprintf(&b, "  %.6f  %.6f\n", p.X, p.Y)
	}
	return b.String()
}

func mustParse(t *testing.T, text string) *Result {
	t.Helper()
	result, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func parseError(t *testing.T, text string) *ParseError {
	t.Helper()
	_, err := Parse(strings.NewReader(text))
	var parseErr *ParseError
	if !errors.As(err, &parseErr) {
		t.Fatalf("expected ParseError, got %v", err)
	}
	return parseErr
}

func TestParseSelig(t *testing.T) {
	result := mustParse(t, selig("TEST 0012", symmetric(30, 1)))
	if result.Format != FormatSelig {
		t.Fatalf("format %v", result.Format)
	}
	if result.Airfoil.Name != "TEST 0012" {
		t.Fatalf("name %q", result.Airfoil.Name)
	}
	if len(result.Airfoil.Points) != 61 {
		t.Fatalf("%d points", len(result.Airfoil.Points))
	}
	if len(result.Notes) != 0 {
		t.Fatalf("unexpected notes %v", result.Notes)
	}
	thickness, position := result.Airfoil.Thickness()
	if math.Abs(thickness-0.12) > 0.002 || math.Abs(position-0.3) > 0.03 {
		t.Fatalf("thickness %.4f at %.2f", thickness, position)
	}
}

func TestParseLednicer(t *testing.T) {
	points := symmetric(20, 1)
	upper := points[:21]
	lower := points[20:]
	var b strings.Builder
	fmt.Fprintln(&b, "LEDNICER TEST")
	fmt.Fprintln(&b, "21. 21.")
	fmt.Fprintln(&b)
	for i := len(upper) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, " %.6f %.6f\n", upper[i].X, upper[i].Y)
	}
	fmt.Fprintln(&b)
	for _, p := range lower {
		fmt.Fprintf(&b, " %.6f %.6f\n", p.X, p.Y)
	}
	result := mustParse(t, b.String())
	if result.Format != FormatLednicer {
		t.Fatalf("format %v", result.Format)
	}
	// The leading edge appears in both blocks and is merged.
	if len(result.Airfoil.Points) != 41 {
		t.Fatalf("%d points", len(result.Airfoil.Points))
	}
	if len(result.Notes) != 1 {
		t.Fatalf("notes %v", result.Notes)
	}
	if result.Airfoil.Points[1].Y <= 0 {
		t.Fatalf("contour does not start on the upper surface: %v ... %v", result.Airfoil.Points[:3], result.Airfoil.Points[len(result.Airfoil.Points)-3:])
	}
}

func TestLednicerCountMismatch(t *testing.T) {
	err := parseError(t, "X\n5. 5.\n0 0\n0.5 0.1\n1 0\n")
	if !strings.Contains(err.Error(), "announces") {
		t.Fatal(err)
	}
}

func TestParseWithoutNameAndCommas(t *testing.T) {
	text := strings.ReplaceAll(selig("", symmetric(15, 1)), "  ", ",")
	result := mustParse(t, strings.ReplaceAll(text, "\n,", "\n"))
	if result.Airfoil.Name != "" {
		t.Fatalf("name %q", result.Airfoil.Name)
	}
}

func TestReversedOrderIsCorrected(t *testing.T) {
	points := symmetric(15, 1)
	for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
		points[i], points[j] = points[j], points[i]
	}
	// Make it cambered so upper and lower differ.
	for i := range points {
		points[i].Y += 0.02 * math.Sin(math.Pi*points[i].X)
	}
	result := mustParse(t, selig("R", points))
	if len(result.Notes) != 1 {
		t.Fatalf("notes %v", result.Notes)
	}
	if result.Airfoil.Points[0].Y < result.Airfoil.Points[len(result.Airfoil.Points)-1].Y {
		t.Fatal("contour does not start on the upper surface")
	}
}

func TestScaledCoordinatesAreNormalized(t *testing.T) {
	result := mustParse(t, selig("MM", symmetric(15, 250)))
	if len(result.Notes) != 1 {
		t.Fatalf("notes %v", result.Notes)
	}
	for _, p := range result.Airfoil.Points {
		if p.X < -1e-9 || p.X > 1+1e-9 {
			t.Fatalf("point %v outside chord", p)
		}
	}
}

func TestInvalidLine(t *testing.T) {
	text := selig("BAD", symmetric(15, 1))
	text = strings.Replace(text, "\n", "\nhello world\n", 3)
	err := parseError(t, text)
	if err.Line != 2 {
		t.Fatalf("line %d: %v", err.Line, err)
	}
}

func TestTooFewPoints(t *testing.T) {
	err := parseError(t, "FEW\n1 0\n0 0\n1 0\n")
	if !strings.Contains(err.Error(), "at least") {
		t.Fatal(err)
	}
}

func TestNoCoordinates(t *testing.T) {
	parseError(t, "ONLY A NAME\n")
}

func TestBrokenOrder(t *testing.T) {
	points := symmetric(15, 1)
	points[3], points[4] = points[4], points[3]
	err := parseError(t, selig("ORDER", points))
	if !strings.Contains(err.Error(), "order") {
		t.Fatal(err)
	}
}

func TestCrossingSurfaces(t *testing.T) {
	points := symmetric(15, 1)
	for i := range points {
		if points[i].X > 0.5 {
			points[i].Y = -points[i].Y
		}
	}
	err := parseError(t, selig("CROSS", points))
	if !strings.Contains(err.Error(), "cross") {
		t.Fatal(err)
	}
}

func TestOpenTrailingEdge(t *testing.T) {
	points := symmetric(15, 1)
	points[0].Y = 0.002
	points[len(points)-1].Y = -0.002
	result := mustParse(t, selig("OPEN", points))
	if gap := result.Airfoil.TrailingEdgeGap(); math.Abs(gap-0.004) > 1e-6 {
		t.Fatalf("gap %f", gap)
	}
}

func TestWriteSeligRoundTrip(t *testing.T) {
	original := mustParse(t, selig("ROUND", symmetric(20, 1))).Airfoil
	var buf bytes.Buffer
	if err := original.WriteSelig(&buf); err != nil {
		t.Fatal(err)
	}
	again := mustParse(t, buf.String()).Airfoil
	if again.Name != original.Name || len(again.Points) != len(original.Points) {
		t.Fatalf("round trip changed airfoil: %q %d", again.Name, len(again.Points))
	}
}

func TestMessageTranslationParts(t *testing.T) {
	err := parseError(t, "FEW\n1 0\n0 0\n1 0\n")
	if !strings.Contains(err.Message.Format, "%d") || len(err.Message.Args) != 2 {
		t.Fatalf("message %+v", err.Message)
	}
}
