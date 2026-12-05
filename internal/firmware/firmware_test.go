package firmware

import (
	"fmt"
	"strings"
	"testing"
)

func TestEmbeddedImage(t *testing.T) {
	image, err := Image()
	if err != nil {
		t.Fatal(err)
	}
	// avr-size reports 33738 bytes of program for this build.
	if len(image) < 20000 || len(image) > maxImage {
		t.Fatalf("image has %d bytes", len(image))
	}
	if !strings.HasPrefix(Version, "1.2i.") {
		t.Fatalf("version %q read from the image", Version)
	}
	// The interrupt vector table starts with jumps (0x0C 0x94).
	if image[0] != 0x0C || image[1] != 0x94 {
		t.Fatalf("unexpected start % x", image[:4])
	}
	for _, text := range []string{"[VER:" + Version + ":", "[AXS:", "Grbl 1.2i"} {
		if !strings.Contains(string(image), text) {
			t.Fatalf("image does not contain %q", text)
		}
	}
}

// record encodes one Intel HEX record with its checksum.
func record(address int, kind byte, data ...byte) string {
	raw := append([]byte{byte(len(data)), byte(address >> 8), byte(address), kind}, data...)
	var sum byte
	for _, b := range raw {
		sum += b
	}
	return fmt.Sprintf(":%X\n", append(raw, -sum))
}

func TestParseHex(t *testing.T) {
	end := record(0, 1)
	image, err := ParseHex([]byte(record(0, 0, 1, 2, 3, 4) + record(6, 0, 0xAA, 0xBB) + end))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 2, 3, 4, 0xFF, 0xFF, 0xAA, 0xBB}
	if string(image) != string(want) {
		t.Fatalf("image % x", image)
	}
	// Linear address records move the data; beyond the flash is refused.
	if _, err := ParseHex([]byte(record(0, 4, 0, 0x0A) + record(0x10, 0, 5) + end)); err == nil {
		t.Fatal("image beyond the flash accepted")
	}
	image, err = ParseHex([]byte(record(0, 4, 0, 1) + record(2, 0, 7) + end))
	if err != nil || len(image) != 0x10003 || image[0x10002] != 7 {
		t.Fatalf("linear address ignored: %v", err)
	}
	broken := record(0, 0, 1, 2)
	broken = broken[:len(broken)-2] + "00\n"
	for _, bad := range []string{broken + end, "0400\n", record(0, 0, 1)} {
		if _, err := ParseHex([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestIdentify(t *testing.T) {
	answer := func(ver, axs string) []string {
		return []string{"[VER:" + ver + ":my machine]", "[AXS:" + axs + "]", "[OPT:VNMHL,35,254,4]", "ok"}
	}
	cases := []struct {
		lines  []string
		status Status
	}{
		{answer(Version, "4:XYUV"), Current},
		{answer("1.2h.20230101", "4:XYUV"), Other},
		{answer(Version, "5:XYZAB"), Other},
		{[]string{"[VER:1.1h.20190825:]", "[OPT:V,15,128]", "ok"}, Unknown},
		{[]string{"start", "echo: Marlin"}, Unknown},
		{nil, Unknown},
	}
	for _, c := range cases {
		if status, _ := Identify(c.lines); status != c.status {
			t.Fatalf("%q: status %d, want %d", c.lines, status, c.status)
		}
	}
}
