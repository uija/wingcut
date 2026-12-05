package firmware

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"
)

// The Arduino Mega 2560 bootloader speaks STK500v2. Messages are framed as
//
//	0x1B, sequence, size (2 bytes, big endian), 0x0E, body, checksum
//
// with the checksum being the XOR of all bytes before it.
const (
	messageStart = 0x1B
	token        = 0x0E

	cmdSignOn          = 0x01
	cmdLoadAddress     = 0x06
	cmdEnterProgmode   = 0x10
	cmdLeaveProgmode   = 0x11
	cmdProgramFlash    = 0x13
	cmdReadFlash       = 0x14
	cmdReadSignature   = 0x1B
	statusOK           = 0x00
	pageSize           = 256
	answerTimeout      = time.Second
	signOnTimeout      = 300 * time.Millisecond
	signOnAttempts     = 8
	maxAnswerBodyBytes = pageSize + 16
)

// signature is the device signature of the ATmega2560.
var signature = [3]byte{0x1E, 0x98, 0x01}

var (
	// ErrNoBootloader means no STK500v2 bootloader answered after the reset.
	ErrNoBootloader = errors.New("no bootloader answers")
	// ErrWrongChip means the bootloader runs on another chip than the ATmega2560.
	ErrWrongChip = errors.New("the board is not an Arduino Mega 2560")
	// ErrVerify means the flash content read back differs from the image.
	ErrVerify = errors.New("the firmware read back differs")
)

// Programmer writes an image through the bootloader. The bootloader must
// have been started by a reset just before.
type Programmer struct {
	port     io.ReadWriter
	bytes    chan byte
	sequence byte
}

// NewProgrammer reads from port in the background until the port fails,
// usually because it was closed.
func NewProgrammer(port io.ReadWriter) *Programmer {
	p := &Programmer{port: port, bytes: make(chan byte, 1024)}
	go func() {
		defer close(p.bytes)
		buf := make([]byte, 512)
		for {
			n, err := port.Read(buf)
			for _, b := range buf[:n] {
				// Answers are far smaller than the buffer; dropping on
				// overflow keeps this goroutine from blocking forever
				// once nobody reads any more.
				select {
				case p.bytes <- b:
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return p
}

// Flash writes image to the flash, reads it back and starts it. progress
// gets the share done, 0 to 1.
func (p *Programmer) Flash(image []byte, progress func(float64)) error {
	if err := p.signOn(); err != nil {
		return err
	}
	if _, err := p.call(answerTimeout, cmdEnterProgmode, 0xC8, 0x64, 0x19, 0x20, 0x00, 0x53, 0x03, 0xAC, 0x53, 0x00, 0x00); err != nil {
		return err
	}
	for i := range signature {
		answer, err := p.call(answerTimeout, cmdReadSignature, 0x04, 0x30, 0x00, byte(i), 0x00)
		if err != nil {
			return err
		}
		if len(answer) < 1 || answer[0] != signature[i] {
			return ErrWrongChip
		}
	}
	pages := (len(image) + pageSize - 1) / pageSize
	steps := float64(2 * pages)
	for page := 0; page < pages; page++ {
		data := pageOf(image, page)
		if err := p.loadAddress(page * pageSize); err != nil {
			return err
		}
		body := append([]byte{cmdProgramFlash, pageSize >> 8, pageSize & 0xFF, 0xC1, 0x0A, 0x40, 0x4C, 0x20, 0x00, 0x00}, data...)
		if _, err := p.call(answerTimeout, body...); err != nil {
			return fmt.Errorf("writing at %#x: %w", page*pageSize, err)
		}
		report(progress, float64(page+1)/steps)
	}
	for page := 0; page < pages; page++ {
		if err := p.loadAddress(page * pageSize); err != nil {
			return err
		}
		answer, err := p.call(answerTimeout, cmdReadFlash, pageSize>>8, pageSize&0xFF, 0x20)
		if err != nil {
			return fmt.Errorf("reading at %#x: %w", page*pageSize, err)
		}
		// The data is followed by a second status byte.
		if len(answer) != pageSize+1 || !bytes.Equal(answer[:pageSize], pageOf(image, page)) {
			return fmt.Errorf("%w at %#x", ErrVerify, page*pageSize)
		}
		report(progress, float64(pages+page+1)/steps)
	}
	// Leaving the programming mode starts the new firmware.
	_, err := p.call(answerTimeout, cmdLeaveProgmode, 0x01, 0x01)
	return err
}

func report(progress func(float64), share float64) {
	if progress != nil {
		progress(share)
	}
}

// pageOf returns one flash page of image, padded with erased flash.
func pageOf(image []byte, page int) []byte {
	data := bytes.Repeat([]byte{0xFF}, pageSize)
	copy(data, image[page*pageSize:min(len(image), (page+1)*pageSize)])
	return data
}

// signOn tries a few times: the bootloader needs a moment after the reset.
func (p *Programmer) signOn() error {
	for range signOnAttempts {
		answer, err := p.call(signOnTimeout, cmdSignOn)
		if err == nil && bytes.Contains(answer, []byte("AVRISP_2")) {
			return nil
		}
		p.drain()
	}
	return ErrNoBootloader
}

// loadAddress sets the byte address for the next page. The bootloader
// counts in words; bit 31 marks an extended address, as avrdude sends it.
func (p *Programmer) loadAddress(address int) error {
	word := uint32(address/2) | 0x80000000
	_, err := p.call(answerTimeout, cmdLoadAddress, byte(word>>24), byte(word>>16), byte(word>>8), byte(word))
	return err
}

// call sends body and returns the answer after the command and status byte.
func (p *Programmer) call(timeout time.Duration, body ...byte) ([]byte, error) {
	p.sequence++
	message := []byte{messageStart, p.sequence, byte(len(body) >> 8), byte(len(body)), token}
	message = append(message, body...)
	message = append(message, checksum(message))
	if _, err := p.port.Write(message); err != nil {
		return nil, err
	}
	answer, err := p.receive(timeout)
	if err != nil {
		return nil, err
	}
	if len(answer) < 2 || answer[0] != body[0] {
		return nil, fmt.Errorf("bootloader: unexpected answer to command %#02x", body[0])
	}
	if answer[1] != statusOK {
		return nil, fmt.Errorf("bootloader: command %#02x failed with status %#02x", body[0], answer[1])
	}
	return answer[2:], nil
}

// receive reads one message with the current sequence number. Bytes
// before the start, e.g. from the firmware that ran before the reset, are
// skipped.
func (p *Programmer) receive(timeout time.Duration) ([]byte, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	next := func() (byte, error) {
		select {
		case b, ok := <-p.bytes:
			if !ok {
				return 0, io.ErrUnexpectedEOF
			}
			return b, nil
		case <-deadline.C:
			return 0, ErrNoBootloader
		}
	}
	for {
		b, err := next()
		if err != nil {
			return nil, err
		}
		if b != messageStart {
			continue
		}
		header := []byte{b}
		for range 4 {
			b, err := next()
			if err != nil {
				return nil, err
			}
			header = append(header, b)
		}
		size := int(header[2])<<8 | int(header[3])
		if header[1] != p.sequence || header[4] != token || size > maxAnswerBodyBytes {
			continue
		}
		message := header
		for range size + 1 {
			b, err := next()
			if err != nil {
				return nil, err
			}
			message = append(message, b)
		}
		if checksum(message) != 0 {
			continue
		}
		return message[5 : 5+size], nil
	}
}

// drain drops what has arrived so far.
func (p *Programmer) drain() {
	for {
		select {
		case _, ok := <-p.bytes:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func checksum(data []byte) byte {
	var sum byte
	for _, b := range data {
		sum ^= b
	}
	return sum
}
