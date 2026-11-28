package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

func applyJPEGOrientation(source image.Image, data []byte) image.Image {
	orientation := jpegOrientation(data)
	if orientation <= 1 {
		return source
	}
	return orientedImage{Image: source, orientation: orientation}
}

func jpegOrientation(data []byte) uint16 {
	// Scan JPEG segments before the first scan. EXIF is stored in APP1
	// alongside other optional APP1 data such as XMP.
	for data = data[2:]; len(data) >= 4 && data[0] == 0xff; {
		if data[1] == 0xff {
			data = data[1:]
			continue
		}
		if data[1] == 0xda || data[1] == 0xd9 {
			break
		}
		size := int(binary.BigEndian.Uint16(data[2:4]))
		if size < 2 || size > len(data)-2 {
			break
		}
		if data[1] == 0xe1 {
			if tiff, ok := bytes.CutPrefix(data[4:2+size], []byte("Exif\x00\x00")); ok {
				return tiffOrientation(tiff)
			}
		}
		data = data[2+size:]
	}
	return 1
}

func tiffOrientation(data []byte) uint16 {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := order.Uint32(data[4:8])
	if order.Uint16(data[2:4]) != 42 || offset < 8 || uint64(offset) > uint64(len(data)-2) {
		return 1
	}
	directory := data[offset:]
	count := int(order.Uint16(directory[:2]))
	entries := directory[2:]
	for i := 0; i < count && len(entries) >= 12; i++ {
		entry := entries[:12]
		if order.Uint16(entry[:2]) == 0x0112 && order.Uint16(entry[2:4]) == 3 && order.Uint32(entry[4:8]) == 1 {
			orientation := order.Uint16(entry[8:10])
			if orientation >= 1 && orientation <= 8 {
				return orientation
			}
			break
		}
		entries = entries[12:]
	}
	return 1
}

// orientedImage maps display coordinates to the stored pixels without
// allocating a second copy of the full-resolution JPEG.
type orientedImage struct {
	image.Image
	orientation uint16
}

func (img orientedImage) Bounds() image.Rectangle {
	bounds := img.Image.Bounds()
	if img.orientation >= 5 {
		return image.Rect(0, 0, bounds.Dy(), bounds.Dx())
	}
	return image.Rect(0, 0, bounds.Dx(), bounds.Dy())
}

func (img orientedImage) At(x, y int) color.Color {
	bounds := img.Image.Bounds()
	w, h := bounds.Dx()-1, bounds.Dy()-1
	switch img.orientation {
	case 2:
		x = w - x
	case 3:
		x, y = w-x, h-y
	case 4:
		y = h - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-x
	case 7:
		x, y = w-y, h-x
	case 8:
		x, y = w-y, x
	}
	return img.Image.At(bounds.Min.X+x, bounds.Min.Y+y)
}
