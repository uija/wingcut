package view

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/form"
)

const (
	fieldLabelWidth = unit.Dp(190)
	fieldWidth      = unit.Dp(160)
)

// field is one labeled input in a fieldSet.
type field interface {
	id() string
	label() string // English source text
	layout(style *ui.Style, gtx layout.Context) layout.Dimensions
}

// fieldSet registers its fields in a form in the order they are added, so
// Tab moves through them top to bottom.
type fieldSet struct {
	form   *form.Form
	fields []field
}

func newFieldSet() *fieldSet {
	return &fieldSet{form: form.New()}
}

// parseNumber accepts a decimal point or a decimal comma.
func parseNumber(text string) (float64, bool) {
	text = strings.ReplaceAll(strings.TrimSpace(text), ",", ".")
	v, err := strconv.ParseFloat(text, 64)
	return v, err == nil
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// numberField edits a float64 in place. Invalid input leaves the value
// unchanged and marks the field.
type numberField struct {
	key, text, unit string
	value           *float64
	editor          widget.Editor
	invalid         bool
	onChange        func()
}

func (s *fieldSet) number(key, label, unitText string, value *float64, onChange func()) *numberField {
	f := &numberField{key: key, text: label, unit: unitText, value: value, onChange: onChange}
	f.editor.SingleLine = true
	f.editor.SetText(formatNumber(*value))
	s.form.AddEditor(key, &f.editor, func(event widget.EditorEvent) {
		if _, ok := event.(widget.ChangeEvent); ok {
			f.changed()
		}
	})
	s.fields = append(s.fields, f)
	return f
}

func (f *numberField) changed() {
	v, ok := parseNumber(f.editor.Text())
	f.invalid = !ok
	if ok && v != *f.value {
		*f.value = v
		f.onChange()
	}
}

func (f *numberField) id() string    { return f.key }
func (f *numberField) label() string { return f.text }

func (f *numberField) layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.TextFieldSized(&f.editor, "", int(fieldWidth), style, gtx)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if f.invalid {
				return ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.T("not a number"))).Layout(gtx)
			}
			return mutedLabel(style, f.unit)(gtx)
		}),
	)
}

// selectField chooses one of several values; labels are English source
// texts unless raw is set.
type selectField struct {
	key, text string
	values    []string
	labels    []string
	raw       bool
	box       *form.SelectBox
	onSelect  func(value string)
	width     unit.Dp // zero uses the default
}

func (s *fieldSet) choice(key, label string, values, labels []string, raw bool, current string, onSelect func(string)) *selectField {
	f := &selectField{key: key, text: label, values: values, labels: labels, raw: raw, onSelect: onSelect}
	f.box = form.NewSelectBox(f.translatedLabels(), f.index(current))
	s.form.AddSelectBox(key, f.box)
	s.fields = append(s.fields, f)
	return f
}

func (f *selectField) translatedLabels() []string {
	if f.raw {
		return f.labels
	}
	labels := make([]string, len(f.labels))
	for i, l := range f.labels {
		labels[i] = i18n.T(l)
	}
	return labels
}

func (f *selectField) index(value string) int {
	for i, v := range f.values {
		if v == value {
			return i
		}
	}
	return 0
}

// update reports a changed selection; call it after the form update.
func (f *selectField) update() {
	if f.box.Changed() {
		f.onSelect(f.values[f.box.Selected()])
	}
}

func (f *selectField) id() string    { return f.key }
func (f *selectField) label() string { return f.text }

func (f *selectField) layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	width := f.width
	if width == 0 {
		width = 260
	}
	return f.box.Layout(style, gtx, width)
}

// checkField toggles a bool in place.
type checkField struct {
	key, text string
	value     *bool
	check     widget.Bool
	onChange  func()
}

func (s *fieldSet) check(key, label string, value *bool, onChange func()) *checkField {
	f := &checkField{key: key, text: label, value: value, onChange: onChange}
	f.check.Value = *value
	s.form.AddCheckbox(key, &f.check, func(v bool) {
		*f.value = v
		f.onChange()
	})
	s.fields = append(s.fields, f)
	return f
}

func (f *checkField) id() string    { return f.key }
func (f *checkField) label() string { return f.text }

func (f *checkField) layout(style *ui.Style, gtx layout.Context) layout.Dimensions {
	box := material.CheckBox(style.Theme, &f.check, "")
	box.IconColor = style.Palette.Accent
	return box.Layout(gtx)
}

// update processes input of all fields.
func (s *fieldSet) update(gtx layout.Context) {
	s.form.Update(gtx)
	for _, f := range s.fields {
		if sf, ok := f.(*selectField); ok {
			sf.update()
		}
	}
}

// rows lays out the visible fields with their labels.
func (s *fieldSet) rows(style *ui.Style, ids ...string) []layout.FlexChild {
	var children []layout.FlexChild
	for _, f := range s.fields {
		if len(ids) > 0 && !contains(ids, f.id()) {
			continue
		}
		if !s.form.IsVisible(f.id()) {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(fieldLabelWidth)
						gtx.Constraints.Max.X = gtx.Constraints.Min.X
						return ui.Label(style, i18n.T(f.label())).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return f.layout(style, gtx)
					}),
				)
			})
		}))
	}
	return children
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

// get returns the field registered as id.
func (s *fieldSet) get(id string) field {
	for _, f := range s.fields {
		if f.id() == id {
			return f
		}
	}
	return nil
}
