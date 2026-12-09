package imgthumb

import (
	"bytes"
	"encoding/binary"
	"image"
	"io"
)

const (
	exifHeaderLen  = 6
	tiffHeaderLen  = 8
	ifdEntryLen    = 12
	exifTagOrient  = 0x0112
	exifTypeShort  = 3
	maxAPP1Payload = 65533
)

// readJPEGOrientation reads the EXIF Orientation tag (1..8) from a JPEG stream.
// Missing or malformed EXIF metadata yields 1 (normal).
func readJPEGOrientation(r io.ReadSeeker) int {
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil || soi[0] != 0xFF || soi[1] != 0xD8 {
		return 1
	}

	var buf [2]byte
	for {
		if _, err := io.ReadFull(r, buf[:1]); err != nil {
			return 1
		}
		if buf[0] != 0xFF {
			return 1
		}
		// Skip fill 0xFF bytes preceding a marker.
		marker := byte(0xFF)
		for marker == 0xFF {
			if _, err := io.ReadFull(r, buf[:1]); err != nil {
				return 1
			}
			marker = buf[0]
		}
		// Stop at end of image, start of scan, or stuffed zero byte.
		if marker == 0xD9 || marker == 0xDA || marker == 0x00 {
			return 1
		}
		// Standalone markers carry no length field.
		if (marker >= 0xD0 && marker <= 0xD8) || marker == 0x01 {
			continue
		}

		if _, err := io.ReadFull(r, buf[:2]); err != nil {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(buf[:2]))
		if segLen < 2 {
			return 1
		}
		payloadLen := segLen - 2

		if marker == 0xE1 && payloadLen >= exifHeaderLen+tiffHeaderLen && payloadLen <= maxAPP1Payload {
			payload := make([]byte, payloadLen)
			if _, err := io.ReadFull(r, payload); err != nil {
				return 1
			}
			if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
				return parseTIFFOrientation(payload[exifHeaderLen:])
			}
			continue
		}

		if _, err := r.Seek(int64(payloadLen), io.SeekCurrent); err != nil {
			return 1
		}
	}
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < tiffHeaderLen {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return 1
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < tiffHeaderLen || ifdOff+2 > len(tiff) {
		return 1
	}
	entries := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	for i := 0; i < entries; i++ {
		off := ifdOff + 2 + i*ifdEntryLen
		if off+ifdEntryLen > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[off : off+2])
		typ := bo.Uint16(tiff[off+2 : off+4])
		cnt := bo.Uint32(tiff[off+4 : off+8])
		if tag == exifTagOrient && typ == exifTypeShort && cnt == 1 {
			orient := int(bo.Uint16(tiff[off+8 : off+10]))
			if orient >= 1 && orient <= 8 {
				return orient
			}
			return 1
		}
	}
	return 1
}

// applyOrientation transforms src according to EXIF Orientation (1..8).
// Intended to run after downscaling so rotation operates on thumbnail dimensions.
func applyOrientation(src *image.RGBA, orientation int) *image.RGBA {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	var dst *image.RGBA
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	for y := 0; y < h; y++ {
		srcRow := y * src.Stride
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			si := srcRow + x*4
			di := dy*dst.Stride + dx*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}
