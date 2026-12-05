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
var Refresh *widget.Icon
var Connect *widget.Icon
var Install *widget.Icon
var Home *widget.Icon
var Stop *widget.Icon
var ArrowUp *widget.Icon
var ArrowDown *widget.Icon
var ArrowLeft *widget.Icon
var ArrowRight *widget.Icon

func Init() {
	Open = loadIcon(icons.FileFolderOpen)
	Save = loadIcon(icons.ContentSave)
	Close = loadIcon(icons.NavigationClose)
	Check = loadIcon(icons.NavigationCheck)
	Help = loadIcon(icons.ActionHelpOutline)
	Add = loadIcon(icons.ContentAdd)
	Refresh = loadIcon(icons.NavigationRefresh)
	Connect = loadIcon(icons.ActionSettingsEthernet)
	Install = loadIcon(icons.ActionSystemUpdateAlt)
	Home = loadIcon(icons.ActionHome)
	Stop = loadIcon(icons.AVStop)
	ArrowUp = loadIcon(icons.NavigationArrowUpward)
	ArrowDown = loadIcon(icons.NavigationArrowDownward)
	ArrowLeft = loadIcon(icons.NavigationArrowBack)
	ArrowRight = loadIcon(icons.NavigationArrowForward)
}
func loadIcon(src []byte) *widget.Icon {
	icon, err := widget.NewIcon(src)
	if err != nil {
		panic("Icon loading failed")
	}
	return icon

}
