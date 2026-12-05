package filename

import "testing"

func TestBase(t *testing.T) {
	for name, want := range map[string]string{
		"Werkstatt":      "werkstatt",
		"Große Maschine": "gro-e-maschine",
		"  --  ":         "fallback",
		"NACA 2412 ":     "naca-2412",
	} {
		if got := Base(name, "fallback"); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}
