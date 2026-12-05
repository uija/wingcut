package airfoil

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// MinPoints is the smallest number of contour points accepted.
const MinPoints = 10

// Format identifies the layout of a .dat file.
type Format int

const (
	FormatSelig Format = iota
	FormatLednicer
)

func (f Format) String() string {
	if f == FormatLednicer {
		return "Lednicer"
	}
	return "Selig"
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

// ParseError describes why a file is not a usable airfoil. Line is 0 when
// the problem is not tied to a single line.
type ParseError struct {
	Line    int
	Message Message
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Message)
	}
	return e.Message.String()
}

// Result is a parsed airfoil together with notes about corrections applied
// while reading it.
type Result struct {
	Airfoil *Airfoil
	Format  Format
	Notes   []Message
}

type numberLine struct {
	line int
	x, y float64
}

// Parse reads a Selig or Lednicer .dat file. The name is taken from the
// first line; it is empty when the file has no name line.
func Parse(r io.Reader) (*Result, error) {
	name, lines, err := readLines(r)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, &ParseError{Message: msg("the file contains no coordinates")}
	}

	result := &Result{}
	var points []Point
	if upperCount, lowerCount, ok := lednicerHeader(lines[0]); ok {
		result.Format = FormatLednicer
		points, err = lednicerPoints(lines[1:], upperCount, lowerCount)
	} else {
		result.Format = FormatSelig
		points = make([]Point, len(lines))
		for i, l := range lines {
			points[i] = Point{l.x, l.y}
		}
	}
	if err != nil {
		return nil, err
	}

	points, removed := removeDuplicates(points)
	if removed > 0 {
		result.Notes = append(result.Notes, msg("%d duplicate points removed", removed))
	}
	if len(points) < MinPoints {
		return nil, &ParseError{Message: msg("the file contains only %d points, at least %d are required", len(points), MinPoints)}
	}
	if err := checkOrder(points); err != nil {
		return nil, err
	}
	if upperIsBelow(points) {
		slices.Reverse(points)
		result.Notes = append(result.Notes, msg("point order reversed to run over the upper surface first"))
	}
	normalized, scaled := normalize(points)
	if scaled {
		result.Notes = append(result.Notes, msg("coordinates normalized to chord 1"))
	}
	airfoil := &Airfoil{Name: name, Points: normalized}
	if err := checkSurfaces(airfoil); err != nil {
		return nil, err
	}
	result.Airfoil = airfoil
	return result, nil
}

func readLines(r io.Reader) (string, []numberLine, error) {
	scanner := bufio.NewScanner(r)
	var name string
	var lines []numberLine
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		x, y, ok := parsePair(text)
		if !ok {
			if lineNo == 1 {
				name = text
				continue
			}
			return "", nil, &ParseError{Line: lineNo, Message: msg("expected two numbers, found %q", text)}
		}
		lines = append(lines, numberLine{line: lineNo, x: x, y: y})
	}
	if err := scanner.Err(); err != nil {
		return "", nil, err
	}
	return name, lines, nil
}

func parsePair(text string) (float64, float64, bool) {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == ';'
	})
	if len(fields) != 2 {
		return 0, 0, false
	}
	x, errX := strconv.ParseFloat(fields[0], 64)
	y, errY := strconv.ParseFloat(fields[1], 64)
	if errX != nil || errY != nil || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return 0, 0, false
	}
	return x, y, true
}

// lednicerHeader recognizes the point count line of a Lednicer file, such as
// "61. 61.". Coordinates never exceed the chord by that much.
func lednicerHeader(l numberLine) (int, int, bool) {
	if l.x < 2 || l.y < 2 || l.x != math.Trunc(l.x) || l.y != math.Trunc(l.y) {
		return 0, 0, false
	}
	return int(l.x), int(l.y), true
}

func lednicerPoints(lines []numberLine, upperCount, lowerCount int) ([]Point, error) {
	if len(lines) != upperCount+lowerCount {
		return nil, &ParseError{Message: msg(
			"the header announces %d upper and %d lower points, but the file contains %d points",
			upperCount, lowerCount, len(lines))}
	}
	points := make([]Point, 0, len(lines))
	for i := upperCount - 1; i >= 0; i-- {
		points = append(points, Point{lines[i].x, lines[i].y})
	}
	for _, l := range lines[upperCount:] {
		points = append(points, Point{l.x, l.y})
	}
	return points, nil
}

func removeDuplicates(points []Point) ([]Point, int) {
	result := make([]Point, 0, len(points))
	for _, p := range points {
		if len(result) > 0 && result[len(result)-1] == p {
			continue
		}
		result = append(result, p)
	}
	return result, len(points) - len(result)
}

// checkOrder requires x to fall to the leading edge and rise afterwards.
func checkOrder(points []Point) error {
	le := leadingEdgeIndex(points)
	if le == 0 || le == len(points)-1 {
		return &ParseError{Message: msg("the points do not run around the airfoil: the leading edge is at the start or end of the list")}
	}
	for i := 1; i <= le; i++ {
		if points[i].X > points[i-1].X {
			return &ParseError{Message: msg("point %d breaks the order: x must fall towards the leading edge", i+1)}
		}
	}
	for i := le + 1; i < len(points); i++ {
		if points[i].X < points[i-1].X {
			return &ParseError{Message: msg("point %d breaks the order: x must rise towards the trailing edge", i+1)}
		}
	}
	return nil
}

func upperIsBelow(points []Point) bool {
	le := leadingEdgeIndex(points)
	first := points[:le+1]
	second := points[le:]
	return averageY(first) < averageY(second)
}

func averageY(points []Point) float64 {
	sum := 0.0
	for _, p := range points {
		sum += p.Y
	}
	return sum / float64(len(points))
}

// normalize moves the leading edge to the origin and scales the chord to 1.
func normalize(points []Point) ([]Point, bool) {
	le := points[leadingEdgeIndex(points)]
	maxX := 0.0
	for _, p := range points {
		maxX = max(maxX, p.X-le.X)
	}
	scale := 1 / maxX
	result := make([]Point, len(points))
	for i, p := range points {
		result[i] = Point{(p.X - le.X) * scale, (p.Y - le.Y) * scale}
	}
	const tolerance = 1e-6
	scaled := math.Abs(maxX-1) > tolerance || math.Abs(le.X) > tolerance || math.Abs(le.Y) > tolerance
	return result, scaled
}

// checkSurfaces rejects contours whose surfaces cross.
func checkSurfaces(a *Airfoil) error {
	upper, lower := a.Upper(), a.Lower()
	const samples = 200
	for i := 1; i < samples; i++ {
		x := float64(i) / samples
		if interpolate(upper, x) < interpolate(lower, x) {
			return &ParseError{Message: msg("upper and lower surface cross at %.0f %% of the chord", x*100)}
		}
	}
	return nil
}
