package ui

import (
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var Open *widget.Icon
var Save *widget.Icon
var Close *widget.Icon
var Check *widget.Icon
var Help *widget.Icon
var Add *widget.Icon

func Init() {
	Open = loadIcon(icons.FileFolderOpen)
	Save = loadIcon(icons.ContentSave)
	Close = loadIcon(icons.NavigationClose)
	Check = loadIcon(icons.NavigationCheck)
	Help = loadIcon(icons.ActionHelpOutline)
	Add = loadIcon(icons.ContentAdd)
}
func loadIcon(src []byte) *widget.Icon {
	icon, err := widget.NewIcon(src)
	if err != nil {
		panic("Icon loading failed")
	}
	return icon

}
