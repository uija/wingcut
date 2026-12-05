package firmware

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
)

// maxImage is the flash the Mega 2560 bootloader leaves for programs.
const maxImage = 256*1024 - 8*1024

// ParseHex reads an Intel HEX file into a flash image starting at 0.
func ParseHex(data []byte) ([]byte, error) {
	var image []byte
	base := 0
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for number := 1; scanner.Scan(); number++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, ":") {
			return nil, fmt.Errorf("line %d: no record", number)
		}
		record, err := hex.DecodeString(line[1:])
		if err != nil || len(record) < 5 || len(record) != int(record[0])+5 {
			return nil, fmt.Errorf("line %d: malformed record", number)
		}
		var sum byte
		for _, b := range record {
			sum += b
		}
		if sum != 0 {
			return nil, fmt.Errorf("line %d: checksum mismatch", number)
		}
		length, payload := int(record[0]), record[4:len(record)-1]
		address := int(record[1])<<8 | int(record[2])
		switch record[3] {
		case 0x00: // data
			end := base + address + length
			if end > maxImage {
				return nil, fmt.Errorf("line %d: image larger than the flash", number)
			}
			if end > len(image) {
				grown := make([]byte, end)
				for i := range grown {
					grown[i] = 0xFF // erased flash
				}
				copy(grown, image)
				image = grown
			}
			copy(image[base+address:], payload)
		case 0x01: // end of file
			return image, nil
		case 0x02: // extended segment address
			if length != 2 {
				return nil, fmt.Errorf("line %d: malformed segment address", number)
			}
			base = (int(payload[0])<<8 | int(payload[1])) << 4
		case 0x04: // extended linear address
			if length != 2 {
				return nil, fmt.Errorf("line %d: malformed linear address", number)
			}
			base = (int(payload[0])<<8 | int(payload[1])) << 16
		case 0x03, 0x05: // start addresses, not needed for flashing
		default:
			return nil, fmt.Errorf("line %d: unknown record type %d", number, record[3])
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("no end of file record")
}
