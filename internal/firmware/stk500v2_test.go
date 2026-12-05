package firmware

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
)

// bootloader simulates the STK500v2 bootloader of an Arduino Mega 2560.
type bootloader struct {
	flash     []byte
	signature [3]byte
	corrupt   bool // flip a bit when reading back
	silent    bool // never answer
	started   bool // left the programming mode
	address   int
}

func (b *bootloader) serve(t *testing.T, port io.ReadWriter) {
	// Leftovers of the firmware that ran before the reset.
	port.Write([]byte("Grbl 1.2i ['$' for help]\r\nok\r\n"))
	for {
		header := make([]byte, 5)
		if _, err := io.ReadFull(port, header); err != nil {
			return
		}
		if header[0] != messageStart || header[4] != token {
			t.Errorf("bad header % x", header)
			return
		}
		size := int(header[2])<<8 | int(header[3])
		rest := make([]byte, size+1)
		if _, err := io.ReadFull(port, rest); err != nil {
			return
		}
		if checksum(append(header, rest...)) != 0 {
			t.Errorf("bad checksum")
			return
		}
		if b.silent {
			continue
		}
		answer := b.handle(rest[:size])
		message := []byte{messageStart, header[1], byte(len(answer) >> 8), byte(len(answer)), token}
		message = append(message, answer...)
		port.Write(append(message, checksum(message)))
	}
}

func (b *bootloader) handle(body []byte) []byte {
	switch body[0] {
	case cmdSignOn:
		return append([]byte{cmdSignOn, statusOK, 8}, "AVRISP_2"...)
	case cmdEnterProgmode, cmdLeaveProgmode:
		b.started = body[0] == cmdLeaveProgmode
		return []byte{body[0], statusOK}
	case cmdReadSignature:
		return []byte{body[0], statusOK, b.signature[body[4]], statusOK}
	case cmdLoadAddress:
		b.address = int(uint32(body[1]&0x7F)<<24|uint32(body[2])<<16|uint32(body[3])<<8|uint32(body[4])) * 2
		return []byte{body[0], statusOK}
	case cmdProgramFlash:
		size := int(body[1])<<8 | int(body[2])
		copy(b.flash[b.address:], body[10:10+size])
		b.address += size
		return []byte{body[0], statusOK}
	case cmdReadFlash:
		size := int(body[1])<<8 | int(body[2])
		data := append([]byte{}, b.flash[b.address:b.address+size]...)
		if b.corrupt {
			data[3] ^= 0x10
		}
		b.address += size
		return append(append([]byte{body[0], statusOK}, data...), statusOK)
	}
	return []byte{body[0], 0xC9} // unknown command
}

func flashWith(t *testing.T, b *bootloader, image []byte) error {
	t.Helper()
	app, board := net.Pipe()
	defer app.Close()
	go b.serve(t, board)
	defer board.Close()
	return NewProgrammer(app).Flash(image, nil)
}

func newBootloader() *bootloader {
	return &bootloader{flash: bytes.Repeat([]byte{0xFF}, 256*1024), signature: signature}
}

func TestFlashWritesVerifiesAndStarts(t *testing.T) {
	image, err := Image()
	if err != nil {
		t.Fatal(err)
	}
	b := newBootloader()
	app, board := net.Pipe()
	go b.serve(t, board)
	var shares []float64
	err = NewProgrammer(app).Flash(image, func(share float64) { shares = append(shares, share) })
	app.Close()
	board.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.flash[:len(image)], image) {
		t.Fatal("flash differs from the image")
	}
	if !b.started {
		t.Fatal("firmware not started")
	}
	if len(shares) == 0 || shares[len(shares)-1] != 1 {
		t.Fatalf("progress ends at %v", shares[len(shares)-1])
	}
}

func TestFlashPadsTheLastPage(t *testing.T) {
	b := newBootloader()
	for i := range 300 {
		b.flash[i] = 0 // old firmware
	}
	if err := flashWith(t, b, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.flash[:4], []byte{1, 2, 3, 0xFF}) || b.flash[256] != 0 {
		t.Fatalf("flash starts % x, second page %x", b.flash[:4], b.flash[256])
	}
}

func TestFlashRefusesOtherChips(t *testing.T) {
	b := newBootloader()
	b.signature = [3]byte{0x1E, 0x95, 0x0F} // ATmega328P
	if err := flashWith(t, b, []byte{1}); !errors.Is(err, ErrWrongChip) {
		t.Fatalf("got %v", err)
	}
	if b.flash[0] != 0xFF {
		t.Fatal("wrote to another chip")
	}
}

func TestFlashNoticesBadReadBack(t *testing.T) {
	b := newBootloader()
	b.corrupt = true
	if err := flashWith(t, b, bytes.Repeat([]byte{7}, 600)); !errors.Is(err, ErrVerify) {
		t.Fatalf("got %v", err)
	}
	if b.started {
		t.Fatal("started a broken firmware")
	}
}

func TestFlashWithoutBootloader(t *testing.T) {
	b := newBootloader()
	b.silent = true
	if err := flashWith(t, b, []byte{1}); !errors.Is(err, ErrNoBootloader) {
		t.Fatalf("got %v", err)
	}
}
