package view

import (
	"image"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/wing"
)

func testDesign(t *testing.T) (*designView, *string) {
	t.Helper()
	cfg, err := config.LoadFile(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	status := new(string)
	d := newDesignView(&ui.Style{}, nil, cfg, func() {}, func(s string) { *status = s })
	return d, status
}

func findNumber(t *testing.T, fs *fieldSet, id string) *numberField {
	t.Helper()
	for _, f := range fs.fields {
		if f.id() == id {
			return f.(*numberField)
		}
	}
	t.Fatalf("field %q missing", id)
	return nil
}

func TestParseNumber(t *testing.T) {
	for text, want := range map[string]float64{"12": 12, "12.5": 12.5, "12,5": 12.5, " -3 ": -3} {
		got, ok := parseNumber(text)
		if !ok || got != want {
			t.Errorf("%q: %v %v", text, got, ok)
		}
	}
	if _, ok := parseNumber("12a"); ok {
		t.Error("invalid number accepted")
	}
}

func TestNumberFieldEditsModel(t *testing.T) {
	d, _ := testDesign(t)
	chord := findNumber(t, d.editor, "chord")
	chord.editor.SetText("250,5")
	chord.changed()
	if d.wing.Root.Chord != 250.5 || !d.dirty {
		t.Fatalf("chord %v dirty %v", d.wing.Root.Chord, d.dirty)
	}
	chord.editor.SetText("abc")
	chord.changed()
	if !chord.invalid || d.wing.Root.Chord != 250.5 {
		t.Fatal("invalid input changed the model")
	}
}

func TestSectionsCanBeAddedAndRemoved(t *testing.T) {
	d, _ := testDesign(t)
	d.selected = 0
	d.appendSection()
	if len(d.wing.Sections) != 2 || d.selected != 1 {
		t.Fatalf("%d sections, selected %d", len(d.wing.Sections), d.selected)
	}
	if !reflect.DeepEqual(d.wing.Sections[1].End, d.wing.Sections[0].End) {
		t.Fatal("new section does not continue with the previous end rib")
	}
	d.buildEditor()
	findNumber(t, d.editor, "span")
	d.deleteSection()
	if len(d.wing.Sections) != 1 || d.selected != 0 {
		t.Fatalf("%d sections, selected %d", len(d.wing.Sections), d.selected)
	}
	d.deleteSection()
	if len(d.wing.Sections) != 1 {
		t.Fatal("last section removed")
	}
}

func TestCutoutFieldsFollowShape(t *testing.T) {
	d, _ := testDesign(t)
	d.selected = 0
	d.wing.Sections[0].Cutouts = []wing.Cutout{{Shape: wing.Round, Diameter: 5, PositionUnit: wing.Percent, Placement: wing.Center}}
	d.buildEditor()
	visible := func(id string) bool { return d.editor.form.IsVisible(id) }
	if !visible("c0.diameter") || visible("c0.width") || !visible("c0.joiner") {
		t.Fatal("round cutout shows wrong fields")
	}
	d.wing.Sections[0].Cutouts[0].Shape = wing.Rectangular
	d.wing.Sections[0].Cutouts[0].Placement = wing.Top
	if visible("c0.diameter") || !visible("c0.width") || visible("c0.joiner") || visible("c0.offset") {
		t.Fatal("top channel shows wrong fields")
	}
}

func TestProblemsAreTranslated(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(i18n.DefaultLanguage) })
	if err := i18n.SetLanguage("de"); err != nil {
		t.Fatal(err)
	}
	d, _ := testDesign(t)
	d.wing.Sections[0].Span = 0
	d.wing.Sections[0].Cutouts = []wing.Cutout{{Shape: wing.Round, PositionUnit: wing.Percent}}
	d.validate()
	joined := strings.Join(d.problems, "\n")
	for _, want := range []string{"Abschnitt 1: die Spannweite", "Abschnitt 1: Ausschnitt 1: der Durchmesser"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in\n%s", want, joined)
		}
	}
}

func TestSaveRemembersFile(t *testing.T) {
	d, status := testDesign(t)
	path := filepath.Join(t.TempDir(), "w"+wing.FileExtension)
	d.wing.Name = "Saved wing"
	d.dirty = true
	d.saveTo(path)
	if d.dirty || d.path != path || d.config.LastFile != path || *status == "" {
		t.Fatalf("dirty %v path %q last %q status %q", d.dirty, d.path, d.config.LastFile, *status)
	}
	again := newDesignView(&ui.Style{}, nil, d.config, func() {}, func(string) {})
	if again.wing.Name != "Saved wing" || again.path != path {
		t.Fatal("last file not opened at start")
	}
}

// WC-26: removing a section with the button must not leave a list entry
// for the removed section in the same frame.
func TestRemoveButtonKeepsListInSync(t *testing.T) {
	d, _ := testDesign(t)
	d.selected = 0
	d.appendSection()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1280, 800))}
	d.Update(gtx)
	if len(d.clicks) != 3 {
		t.Fatalf("%d list entries", len(d.clicks))
	}
	d.removeSecion.Click()
	d.Update(gtx)
	if len(d.wing.Sections) != 1 {
		t.Fatalf("%d sections after remove", len(d.wing.Sections))
	}
	if len(d.clicks) != len(d.wing.Sections)+1 {
		t.Fatalf("%d list entries for %d sections", len(d.clicks), len(d.wing.Sections))
	}
}

func TestSplitButtonAndSingleAirfoil(t *testing.T) {
	d, status := testDesign(t)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d.library = lib
	d.wing.Sections[0].End.Airfoil = "NACA 2412"
	d.selected = 0
	d.buildEditor()
	findNumber(t, d.editor, "split_at").editor.SetText("200")
	findNumber(t, d.editor, "split_at").changed()

	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1280, 800))}
	d.Update(gtx)
	d.split.Click()
	d.Update(gtx)
	if len(d.wing.Sections) != 2 {
		t.Fatalf("%d sections, status %q", len(d.wing.Sections), *status)
	}
	middle := d.wing.Sections[0].End
	if !middle.Mixed() {
		t.Fatalf("middle rib %+v", middle)
	}
	if !d.dirty || len(d.problems) > 0 || len(d.clicks) != 3 {
		t.Fatalf("dirty %v, problems %v, entries %d", d.dirty, d.problems, len(d.clicks))
	}
	if d.editor.form.IsVisible("airfoil") || !d.editor.form.IsVisible("single_airfoil") {
		t.Fatal("blend not shown instead of the airfoil choice")
	}

	d.singleAirfoil.Click()
	d.Update(gtx)
	middle = d.wing.Sections[0].End
	if middle.Mixed() || middle.Airfoil == "" {
		t.Fatalf("still blended: %+v", middle)
	}
	if !d.editor.form.IsVisible("airfoil") {
		t.Fatal("airfoil choice hidden")
	}
}
