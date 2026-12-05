package grbl

import (
	"fmt"
	"sort"
	"strings"

	"go.bug.st/serial/enumerator"
)

// Port is a serial port to choose from.
type Port struct {
	Name  string
	Label string // name plus the device, if known
	USB   bool
}

// knownDevices maps USB VID:PID to boards and adapters found on RAMPS
// setups.
var knownDevices = map[string]string{
	"2341:0042": "Arduino Mega 2560",
	"2341:0010": "Arduino Mega 2560",
	"2a03:0042": "Arduino Mega 2560",
	"1a86:7523": "CH340",
	"0403:6001": "FTDI",
	"10c4:ea60": "CP210x",
}

// Ports lists the serial ports, USB ports first.
func Ports() ([]Port, error) {
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	ports := make([]Port, 0, len(details))
	for _, d := range details {
		p := Port{Name: d.Name, Label: d.Name, USB: d.IsUSB}
		if d.IsUSB {
			id := strings.ToLower(d.VID + ":" + d.PID)
			device := knownDevices[id]
			if device == "" {
				device = d.Product
			}
			if device == "" {
				device = "USB " + id
			}
			p.Label = fmt.Sprintf("%s (%s)", d.Name, device)
		}
		ports = append(ports, p)
	}
	sort.SliceStable(ports, func(a, b int) bool { return ports[a].USB && !ports[b].USB })
	return ports, nil
}
