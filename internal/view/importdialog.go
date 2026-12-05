package view

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ncruces/zenity"
	"github.com/uija/wingcut/internal/airfoil"
	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/form"
)

type importFile struct {
	path   string
	result *airfoil.Result
	err    error
	// generated airfoils come from a generator instead of a file and show
	// source instead of a file name and format.
	generated bool
	source    string
}

// importDialog checks an airfoil file, shows it and adds it to the library
// once the user accepts it.
type importDialog struct {
	style      *ui.Style
	library    *library.Library
	invalidate func()
	onImported func(name string)

	files chan importFile
	open  bool
	file  importFile
	error string

	form        *form.Form
	nameEditor  widget.Editor
	acceptClick widget.Clickable
	cancelClick widget.Clickable
	focusName   bool
}

func newImportDialog(style *ui.Style, lib *library.Library, invalidate func(), onImported func(string)) *importDialog {
	d := &importDialog{
		style:      style,
		library:    lib,
		invalidate: invalidate,
		onImported: onImported,
		files:      make(chan importFile, 1),
		form:       form.New(),
	}
	d.nameEditor.SingleLine = true
	d.nameEditor.Submit = true
	d.form.AddEditor("name", &d.nameEditor, func(event widget.EditorEvent) {
		if _, ok := event.(widget.SubmitEvent); ok {
			d.accept()
		}
	})
	d.form.AddButton("accept", &d.acceptClick, d.accept)
	d.form.AddButton("cancel", &d.cancelClick, d.close)
	d.form.SetVisibleFunc("name", d.parsed)
	d.form.SetVisibleFunc("accept", d.parsed)
	return d
}

// Start asks for a file and checks it in the background.
func (d *importDialog) Start() {
	go func() {
		path, err := zenity.SelectFile(
			zenity.Title(i18n.T("Import airfoil")),
			zenity.FileFilters{
				{Name: i18n.T("Airfoil coordinates"), Patterns: []string{"*.dat", "*.txt"}},
			},
		)
		if errors.Is(err, zenity.ErrCanceled) {
			return
		}
		file := importFile{path: path, err: err}
		if err == nil {
			file.result, file.err = parseFile(path)
		}
		d.files <- file
		d.invalidate()
	}()
}

// Review opens the dialog for an airfoil created by a generator. The user
// still checks the shape, may change the name and has to accept it.
func (d *importDialog) Review(a *airfoil.Airfoil, source string) {
	d.files <- importFile{result: &airfoil.Result{Airfoil: a}, generated: true, source: source}
	d.invalidate()
}

func parseFile(path string) (*airfoil.Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return airfoil.Parse(f)
}

func (d *importDialog) parsed() bool {
	return d.file.err == nil && d.file.result != nil
}

func (d *importDialog) Update(gtx layout.Context) {
	select {
	case file := <-d.files:
		d.file = file
		d.error = ""
		d.open = true
		if d.parsed() {
			name := strings.TrimSpace(file.result.Airfoil.Name)
			if name == "" && file.path != "" {
				name = strings.TrimSuffix(filepath.Base(file.path), filepath.Ext(file.path))
			}
			d.nameEditor.SetText(name)
			d.focusName = true
		}
	default:
	}
	if !d.open {
		return
	}
	if d.focusName {
		d.form.Focus(gtx, "name")
		d.focusName = false
	}
	d.form.Update(gtx)
}

func (d *importDialog) accept() {
	if !d.parsed() {
		return
	}
	name := strings.TrimSpace(d.nameEditor.Text())
	if name == "" {
		d.error = i18n.T("Please enter a name.")
		return
	}
	a := *d.file.result.Airfoil
	a.Name = name
	if err := d.library.Add(&a); err != nil {
		if errors.Is(err, library.ErrExists) {
			d.error = i18n.T("An airfoil with this name already exists.")
		} else {
			d.error = err.Error()
		}
		return
	}
	d.close()
	d.onImported(name)
}

func (d *importDialog) close() {
	d.open = false
	d.file = importFile{}
	d.error = ""
}

func (d *importDialog) Layout(gtx layout.Context) layout.Dimensions {
	if !d.open {
		return layout.Dimensions{}
	}
	style := d.style
	ui.Fill(gtx, style.Palette.Shadow)
	d.form.LayoutModalInputLayer(gtx)
	return ui.Overlay(gtx, 720, style.Palette.Panel, style.Palette.Border, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(ui.HeaderLabel(style, i18n.T("Import airfoil")).Layout),
				layout.Rigid(mutedLabel(style, d.sourceLabel())),
			}
			if d.parsed() {
				children = append(children, d.layoutParsed()...)
			} else {
				children = append(children,
					spacer(12),
					layout.Rigid(ui.Label(style, i18n.T("This file cannot be used as an airfoil:")).Layout),
					layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, translateError(d.file.err))).Layout),
				)
			}
			children = append(children, spacer(16), layout.Rigid(d.layoutButtons))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (d *importDialog) sourceLabel() string {
	if d.file.generated {
		return d.file.source
	}
	return filepath.Base(d.file.path)
}

func (d *importDialog) layoutParsed() []layout.FlexChild {
	style := d.style
	result := d.file.result
	children := []layout.FlexChild{
		spacer(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.ColoredRow(gtx, style.Palette.Window, airfoilPlot(style, result.Airfoil, true, 260).Layout)
		}),
		spacer(8),
	}
	if !d.file.generated {
		children = append(children, layout.Rigid(ui.Label(style, i18n.Tf("Format: %s", result.Format)).Layout))
	}
	children = append(children, layout.Rigid(ui.Label(style, airfoilFacts(result.Airfoil)).Layout))
	for _, note := range result.Notes {
		children = append(children, layout.Rigid(mutedLabel(style, "• "+translateMessage(note))))
	}
	children = append(children,
		spacer(8),
		layout.Rigid(mutedLabel(style, i18n.T("Check the shape: every point is marked. Dents or outliers mean unclean coordinates."))),
		spacer(12),
		layout.Rigid(ui.Label(style, i18n.T("Name")).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.MaxedTextField(&d.nameEditor, i18n.T("Airfoil name"), style, gtx)
		}),
	)
	if d.error != "" {
		children = append(children, spacer(8),
			layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, d.error)).Layout))
	}
	return children
}

func (d *importDialog) layoutButtons(gtx layout.Context) layout.Dimensions {
	style := d.style
	children := []layout.FlexChild{}
	if d.parsed() {
		children = append(children,
			layout.Rigid(ui.IconLink(style, &d.acceptClick, ui.Check, i18n.T("Accept")).Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
		)
	}
	children = append(children, layout.Rigid(ui.IconLink(style, &d.cancelClick, ui.Close, i18n.T("Cancel")).Layout))
	return layout.Flex{}.Layout(gtx, children...)
}

func spacer(height unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: height}.Layout)
}
