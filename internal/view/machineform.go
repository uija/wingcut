package view

import (
	"fmt"
	"log"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ncruces/zenity"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/machine"
	"github.com/uija/wingcut/internal/ui"
)

const axisCellWidth = 120

// loadProfiles reads the machine profiles and selects the active one. With
// no profile yet, it offers one with starting values, saved on the first
// change.
func (v *setupView) loadProfiles() {
	if v.store == nil {
		return
	}
	profiles, err := v.store.List()
	if err != nil {
		log.Printf("Unable to read all machine profiles. %v", err)
	}
	if len(profiles) == 0 {
		profiles = append(profiles, machine.New(i18n.T("Machine")))
	}
	v.profiles = profiles
	v.profile = profiles[0]
	for _, p := range profiles {
		if p.ID() == v.config.Machine {
			v.profile = p
		}
	}
	v.rememberProfile()
}

// rememberProfile makes the selected profile the active one in the config.
func (v *setupView) rememberProfile() {
	if v.profile.ID() == "" || v.config.Machine == v.profile.ID() {
		return
	}
	v.config.Machine = v.profile.ID()
	if err := v.config.Save(); err != nil {
		log.Printf("Unable to save config. %v", err)
	}
}

// profileFields registers the fields of the selected profile.
func (v *setupView) profileFields(fs *fieldSet) {
	if v.profile == nil {
		return
	}
	p := v.profile
	ids := make([]string, len(v.profiles))
	names := make([]string, len(v.profiles))
	for i, other := range v.profiles {
		ids[i], names[i] = other.ID(), other.Name
	}
	v.profileSelect = fs.choice("profile", "Profile", ids, names, true, p.ID(), v.selectProfile)
	v.profileSelect.width = 300
	fs.form.AddButton("new_profile", &v.newProfile, v.addProfile)
	fs.form.AddButton("delete_profile", &v.deleteProfile, v.askDeleteProfile)
	fs.form.SetVisibleFunc("delete_profile", func() bool { return len(v.profiles) > 1 })

	v.nameEditor.SingleLine = true
	v.nameEditor.SetText(p.Name)
	fs.form.AddEditor("profile_name", &v.nameEditor, func(event widget.EditorEvent) {
		if _, ok := event.(widget.ChangeEvent); ok && v.nameEditor.Text() != p.Name {
			p.Name = v.nameEditor.Text()
			v.renamed()
			v.saveProfile()
		}
	})

	// Row by row, so Tab moves from X to V and then to the next value.
	v.axisCells = map[string]*[4]field{}
	noLabel := ""
	for _, row := range []string{"travel", "steps", "rate", "acceleration"} {
		cells := new([4]field)
		for i := range p.Axes {
			a := &p.Axes[i]
			value := map[string]*float64{"travel": &a.Travel, "steps": &a.StepsPerMM, "rate": &a.MaxRate, "acceleration": &a.Acceleration}[row]
			cells[i] = fs.number(fmt.Sprintf("%s_%d", row, i), noLabel, noLabel, value, v.saveProfile)
		}
		v.axisCells[row] = cells
	}
	inputs := make([]string, len(machine.LimitInputs))
	inputLabels := slices.Clone(machine.LimitInputs)
	inputLabels[0] = i18n.T("none")
	for i := range inputs {
		inputs[i] = strconv.Itoa(i)
	}
	for _, row := range []string{"invert", "limit_input", "normally_closed"} {
		cells := new([4]field)
		for i := range p.Axes {
			a := &p.Axes[i]
			key := fmt.Sprintf("%s_%d", row, i)
			switch row {
			case "invert":
				cells[i] = fs.check(key, noLabel, &a.Invert, v.saveProfile)
			case "normally_closed":
				cells[i] = fs.check(key, noLabel, &a.NormallyClosed, v.limitsChanged)
			case "limit_input":
				choice := fs.choice(key, noLabel, inputs, inputLabels, true, strconv.Itoa(a.LimitInput), func(value string) {
					a.LimitInput, _ = strconv.Atoi(value)
					v.limitsChanged()
				})
				choice.width = axisCellWidth
				cells[i] = choice
			}
		}
		v.axisCells[row] = cells
	}

	fs.number("portal_distance", "Distance between the towers", "mm", &p.PortalDistance, v.saveProfile)
	wires := make([]string, len(machine.Wires))
	for i, w := range machine.Wires {
		wires[i] = string(w)
	}
	fs.choice("wire", "Wire control", wires, []string{"Manual", "On/Off", "PWM"}, false, string(p.Wire), func(value string) {
		p.Wire = machine.Wire(value)
		v.saveProfile()
	})
	fs.number("heat_up", "Heat-up time", "s", &p.HeatUp, v.saveProfile)
	fs.form.SetVisibleFunc("heat_up", func() bool { return p.Wire == machine.WireManual })
	fs.number("homing_seek", "Homing speed", "mm/min", &p.HomingSeek, v.saveProfile)
	fs.number("homing_feed", "Homing speed at the switch", "mm/min", &p.HomingFeed, v.saveProfile)
	fs.number("homing_pulloff", "Distance back from the switch", "mm", &p.HomingPulloff, v.saveProfile)
}

func (v *setupView) saveProfile() {
	unsaved := v.profile.ID() == ""
	if err := v.store.Save(v.profile); err != nil {
		v.setStatus(i18n.Tf("Unable to save the machine profile: %v", err))
		return
	}
	if unsaved {
		// The profile got its ID with the first save.
		for i, id := range v.profileSelect.values {
			if id == "" {
				v.profileSelect.values[i] = v.profile.ID()
			}
		}
		v.rememberProfile()
	}
}

// renamed shows the new name in the profile choice.
func (v *setupView) renamed() {
	f := v.profileSelect
	for i, id := range f.values {
		if id == v.profile.ID() {
			f.labels[i] = v.profile.Name
		}
	}
	f.box.SetOptions(f.translatedLabels())
}

func (v *setupView) selectProfile(id string) {
	for _, p := range v.profiles {
		if p.ID() == id && p != v.profile {
			v.profile = p
			v.rememberProfile()
			v.buildFields()
		}
	}
}

func (v *setupView) addProfile() {
	if v.profile != nil && v.profile.ID() == "" {
		// Keep the starting profile, which is saved on the first change.
		v.saveProfile()
	}
	p := machine.New(machine.FreeName(v.profiles, i18n.T("Machine")))
	if err := v.store.Save(p); err != nil {
		v.setStatus(i18n.Tf("Unable to save the machine profile: %v", err))
		return
	}
	v.profiles = append(v.profiles, p)
	v.profile = p
	v.rememberProfile()
	v.buildFields()
	v.setStatus(i18n.Tf("Machine profile %q created.", p.Name))
}

func (v *setupView) askDeleteProfile() {
	p := v.profile
	go func() {
		err := zenity.Question(i18n.Tf("Delete the machine profile %q?", p.Name),
			zenity.Title("WingCut"), zenity.OKLabel(i18n.T("Delete")), zenity.CancelLabel(i18n.T("Cancel")))
		if err == nil {
			v.actions <- func() { v.removeProfile(p) }
			v.invalidate()
		}
	}()
}

func (v *setupView) removeProfile(p *machine.Profile) {
	if len(v.profiles) < 2 {
		return
	}
	if err := v.store.Delete(p); err != nil {
		v.setStatus(i18n.Tf("Unable to delete the machine profile: %v", err))
		return
	}
	v.profiles = slices.DeleteFunc(v.profiles, func(other *machine.Profile) bool { return other == p })
	v.profile = v.profiles[0]
	v.rememberProfile()
	v.buildFields()
	v.setStatus(i18n.Tf("Machine profile %q deleted.", p.Name))
}

// profileRows lays out the profile section.
func (v *setupView) profileRows(style *ui.Style) []layout.FlexChild {
	if v.profile == nil {
		return []layout.FlexChild{layout.Rigid(mutedLabel(style, i18n.T("The machine profiles are not available.")))}
	}
	children := v.fields.rows(style, "profile")
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		links := []layout.FlexChild{layout.Rigid(ui.IconLink(style, &v.newProfile, ui.Add, i18n.T("New profile")).Layout)}
		if v.fields.form.IsVisible("delete_profile") {
			links = append(links, layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
				layout.Rigid(ui.IconLink(style, &v.deleteProfile, ui.Close, i18n.T("Delete profile")).Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, links...)
	}), spacer(8))
	children = append(children, v.labeledRow(style, i18n.T("Name"), func(gtx layout.Context) layout.Dimensions {
		return ui.TextFieldSized(&v.nameEditor, i18n.T("Name of the machine"), 300, style, gtx)
	}))
	children = append(children, spacer(8), v.axisHeader(style))
	for _, row := range []struct{ key, label string }{
		{"travel", i18n.T("Travel (mm)")},
		{"steps", i18n.T("Steps/mm")},
		{"rate", i18n.T("Max. speed (mm/min)")},
		{"acceleration", i18n.T("Acceleration (mm/s²)")},
		{"invert", i18n.T("Reverse direction")},
		{"limit_input", i18n.T("Limit switch input")},
		{"normally_closed", i18n.T("Normally closed switch")},
	} {
		children = append(children, v.axisRow(style, row.label, v.axisCells[row.key]))
	}
	children = append(children, spacer(8))
	children = append(children, v.fields.rows(style, "portal_distance", "wire", "heat_up")...)
	children = append(children, spacer(8), layout.Rigid(ui.HeaderLabel(style, i18n.T("Homing")).Layout))
	children = append(children, v.fields.rows(style, "homing_seek", "homing_feed", "homing_pulloff")...)
	return children
}

// labeledRow lays out content after a label in the width of field labels.
func (v *setupView) labeledRow(style *ui.Style, label string, content layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(fieldLabelWidth)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return ui.Label(style, label).Layout(gtx)
				}),
				layout.Rigid(content),
			)
		})
	})
}

// axisHeader names the axis columns.
func (v *setupView) axisHeader(style *ui.Style) layout.FlexChild {
	towers := []string{i18n.T("left, horizontal"), i18n.T("left, vertical"), i18n.T("right, horizontal"), i18n.T("right, vertical")}
	return v.labeledRow(style, "", func(gtx layout.Context) layout.Dimensions {
		var cells []layout.FlexChild
		for i, name := range machine.AxisNames {
			cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(axisCellWidth + 12)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(ui.HeaderLabel(style, string(name)).Layout),
					layout.Rigid(mutedLabel(style, towers[i])))
			}))
		}
		return layout.Flex{}.Layout(gtx, cells...)
	})
}

// axisRow lays out one value for the four axes.
func (v *setupView) axisRow(style *ui.Style, label string, cells *[4]field) layout.FlexChild {
	return v.labeledRow(style, label, func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		invalid := false
		for _, cell := range cells {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(axisCellWidth + 12)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				if n, ok := cell.(*numberField); ok {
					column := gtx.Constraints.Max.X
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, gtx.Dp(axisCellWidth)
					dims := ui.TextFieldSized(&n.editor, "", axisCellWidth, style, gtx)
					dims.Size.X = column
					return dims
				}
				return cell.layout(style, gtx)
			}))
			if n, ok := cell.(*numberField); ok && n.invalid {
				invalid = true
			}
		}
		if invalid {
			children = append(children, layout.Rigid(ui.ColorLabel(style.Palette.No, ui.Label(style, i18n.T("not a number"))).Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// limitsChanged saves the profile and, while connected, writes the limit
// switch settings at once, so the live display of the switches follows.
func (v *setupView) limitsChanged() {
	v.saveProfile()
	if !v.canMove() {
		return
	}
	conn, settings := v.conn, v.profile.LimitSettings()
	go func() {
		if _, err := conn.Apply(settings); err != nil {
			v.actions <- func() { v.setStatus(motionProblem(err)) }
			v.invalidate()
		}
	}()
}
