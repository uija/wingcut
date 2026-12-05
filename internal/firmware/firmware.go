// Package firmware holds the GRBL-Mega-5X build WingCut flashes onto the
// RAMPS board and recognizes it on a connected board.
//
// The image is built by firmware/build.sh from the pinned source with
// firmware/config.patch applied.
package firmware

import (
	_ "embed"
	"strings"
)

//go:embed grbl-mega-5x.hex
var hexImage []byte

// Version is the GRBL version and build the board reports with $I, e.g.
// "1.2i.20260521-wc2". It is read from the embedded image, so a rebuilt
// image brings its own version.
var Version = versionOf(hexImage)

const (
	// Axes are the axis letters in GRBL order: X/Y left tower, U/V right.
	Axes = "XYUV"
	// SourceURL and SourceCommit name the GPLv3 source of the image.
	SourceURL    = "https://github.com/fra589/grbl-Mega-5X"
	SourceCommit = "baaa1be3fe6c33a287695bbd57121da0b2979d9c"
)

// versionOf finds the version in the "[VER:<version>:" text of the image.
func versionOf(hexData []byte) string {
	image, err := ParseHex(hexData)
	if err != nil {
		return ""
	}
	_, rest, found := strings.Cut(string(image), "[VER:")
	if !found {
		return ""
	}
	version, _, _ := strings.Cut(rest, ":")
	return version
}

// Image returns the flash content, starting at address 0.
func Image() ([]byte, error) {
	return ParseHex(hexImage)
}

// Status tells whether a board runs the expected firmware.
type Status int

const (
	// Unknown means the board did not answer like GRBL-Mega-5X.
	Unknown Status = iota
	// Other means GRBL-Mega-5X, but another version or axis setup.
	Other
	// Current means the firmware WingCut ships.
	Current
)

// Identify reads the answer to "$I", e.g.
//
//	[VER:1.2i.20260521:]
//	[AXS:4:XYUV]
//	[OPT:...]
//	ok
//
// and reports what runs on the board, with the version found.
func Identify(lines []string) (Status, string) {
	version, axes := "", ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "[VER:"); ok {
			// The version is followed by the user's build info string.
			version, _, _ = strings.Cut(strings.TrimSuffix(rest, "]"), ":")
		}
		if rest, ok := strings.CutPrefix(line, "[AXS:"); ok {
			parts := strings.Split(strings.TrimSuffix(rest, "]"), ":")
			if len(parts) == 2 {
				axes = parts[1]
			}
		}
	}
	switch {
	case version == "" || axes == "":
		// Plain GRBL 1.1 has no AXS line; anything else does not count.
		return Unknown, version
	case version == Version && axes == Axes:
		return Current, version
	default:
		return Other, version
	}
}
