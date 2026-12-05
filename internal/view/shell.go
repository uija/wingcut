package view

import (
	"image"
	"log"
	"path/filepath"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/uija/wingcut/internal/airfoil/library"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/style"
	"github.com/uija/wingcut/internal/ui"
	"github.com/uija/wingcut/internal/ui/menu"
)

const sidebarWidth = unit.Dp(130)

// area is one main section of the application, selectable in the sidebar.
type area struct {
	label  string // English source text, translated when rendered
	click  widget.Clickable
	layout ui.Widget
}

// Shell is the root application view.
type Shell struct {
	style       *ui.Style
	config      *config.Config
	closeWindow func()
	invalidate  func()
	menuBar     *menu.Bar
	areas       []*area
	active      *area
	// page replaces the active area while a page opened from the menu is
	// shown. Selecting an area in the sidebar closes it.
	page   ui.Widget
	status string

	library      *library.Library
	airfoils     *airfoilsView
	importDialog *importDialog
	nacaDialog   *nacaDialog
	design       *designView
	setup        *setupView
}

// NewShell constructs the root application view.
func NewShell(cfg *config.Config, closeWindow func(), invalidate func()) *Shell {
	ui.Init()

	style.Style.OriginalShaper = style.Style.Theme.Shaper
	style.Style.OriginalFace = style.Style.Theme.Face
	style.Style.DefaultPalette = style.Style.Palette
	style.Style.Theme.Palette.Bg = style.Style.Palette.Window
	style.Style.Theme.Palette.Fg = style.Style.Palette.Text

	s := &Shell{
		style:       &style.Style,
		config:      cfg,
		closeWindow: closeWindow,
		invalidate:  invalidate,
	}
	s.library = openLibrary()
	s.importDialog = newImportDialog(s.style, s.library, invalidate, s.airfoilImported)
	s.nacaDialog = newNACADialog(s.style, s.importDialog.Review)
	s.airfoils = newAirfoilsView(s.library, s.importDialog.Start, s.nacaDialog.Open)
	s.design = newDesignView(s.style, s.library, cfg, invalidate, s.setStatus)
	s.setup = newSetupView(s.style, cfg, openMachines(), invalidate, s.setStatus)
	s.areas = []*area{
		{label: "Design", layout: s.design.Layout},
		{label: "Setup", layout: s.setup.Layout},
		{label: "Control", layout: placeholder("Control")},
	}
	s.active = s.areas[0]
	s.buildMenu()
	return s
}

// buildMenu creates the menu bar in the current language. It is rebuilt when
// the language changes.
func (s *Shell) buildMenu() {
	s.menuBar = menu.NewBar(s.style, "WINGCUT")
	fileMenu := s.menuBar.AddMenu(i18n.T("File"))
	fileMenu.AddItem(i18n.T("New"), s.inDesign(s.design.New))
	fileMenu.AddItem(i18n.T("Open…"), s.inDesign(s.design.Open))
	fileMenu.AddItem(i18n.T("Save"), s.inDesign(s.design.Save))
	fileMenu.AddItem(i18n.T("Save as…"), s.inDesign(s.design.SaveAs))
	fileMenu.AddSeparator()
	fileMenu.AddItem(i18n.T("Quit"), func() { s.design.Quit(s.closeWindow) })

	if s.library != nil {
		airfoilMenu := s.menuBar.AddMenu(i18n.T("Airfoils"))
		airfoilMenu.AddItem(i18n.T("Library"), s.showAirfoils)
		airfoilMenu.AddItem(i18n.T("Import…"), s.importDialog.Start)
		airfoilMenu.AddItem(i18n.T("NACA generator…"), s.nacaDialog.Open)
	}

	settingsMenu := s.menuBar.AddMenu(i18n.T("Settings"))
	languageMenu := settingsMenu.AddMenu(i18n.T("Language"))
	for _, language := range i18n.Languages() {
		languageMenu.AddItem(language.Name, func() {
			s.setLanguage(language.Code)
		})
	}
}

func openLibrary() *library.Library {
	dir, err := config.Dir()
	if err != nil {
		log.Printf("Unable to open config dir. %v", err)
		return nil
	}
	lib, err := library.Open(filepath.Join(dir, "profiles"))
	if err != nil {
		log.Printf("Unable to open airfoil library. %v", err)
		return nil
	}
	return lib
}

// inDesign wraps a file action so the design area becomes visible.
func (s *Shell) inDesign(action func()) func() {
	return func() {
		s.active = s.areas[0]
		s.page = nil
		action()
	}
}

func (s *Shell) setStatus(text string) {
	s.status = text
	s.invalidate()
}

func (s *Shell) showAirfoils() {
	s.page = s.airfoils.Layout
}

func (s *Shell) airfoilImported(name string) {
	s.airfoils.Refresh()
	s.design.Refresh()
	s.airfoils.Select(name)
	s.showAirfoils()
	s.status = i18n.Tf("Airfoil %q imported.", name)
}

func (s *Shell) setLanguage(code string) {
	if err := i18n.SetLanguage(code); err != nil {
		log.Printf("Unable to set language. %v", err)
		return
	}
	s.config.Language = code
	if err := s.config.Save(); err != nil {
		log.Printf("Unable to save config. %v", err)
	}
	s.buildMenu()
}

// Layout renders the complete application view.
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions {
	paint.Fill(gtx.Ops, s.style.Palette.Window)
	s.update(gtx)
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(s.menuBar.LayoutBar),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(s.layoutSidebar),
						layout.Flexed(1, s.layoutMain),
					)
				}),
				layout.Rigid(s.layoutStatus),
			)
		}),
		layout.Stacked(s.menuBar.LayoutOverlay),
		layout.Expanded(s.nacaDialog.Layout),
		layout.Expanded(s.importDialog.Layout),
	)
}

func (s *Shell) update(gtx layout.Context) {
	s.importDialog.Update(gtx)
	s.nacaDialog.Update(gtx)
	for _, a := range s.areas {
		if a.click.Clicked(gtx) {
			s.active = a
			s.page = nil
		}
	}
	s.airfoils.Update(gtx)
	// Always update the design view: results of file dialogs arrive there,
	// even while another area is shown.
	s.design.Update(gtx)
	// Connection results arrive in the background as well.
	s.setup.Update(gtx)
	s.menuBar.Update(gtx)
}

func (s *Shell) layoutSidebar(gtx layout.Context) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(sidebarWidth), gtx.Constraints.Max.Y))
	ui.Fill(gtx, s.style.Palette.Panel)
	children := make([]layout.FlexChild, 0, len(s.areas)+1)
	children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
	for _, a := range s.areas {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			link := ui.Link(s.style, &a.click, i18n.T(a.label))
			link.Size = 16
			link.FontWeight = font.SemiBold
			if a == s.active && s.page == nil {
				link.TextColor = s.style.Palette.Accent
			} else {
				link.TextColor = s.style.Palette.Muted
			}
			link.Padding[ui.PADDING_TOP] = 16
			link.Padding[ui.PADDING_RIGHT] = 16
			link.Padding[ui.PADDING_BOTTOM] = 8
			link.Padding[ui.PADDING_LEFT] = 16
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, link.Layout)
		}))
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (s *Shell) layoutMain(gtx layout.Context) layout.Dimensions {
	return layout.UniformInset(unit.Dp(ui.PAGE_PADDING)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if s.page != nil {
			return s.page(s.style, gtx)
		}
		return s.active.layout(s.style, gtx)
	})
}

func (s *Shell) layoutStatus(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(30))
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	ui.Fill(gtx, s.style.Palette.Chrome)
	return layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(4)}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			status := s.status
			if status == "" {
				status = i18n.T("Ready")
			}
			return ui.Label(s.style, status).Layout(gtx)
		})
}

// placeholder renders an area that is not implemented yet.
func placeholder(title string) ui.Widget {
	return func(style *ui.Style, gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(ui.PageTitle(style, i18n.T(title), gtx).Layout),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(ui.ColorLabel(style.Palette.Muted,
				ui.Label(style, i18n.Tf("%s is not implemented yet.", i18n.T(title)))).Layout),
		)
	}
}

func openMachines() *machine.Store {
	dir, err := config.Dir()
	if err != nil {
		log.Printf("Unable to open config dir. %v", err)
		return nil
	}
	store, err := machine.Open(filepath.Join(dir, "machines"))
	if err != nil {
		log.Printf("Unable to open the machine profiles. %v", err)
		return nil
	}
	return store
}
