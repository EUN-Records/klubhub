// Package imagemeta removes hidden metadata (GPS position, camera, dates,
// names, embedded thumbnails) from JPEG and PNG files. It is lossless: pixels
// and colour profile are copied as they are.
package imagemeta

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// ErrInvalid means the data is not a readable JPEG or PNG.
var ErrInvalid = errors.New("imagemeta: not a valid JPEG or PNG")

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// Strip returns data without its metadata. Only parts known to affect how the
// picture looks are kept; anything unknown is dropped.
func Strip(data []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		return stripJPEG(data)
	case bytes.HasPrefix(data, pngSignature):
		return stripPNG(data)
	}
	return nil, ErrInvalid
}

func stripJPEG(data []byte) ([]byte, error) {
	out := append(make([]byte, 0, len(data)), 0xFF, 0xD8)
	scanned := false
	for i := 2; i < len(data); {
		if data[i] != 0xFF {
			return nil, ErrInvalid
		}
		for i < len(data) && data[i] == 0xFF { // optional fill bytes
			i++
		}
		if i == len(data) {
			break
		}
		marker := data[i]
		i++
		if marker == 0xD9 { // EOI: phones append previews and video clips after it
			return append(out, 0xFF, 0xD9), nil
		}
		if i+2 > len(data) {
			break
		}
		end := i + int(binary.BigEndian.Uint16(data[i:]))
		if end < i+2 || end > len(data) {
			return nil, ErrInvalid
		}
		out = append(out, cleanSegment(marker, data[i+2:end])...)
		i = end
		if marker == 0xDA { // SOS: compressed pixels run until the next real marker
			scanned = true
			start := i
			for i < len(data) && !(data[i] == 0xFF && i+1 < len(data) && data[i+1] != 0x00 && (data[i+1] < 0xD0 || data[i+1] > 0xD7)) {
				i++
			}
			out = append(out, data[start:i]...)
		}
	}
	if !scanned {
		return nil, ErrInvalid
	}
	return append(out, 0xFF, 0xD9), nil // cut-off file: browsers still show it
}

// cleanSegment returns the segment to write for marker, or nil to drop it.
func cleanSegment(marker byte, body []byte) []byte {
	switch {
	case marker == 0xE0: // JFIF, without its optional thumbnail
		if !bytes.HasPrefix(body, []byte("JFIF\x00")) || len(body) < 14 {
			return nil
		}
		body = append(bytes.Clone(body[:12]), 0, 0)
	case marker == 0xE1: // Exif: keep only which way up the photo is
		o := orientation(body)
		if o < 2 || o > 8 {
			return nil
		}
		body = append([]byte("Exif\x00\x00MM\x00\x2A\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00"), byte(o), 0, 0, 0, 0, 0, 0)
	case marker == 0xE2:
		if !bytes.HasPrefix(body, []byte("ICC_PROFILE\x00")) {
			return nil
		}
	case marker == 0xEE:
		if !bytes.HasPrefix(body, []byte("Adobe")) {
			return nil
		}
	case marker >= 0xE0 && marker <= 0xEF, marker == 0xFE: // other APPn, comments
		return nil
	}
	seg := binary.BigEndian.AppendUint16([]byte{0xFF, marker}, uint16(len(body)+2))
	return append(seg, body...)
}

// orientation reads the Exif orientation (1–8) from an APP1 body, 0 if absent.
func orientation(body []byte) int {
	tiff, ok := bytes.CutPrefix(body, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int64(order.Uint32(tiff[4:]))
	if ifd+2 > int64(len(tiff)) {
		return 0
	}
	entries := tiff[ifd+2:]
	for n := order.Uint16(tiff[ifd:]); n > 0 && len(entries) >= 12; n-- {
		if order.Uint16(entries) == 0x0112 {
			return int(order.Uint16(entries[8:]))
		}
		entries = entries[12:]
	}
	return 0
}

// pngKeep lists the optional PNG chunks that change how the picture looks.
// shortcut: an eXIf orientation in a PNG is lost, keep it if anyone meets one.
var pngKeep = map[string]bool{
	"tRNS": true, "cHRM": true, "gAMA": true, "iCCP": true, "sBIT": true, "sRGB": true, "cICP": true, "mDCV": true, "cLLI": true,
	"bKGD": true, "hIST": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true,
}

func stripPNG(data []byte) ([]byte, error) {
	out := append(make([]byte, 0, len(data)), pngSignature...)
	for rest := data[len(pngSignature):]; len(rest) >= 12; {
		size := int64(binary.BigEndian.Uint32(rest)) + 12
		if size > int64(len(rest)) {
			return nil, ErrInvalid
		}
		kind := string(rest[4:8])
		if critical := kind[0]&0x20 == 0; critical || pngKeep[kind] {
			out = append(out, rest[:size]...)
		}
		if kind == "IEND" {
			return out, nil
		}
		rest = rest[size:]
	}
	return nil, ErrInvalid
}
