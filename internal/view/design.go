package view

import (
	"errors"
	"fmt"
	"log"
	"math"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ncruces/zenity"
	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/wing"
)

const rootSelected = -1

// designView edits a wing: the list of sections on the left, the fields of
// the selected section in the middle.
type designView struct {
	style      *ui.Style
	library    *library.Library
	config     *config.Config
	invalidate func()
	setStatus  func(string)

	wing  *wing.Wing
	path  string
	dirty bool

	selected int
	clicks   []widget.Clickable
	list     widget.List

	nameEditor   widget.Editor
	addSection   widget.Clickable
	removeSecion widget.Clickable

	editor        *fieldSet
	editorList    widget.List
	splitAt       float64
	split         widget.Clickable
	singleAirfoil widget.Clickable
	addCutout     widget.Clickable
	removeCutout  []widget.Clickable
	rebuild       bool

	problems []string
	preview  preview

	// actions run on the UI goroutine after a background dialog finished.
	actions chan func()
}

func newDesignView(style *ui.Style, lib *library.Library, cfg *config.Config, invalidate func(), setStatus func(string)) *designView {
	d := &designView{
		style:      style,
		library:    lib,
		config:     cfg,
		invalidate: invalidate,
		setStatus:  setStatus,
		actions:    make(chan func(), 4),
	}
	d.list.Axis = layout.Vertical
	d.editorList.Axis = layout.Vertical
	d.nameEditor.SingleLine = true

	w := wing.New()
	if cfg.LastFile != "" {
		if loaded, err := wing.Load(cfg.LastFile); err == nil {
			w, d.path = loaded, cfg.LastFile
		} else {
			log.Printf("Unable to open last file. %v", err)
		}
	}
	d.setWing(w, d.path)
	return d
}

func (d *designView) setWing(w *wing.Wing, path string) {
	d.wing = w
	d.path = path
	d.dirty = false
	d.selected = rootSelected
	d.nameEditor.SetText(w.Name)
	d.buildEditor()
	d.validate()
}

func (d *designView) changed() {
	d.dirty = true
	d.validate()
	d.invalidate()
}

func (d *designView) validate() {
	d.problems = nil
	defer d.updatePreview()
	err := d.wing.Validate()
	if err == nil {
		return
	}
	var list []error
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		list = joined.Unwrap()
	} else {
		list = []error{err}
	}
	for _, e := range list {
		var we *wing.Error
		if !errors.As(e, &we) {
			d.problems = append(d.problems, e.Error())
			continue
		}
		text := i18n.Tf(we.Message.Format, translateArgs(we.Message.Args)...)
		if we.Section >= 0 {
			text = i18n.Tf("Section %d: %s", we.Section+1, text)
		}
		d.problems = append(d.problems, text)
	}
}

func (d *designView) updatePreview() {
	if d.library == nil {
		d.preview.set(nil, errors.New("no airfoil library"))
		return
	}
	d.preview.set(d.wing.Shape(d.library))
}

// translateArgs translates nested messages such as the reason inside a
// cutout error.
func translateArgs(args []any) []any {
	result := make([]any, len(args))
	for i, a := range args {
		if m, ok := a.(wing.Message); ok {
			result[i] = i18n.Tf(m.Format, translateArgs(m.Args)...)
		} else {
			result[i] = a
		}
	}
	return result
}

// headerFields registers the fields shared by all selections: name,
// mirroring and the section buttons.
func (d *designView) headerFields(fs *fieldSet) {
	fs.form.AddEditor("name", &d.nameEditor, func(event widget.EditorEvent) {
		if _, ok := event.(widget.ChangeEvent); ok {
			d.wing.Name = d.nameEditor.Text()
			d.changed()
		}
	})
	fs.check("mirrored", "Mirrored (left and right half)", &d.wing.Mirrored, d.changed)
	fs.form.AddButton("add_section", &d.addSection, d.appendSection)
	fs.form.AddButton("remove_section", &d.removeSecion, d.deleteSection)
	fs.form.SetVisibleFunc("remove_section", func() bool {
		return d.selected != rootSelected && len(d.wing.Sections) > 1
	})
}

func (d *designView) airfoilNames(current string) []string {
	var names []string
	if d.library != nil {
		entries, err := d.library.List()
		if err != nil {
			log.Printf("Unable to list airfoils. %v", err)
		}
		for _, e := range entries {
			names = append(names, e.Name)
		}
	}
	if current != "" && !contains(names, current) {
		names = append([]string{current}, names...)
	}
	return names
}

func (d *designView) ribFields(fs *fieldSet, r *wing.Rib) {
	names := d.airfoilNames(r.Airfoil)
	fs.choice("airfoil", "Airfoil", names, names, true, r.Airfoil, func(v string) {
		r.Airfoil = v
		d.changed()
	})
	// A blended rib from splitting shows its mix instead; the button turns
	// it into its main airfoil, which the user can then change.
	fs.form.AddButton("single_airfoil", &d.singleAirfoil, func() {
		if !r.Mixed() {
			return
		}
		r.Airfoil, r.Thickness, r.Mix = r.Mix[0].Airfoil, r.Mix[0].Thickness, nil
		d.rebuild = true
		d.changed()
	})
	fs.number("chord", "Chord", "mm", &r.Chord, d.changed)
	fs.number("thickness", "Thickness", i18n.T("% of the chord, 0 = as designed"), &r.Thickness, d.changed)
	fs.form.SetVisibleFunc("airfoil", func() bool { return !r.Mixed() })
	fs.form.SetVisibleFunc("thickness", func() bool { return !r.Mixed() })
	fs.form.SetVisibleFunc("single_airfoil", r.Mixed)
}

// buildEditor creates the fields for the selected entry. It runs again
// whenever the selection or the number of cutouts changes.
func (d *designView) buildEditor() {
	d.rebuild = false
	fs := newFieldSet()
	d.editor = fs
	d.removeCutout = nil
	d.headerFields(fs)
	if d.selected == rootSelected {
		d.ribFields(fs, &d.wing.Root)
		return
	}
	s := &d.wing.Sections[d.selected]
	fs.number("span", "Span", i18n.T("mm, measured along the surface"), &s.Span, d.changed)
	d.ribFields(fs, &s.End)
	fs.number("sweep", "Sweep", i18n.T("mm, leading edge offset at the end"), &s.Sweep, d.changed)
	fs.number("twist", "Twist", i18n.T("°, end relative to start, nose up positive"), &s.Twist, d.changed)
	fs.number("pivot", "Twist pivot", i18n.T("% of the chord"), &s.TwistPivot, d.changed)
	fs.number("dihedral", "Dihedral", i18n.T("°, against the horizontal"), &s.Dihedral, d.changed)
	fs.number("inner_rib", "Inner rib", i18n.T("mm, glued to the start, 0 = none"), &s.InnerRib, d.changed)
	fs.number("outer_rib", "Outer rib", i18n.T("mm, glued to the end, 0 = none"), &s.OuterRib, d.changed)
	fs.number("sheeting", "Sheeting", i18n.T("mm thickness, 0 = none"), &s.Sheeting, d.changed)
	fs.number("nose_strip", "Leading edge strip", i18n.T("mm depth from the nose, 0 = none"), &s.NoseStrip, d.changed)
	fs.number("tail_strip", "Trailing edge strip", i18n.T("mm depth from the end, 0 = none"), &s.TailStrip, d.changed)
	d.splitAt = math.Round(s.Span / 2)
	fs.number("split_at", "Split at", i18n.T("mm from the start of the section"), &d.splitAt, func() {})
	fs.form.AddButton("split", &d.split, d.splitSection)

	d.removeCutout = make([]widget.Clickable, len(s.Cutouts))
	for i := range s.Cutouts {
		d.cutoutFields(fs, s, i)
	}
	fs.form.AddButton("add_cutout", &d.addCutout, func() {
		s.Cutouts = append(s.Cutouts, wing.Cutout{
			Shape: wing.Round, Position: 30, PositionUnit: wing.Percent,
			Diameter: 6, Width: 6, Height: 3, Placement: wing.Center,
		})
		d.rebuild = true
		d.changed()
	})
}

func (d *designView) cutoutFields(fs *fieldSet, s *wing.Section, i int) {
	c := &s.Cutouts[i]
	prefix := fmt.Sprintf("c%d.", i)
	key := func(name string) string { return prefix + name }
	round := func() bool { return c.Shape == wing.Round }
	centered := func() bool { return c.Shape == wing.Round || c.Placement == wing.Center }

	fs.choice(key("shape"), "Shape",
		[]string{string(wing.Round), string(wing.Rectangular)},
		[]string{"Round", "Rectangular"}, false, string(c.Shape), func(v string) {
			c.Shape = wing.Shape(v)
			d.changed()
		})
	fs.number(key("position"), "Position from the nose", "", &c.Position, d.changed)
	fs.choice(key("unit"), "Position unit",
		[]string{string(wing.Percent), string(wing.Millimeter)},
		[]string{"% of the chord", "mm"}, false, string(c.PositionUnit), func(v string) {
			c.PositionUnit = wing.Unit(v)
			d.changed()
		})
	fs.number(key("diameter"), "Diameter", "mm", &c.Diameter, d.changed)
	fs.number(key("width"), "Width", i18n.T("mm, along the chord"), &c.Width, d.changed)
	fs.number(key("height"), "Height", "mm", &c.Height, d.changed)
	fs.choice(key("placement"), "Placement",
		[]string{string(wing.Center), string(wing.Top), string(wing.Bottom), string(wing.TopBottom)},
		[]string{"Inside (center)", "Channel at the top", "Channel at the bottom", "Channels at top and bottom"},
		false, string(c.Placement), func(v string) {
			c.Placement = wing.Placement(v)
			d.changed()
		})
	fs.number(key("offset"), "Offset", i18n.T("mm, positive moves up"), &c.Offset, d.changed)
	fs.check(key("joiner"), "Joiner (straight rod)", &c.Joiner, d.changed)
	entry := "bottom"
	if c.EntryFromTop {
		entry = "top"
	}
	fs.choice(key("entry"), "Wire enters from",
		[]string{"top", "bottom"}, []string{"Top", "Bottom"}, false, entry, func(v string) {
			c.EntryFromTop = v == "top"
			d.changed()
		})
	fs.form.AddButton(key("remove"), &d.removeCutout[i], func() {
		s.Cutouts = append(s.Cutouts[:i], s.Cutouts[i+1:]...)
		d.rebuild = true
		d.changed()
	})

	fs.form.SetVisibleFunc(key("diameter"), round)
	for _, name := range []string{"width", "height", "placement"} {
		fs.form.SetVisibleFunc(key(name), func() bool { return !round() })
	}
	for _, name := range []string{"offset", "joiner", "entry"} {
		fs.form.SetVisibleFunc(key(name), centered)
	}
}

func (d *designView) appendSection() {
	last := d.wing.Sections[len(d.wing.Sections)-1]
	d.wing.Sections = append(d.wing.Sections, wing.Section{
		Span:       300,
		End:        last.End,
		TwistPivot: last.TwistPivot,
		Dihedral:   last.Dihedral,
	})
	d.selected = len(d.wing.Sections) - 1
	d.rebuild = true
	d.changed()
}

// splitSection divides the selected section at splitAt without changing
// the surface.
func (d *designView) splitSection() {
	if d.selected == rootSelected || d.library == nil {
		return
	}
	dropped, err := d.wing.Split(d.selected, d.splitAt, d.library)
	switch {
	case errors.Is(err, wing.ErrSplitPosition):
		d.setStatus(i18n.T("The split position must be inside the section."))
		return
	case err != nil:
		d.setStatus(i18n.Tf("Unable to split the section: %v", err))
		return
	}
	status := i18n.Tf("Section %d split at %s mm.", d.selected+1, formatNumber(d.splitAt))
	if dropped > 0 {
		status += " " + i18n.T("Joiners stay in the first part.")
	}
	d.setStatus(status)
	d.rebuild = true
	d.changed()
}

func (d *designView) deleteSection() {
	if d.selected == rootSelected || len(d.wing.Sections) <= 1 {
		return
	}
	d.wing.Sections = append(d.wing.Sections[:d.selected], d.wing.Sections[d.selected+1:]...)
	d.selected = min(d.selected, len(d.wing.Sections)-1)
	d.rebuild = true
	d.changed()
}

// Refresh updates the airfoil choices, e.g. after an import.
func (d *designView) Refresh() {
	d.rebuild = true
}

func (d *designView) Update(gtx layout.Context) {
	for {
		select {
		case action := <-d.actions:
			action()
			continue
		default:
		}
		break
	}
	d.syncClicks()
	for i := range d.clicks {
		if d.clicks[i].Clicked(gtx) {
			d.selected = i - 1
			d.rebuild = true
		}
	}
	d.editor.update(gtx)
	d.preview.update(gtx)
	if d.rebuild {
		d.buildEditor()
	}
	// Buttons in the editor may have added or removed sections.
	d.syncClicks()
}

// syncClicks keeps one list entry per rib: root plus each section.
func (d *designView) syncClicks() {
	if len(d.clicks) != len(d.wing.Sections)+1 {
		d.clicks = make([]widget.Clickable, len(d.wing.Sections)+1)
	}
}

func (d *designView) Layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	d.editor.form.LayoutInputLayer(gtx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(d.layoutHeader),
		spacer(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(220))
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return ui.ColoredRow(gtx, style.Palette.Panel, d.layoutSections)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(560)))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return d.layoutEditor(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return d.preview.layout(style, gtx, d.wing, d.selected)
				}),
			)
		}),
	)
}

func (d *designView) layoutHeader(gtx layout.Context) layout.Dimensions {
	style := d.style
	title := d.fileTitle()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(ui.PageTitle(style, title, gtx).Layout),
		spacer(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(ui.Label(style, i18n.T("Name")).Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.TextFieldSized(&d.nameEditor, i18n.T("Name of the surface"), 280, style, gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for _, f := range d.editor.fields {
						if f.id() == "mirrored" {
							return f.layout(style, gtx)
						}
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(ui.Label(style, i18n.T("Mirrored (left and right half)")).Layout),
			)
		}),
	)
}

func (d *designView) fileTitle() string {
	name := i18n.T("Untitled")
	if d.path != "" {
		name = filepath.Base(d.path)
	}
	if d.dirty {
		name += " *"
	}
	return name
}

func (d *designView) layoutSections(gtx layout.Context) layout.Dimensions {
	style := d.style
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			list := material.List(style.Theme, &d.list)
			return list.Layout(gtx, len(d.clicks), func(gtx layout.Context, i int) layout.Dimensions {
				return d.layoutSectionEntry(gtx, i)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(ui.IconLink(style, &d.addSection, ui.Add, i18n.T("Add section")).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !d.editor.form.IsVisible("remove_section") {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: unit.Dp(6)}.Layout(gtx,
							ui.IconLink(style, &d.removeSecion, ui.Close, i18n.T("Remove section")).Layout)
					}),
				)
			})
		}),
	)
}

func (d *designView) layoutSectionEntry(gtx layout.Context, i int) layout.Dimensions {
	style := d.style
	click := &d.clicks[i]
	selected := i-1 == d.selected
	title, detail := i18n.T("Root"), ""
	if i == 0 {
		detail = i18n.Tf("%s · %s mm", d.wing.Root.AirfoilLabel(), formatNumber(d.wing.Root.Chord))
	} else {
		s := d.wing.Sections[i-1]
		title = i18n.Tf("Section %d", i)
		detail = i18n.Tf("%s mm · %s · %s mm", formatNumber(s.Span), s.End.AirfoilLabel(), formatNumber(s.End.Chord))
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		background := style.Palette.Panel
		if click.Hovered() {
			background = style.Palette.Hover
		}
		return ui.ColoredAccentedRow(gtx, background, style.Palette.Accent, selected, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				label := ui.Label(style, title)
				if selected {
					label.Color = style.Palette.Accent
					label.Font.Weight = font.SemiBold
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(label.Layout),
					layout.Rigid(ui.ColorLabel(style.Palette.Muted, material.Label(style.Theme, ui.Sp(ui.SMALL), detail)).Layout),
				)
			})
		})
	})
}

func (d *designView) layoutEditor(gtx layout.Context) layout.Dimensions {
	style := d.style
	var children []layout.FlexChild
	if d.selected == rootSelected {
		children = append(children,
			layout.Rigid(ui.HeaderLabel(style, i18n.T("Root")).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("The airfoil at the start of the first section."))),
			spacer(8),
		)
		children = append(children, d.editor.rows(style, "airfoil", "chord", "thickness")...)
	} else {
		section := d.wing.Sections[d.selected]
		children = append(children,
			layout.Rigid(ui.HeaderLabel(style, i18n.Tf("Section %d", d.selected+1)).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("The start of this section is the end of the previous one."))),
			spacer(8),
		)
		children = append(children, d.editor.rows(style, "span", "airfoil")...)
		if section.End.Mixed() {
			children = append(children, d.mixRow(section.End))
		}
		children = append(children, d.editor.rows(style, "chord", "thickness", "sweep", "twist", "pivot", "dihedral")...)
		children = append(children, spacer(12), layout.Rigid(ui.HeaderLabel(style, i18n.T("Glued ribs")).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("The surface stays the same, the foam core gets shorter by the rib thickness."))))
		children = append(children, d.editor.rows(style, "inner_rib", "outer_rib")...)
		children = append(children, spacer(12), layout.Rigid(ui.HeaderLabel(style, i18n.T("Sheeting")).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("The surface stays the same, the foam core is cut smaller by the sheeting and ends before the edge strips."))))
		children = append(children, d.editor.rows(style, "sheeting", "nose_strip", "tail_strip")...)
		children = append(children, spacer(12), layout.Rigid(ui.HeaderLabel(style, i18n.T("Split")).Layout),
			layout.Rigid(mutedLabel(style, i18n.T("Divides the section in two without changing the surface, e.g. to give one part a joiner."))))
		children = append(children, d.editor.rows(style, "split_at")...)
		children = append(children, layout.Rigid(ui.IconLink(style, &d.split, ui.Add, i18n.T("Split section")).Layout))
		children = append(children, spacer(12), layout.Rigid(ui.HeaderLabel(style, i18n.T("Cutouts")).Layout))
		for i := range d.wing.Sections[d.selected].Cutouts {
			children = append(children, d.layoutCutout(i)...)
		}
		children = append(children, spacer(8),
			layout.Rigid(ui.IconLink(style, &d.addCutout, ui.Add, i18n.T("Add cutout")).Layout))
	}
	if len(d.problems) > 0 {
		children = append(children, spacer(12), layout.Rigid(ui.HeaderLabel(style, i18n.T("Problems")).Layout))
		for _, p := range d.problems {
			children = append(children, layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, "• "+p)).Layout))
		}
	}
	list := material.List(style.Theme, &d.editorList)
	return list.Layout(gtx, len(children), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children[i])
	})
}

// mixRow shows the airfoil blend of a rib created by splitting.
func (d *designView) mixRow(r wing.Rib) layout.FlexChild {
	style := d.style
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(fieldLabelWidth)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return ui.Label(style, i18n.T("Airfoil")).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(ui.Label(style, i18n.Tf("Blend: %s", r.AirfoilLabel())).Layout),
						layout.Rigid(mutedLabel(style, i18n.T("from splitting, keeps the surface unchanged"))),
						layout.Rigid(ui.IconLink(style, &d.singleAirfoil, ui.Close, i18n.T("Use a single airfoil")).Layout),
					)
				}),
			)
		})
	})
}

func (d *designView) layoutCutout(i int) []layout.FlexChild {
	style := d.style
	prefix := fmt.Sprintf("c%d.", i)
	var ids []string
	for _, name := range []string{"shape", "position", "unit", "diameter", "width", "height", "placement", "offset", "joiner", "entry"} {
		ids = append(ids, prefix+name)
	}
	children := []layout.FlexChild{
		spacer(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(ui.ColorLabel(style.Palette.Accent, ui.Label(style, i18n.Tf("Cutout %d", i+1))).Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Rigid(ui.IconLink(style, &d.removeCutout[i], ui.Close, i18n.T("Remove")).Layout),
			)
		}),
	}
	return append(children, d.editor.rows(style, ids...)...)
}

// --- files ---

// ask runs then on the UI goroutine if there are no unsaved changes or the
// user agrees to discard them.
func (d *designView) ask(then func()) {
	if !d.dirty {
		then()
		return
	}
	go func() {
		err := zenity.Question(i18n.T("The surface has unsaved changes. Discard them?"),
			zenity.Title("WingCut"), zenity.OKLabel(i18n.T("Discard")), zenity.CancelLabel(i18n.T("Cancel")))
		if err == nil {
			d.actions <- then
			d.invalidate()
		}
	}()
}

func (d *designView) New() {
	d.ask(func() {
		d.setWing(wing.New(), "")
		d.rememberFile("")
	})
}

func (d *designView) Open() {
	d.ask(func() {
		go func() {
			path, err := zenity.SelectFile(zenity.Title(i18n.T("Open surface")), d.fileFilter())
			if err != nil {
				return
			}
			w, err := wing.Load(path)
			d.actions <- func() {
				if err != nil {
					d.setStatus(i18n.Tf("Unable to open %s: %v", filepath.Base(path), err))
					return
				}
				d.setWing(w, path)
				d.rememberFile(path)
				d.setStatus(i18n.Tf("Opened %s.", filepath.Base(path)))
			}
			d.invalidate()
		}()
	})
}

func (d *designView) Save() {
	if d.path == "" {
		d.SaveAs()
		return
	}
	d.saveTo(d.path)
}

func (d *designView) SaveAs() {
	name := strings.TrimSpace(d.wing.Name)
	if name == "" {
		name = "surface"
	}
	go func() {
		path, err := zenity.SelectFileSave(zenity.Title(i18n.T("Save surface")), zenity.ConfirmOverwrite(),
			zenity.Filename(name+wing.FileExtension), d.fileFilter())
		if err != nil {
			return
		}
		if filepath.Ext(path) != wing.FileExtension {
			path += wing.FileExtension
		}
		d.actions <- func() { d.saveTo(path) }
		d.invalidate()
	}()
}

func (d *designView) saveTo(path string) {
	if err := d.wing.Save(path); err != nil {
		d.setStatus(i18n.Tf("Unable to save %s: %v", filepath.Base(path), err))
		return
	}
	d.path = path
	d.dirty = false
	d.rememberFile(path)
	d.setStatus(i18n.Tf("Saved %s.", filepath.Base(path)))
}

// Quit closes the application after asking about unsaved changes.
func (d *designView) Quit(closeWindow func()) {
	d.ask(closeWindow)
}

func (d *designView) fileFilter() zenity.FileFilters {
	return zenity.FileFilters{{Name: i18n.T("WingCut surfaces"), Patterns: []string{"*" + wing.FileExtension}}}
}

func (d *designView) rememberFile(path string) {
	d.config.LastFile = path
	if err := d.config.Save(); err != nil {
		log.Printf("Unable to save config. %v", err)
	}
}
