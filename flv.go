package main

import (
	"encoding/binary"
	"io"
)

// A network read can end in the middle of an AVC/AAC tag when the user presses Stop.
// Only expose complete tags to the MP4 muxer. Reuse the buffer across frames.
type flvReader struct {
	src          io.Reader
	header       bool
	buf, pending []byte
}

func (f *flvReader) Read(p []byte) (int, error) {
	if len(f.pending) == 0 {
		var h [11]byte
		n := 11
		if !f.header {
			n = 9
		}
		if _, err := io.ReadFull(f.src, h[:n]); err != nil {
			return 0, io.EOF
		}
		length := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		if !f.header {
			if string(h[:3]) != "FLV" {
				return 0, io.ErrUnexpectedEOF
			}
			length = int(binary.BigEndian.Uint32(h[5:9])) - 9
		}
		if length < 0 || length > 8<<20 {
			return 0, io.ErrUnexpectedEOF
		}
		total := n + length + 4
		if cap(f.buf) < total {
			f.buf = make([]byte, total)
		}
		block := f.buf[:total]
		copy(block, h[:n])
		if _, err := io.ReadFull(f.src, block[n:]); err != nil {
			return 0, io.EOF
		}
		f.pending = block
		f.header = true
	}
	n := copy(p, f.pending)
	f.pending = f.pending[n:]
	return n, nil
}
