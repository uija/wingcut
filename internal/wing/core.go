package wing

import (
	"math"

	"github.com/uija/wingcut/internal/airfoil"
)

// MinCoreThickness is the thinnest foam (mm) the core keeps towards the
// trailing edge; behind it the sheeting alone closes the airfoil.
const MinCoreThickness = 1.0

// Skin describes what covers the foam core of a section, all in mm.
type Skin struct {
	Sheeting  float64 // thickness of the sheeting all around
	NoseStrip float64 // depth of a leading edge strip from the nose
	TailStrip float64 // depth of a trailing edge strip from the end
}

func (k Skin) empty() bool {
	return k.Sheeting == 0 && k.NoseStrip == 0 && k.TailStrip == 0
}

// coreOutline returns the foam core inside a rib outline in mm (leading
// edge at x = 0, chord along x, before twist): the outline moved inwards by
// the sheeting and cut off straight at the strips and where the core gets
// thinner than MinCoreThickness. It returns nil if no core is left.
func coreOutline(outline []airfoil.Point, chord float64, skin Skin) []airfoil.Point {
	if skin.empty() {
		return outline
	}
	core := outline
	if skin.Sheeting > 0 {
		core = removeLoops(offsetInwards(outline, skin.Sheeting))
		// Sheeting thicker than half the airfoil turns what is left inside
		// out.
		if signedArea(core) <= 0 {
			return nil
		}
	}
	if skin.NoseStrip > 0 {
		core = clipX(core, skin.NoseStrip, true)
	}
	if skin.TailStrip > 0 {
		core = clipX(core, chord-skin.TailStrip, false)
	}
	if len(core) < 3 {
		return nil
	}
	// Towards the trailing edge the core gets thin; end it where it still
	// has the minimum thickness.
	core = endCore(core)
	// What is left of an inside-out offset is not inside the sheeting.
	if core == nil || skin.Sheeting > 0 && !allInset(core, outline, skin.Sheeting) {
		return nil
	}
	return core
}

// endCore cuts the core off towards the trailing edge where it gets
// thinner than MinCoreThickness.
func endCore(core []airfoil.Point) []airfoil.Point {
	minX, maxX := core[0].X, core[0].X
	for _, p := range core {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
	}
	const steps = 400
	for i := 0; i <= steps; i++ {
		x := maxX - (maxX-minX)*float64(i)/steps
		if thicknessAt(core, x) < MinCoreThickness {
			continue
		}
		if i == 0 {
			return core
		}
		// Refine between the thick enough x and the step behind it.
		thick, thin := x, x+(maxX-minX)/steps
		for range 40 {
			mid := (thick + thin) / 2
			if thicknessAt(core, mid) >= MinCoreThickness {
				thick = mid
			} else {
				thin = mid
			}
		}
		return clipX(core, thick, false)
	}
	return nil
}

// signedArea is positive for counterclockwise polygons.
func signedArea(points []airfoil.Point) float64 {
	area := 0.0
	n := len(points)
	for i := range n {
		a, b := points[i], points[(i+1)%n]
		area += a.X*b.Y - b.X*a.Y
	}
	return area / 2
}

// allInset reports whether every core point lies at least d inside the
// outline (with a little tolerance).
func allInset(core, outline []airfoil.Point, d float64) bool {
	for _, p := range core {
		if distanceToOutline(p, outline) < d*0.999 {
			return false
		}
	}
	return true
}

func distanceToOutline(p airfoil.Point, outline []airfoil.Point) float64 {
	best := math.Inf(1)
	n := len(outline)
	for i := range n {
		a, b := outline[i], outline[(i+1)%n]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = min(max(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l, 0), 1)
		}
		best = min(best, math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy))
	}
	return best
}

// offsetInwards moves every edge of a closed counterclockwise polygon by d
// to its inside and joins neighboring edges at their intersection.
func offsetInwards(points []airfoil.Point, d float64) []airfoil.Point {
	n := len(points)
	type line struct{ p, end, dir airfoil.Point }
	edges := make([]line, 0, n)
	for i := range n {
		a, b := points[i], points[(i+1)%n]
		dx, dy := b.X-a.X, b.Y-a.Y
		length := math.Hypot(dx, dy)
		if length < 1e-12 {
			continue
		}
		dx, dy = dx/length, dy/length
		// The inside of a counterclockwise polygon is on the left.
		normal := airfoil.Point{X: -dy, Y: dx}
		edges = append(edges, line{
			p:   airfoil.Point{X: a.X + normal.X*d, Y: a.Y + normal.Y*d},
			end: airfoil.Point{X: b.X + normal.X*d, Y: b.Y + normal.Y*d},
			dir: airfoil.Point{X: dx, Y: dy},
		})
	}
	result := make([]airfoil.Point, 0, len(edges))
	for i := range edges {
		prev, cur := edges[(i+len(edges)-1)%len(edges)], edges[i]
		cross := prev.dir.X*cur.dir.Y - prev.dir.Y*cur.dir.X
		if math.Abs(cross) < 1e-9 {
			result = append(result, cur.p)
			continue
		}
		// prev.p + s·prev.dir = cur.p + u·cur.dir
		wx, wy := cur.p.X-prev.p.X, cur.p.Y-prev.p.Y
		s := (wx*cur.dir.Y - wy*cur.dir.X) / cross
		corner := airfoil.Point{X: prev.p.X + s*prev.dir.X, Y: prev.p.Y + s*prev.dir.Y}
		// Very sharp corners (the trailing edge) would shoot far out; the
		// loop they form is removed afterwards anyway.
		if math.Hypot(corner.X-cur.p.X, corner.Y-cur.p.Y) > 4*d {
			result = append(result, prev.end, cur.p)
			continue
		}
		result = append(result, corner)
	}
	return result
}

// removeLoops cuts out the small loops that offsetting creates where the
// outline bends more sharply than the offset, keeping the larger part.
func removeLoops(points []airfoil.Point) []airfoil.Point {
	for {
		n := len(points)
		found := false
	search:
		for i := 0; i < n; i++ {
			a, b := points[i], points[(i+1)%n]
			for j := i + 2; j < n; j++ {
				if i == 0 && j == n-1 {
					continue // neighbors across the closing edge
				}
				c, d := points[j], points[(j+1)%n]
				x, ok := segmentIntersection(a, b, c, d)
				if !ok {
					continue
				}
				inner := j - i // points i+1 … j form one part
				if inner <= n-inner {
					points = append(append(append([]airfoil.Point{}, points[:i+1]...), x), points[j+1:]...)
				} else {
					points = append([]airfoil.Point{x}, points[i+1:j+1]...)
				}
				found = true
				break search
			}
		}
		if !found {
			return points
		}
	}
}

func segmentIntersection(a, b, c, d airfoil.Point) (airfoil.Point, bool) {
	rx, ry := b.X-a.X, b.Y-a.Y
	sx, sy := d.X-c.X, d.Y-c.Y
	denom := rx*sy - ry*sx
	if math.Abs(denom) < 1e-15 {
		return airfoil.Point{}, false
	}
	qx, qy := c.X-a.X, c.Y-a.Y
	t := (qx*sy - qy*sx) / denom
	u := (qx*ry - qy*rx) / denom
	if t <= 0 || t >= 1 || u <= 0 || u >= 1 {
		return airfoil.Point{}, false
	}
	return airfoil.Point{X: a.X + t*rx, Y: a.Y + t*ry}, true
}

// clipX keeps the part of a closed polygon right of x (keepRight) or left
// of it (Sutherland–Hodgman with one edge).
func clipX(points []airfoil.Point, x float64, keepRight bool) []airfoil.Point {
	inside := func(p airfoil.Point) bool {
		if keepRight {
			return p.X >= x
		}
		return p.X <= x
	}
	var result []airfoil.Point
	n := len(points)
	for i := range n {
		cur, next := points[i], points[(i+1)%n]
		if inside(cur) {
			result = append(result, cur)
		}
		if inside(cur) != inside(next) {
			t := (x - cur.X) / (next.X - cur.X)
			result = append(result, airfoil.Point{X: x, Y: cur.Y + t*(next.Y-cur.Y)})
		}
	}
	return result
}

// thicknessAt returns the height of a closed polygon on the vertical line x.
func thicknessAt(points []airfoil.Point, x float64) float64 {
	hi, ok := polygonSurface(points, x, true)
	if !ok {
		return 0
	}
	lo, _ := polygonSurface(points, x, false)
	return hi - lo
}

// polygonSurface returns the highest (upper) or lowest point of a closed
// polygon on the vertical line x.
func polygonSurface(points []airfoil.Point, x float64, upper bool) (float64, bool) {
	lo, hi := math.Inf(1), math.Inf(-1)
	n := len(points)
	for i := range n {
		a, b := points[i], points[(i+1)%n]
		if (a.X <= x && b.X >= x) || (b.X <= x && a.X >= x) {
			y := a.Y
			if b.X != a.X {
				y = a.Y + (x-a.X)/(b.X-a.X)*(b.Y-a.Y)
			}
			lo, hi = min(lo, y), max(hi, y)
		}
	}
	if hi < lo {
		return 0, false
	}
	if upper {
		return hi, true
	}
	return lo, true
}
