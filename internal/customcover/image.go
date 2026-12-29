package customcover

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/drzero42/nexorious/internal/apierror"
)

const (
	// MaxUploadBytes is the largest image file accepted.
	MaxUploadBytes      = 10 << 20
	maxUploadBytesLabel = "10 MB"

	// The largest image decoded. The limits bound memory, since a file of a few
	// kilobytes can claim billions of pixels, and the container images' default
	// limit is 384 MiB. A phone's 24 megapixel photo passes. A progressive JPEG
	// or a 16-bit PNG takes several times the memory per pixel, so it may have
	// fewer. Scaling needs a buffer as long as the image's height.
	maxSide             = 10_000
	maxMegapixels       = 25
	maxCostlyMegapixels = 13

	// The box a stored cover fits in.
	maxWidth  = 600
	maxHeight = 900

	jpegQuality = 85
)

// ErrTooLarge refuses a file over MaxUploadBytes.
func ErrTooLarge() error {
	return apierror.New(apierror.FileTooLarge, apierror.P("size", maxUploadBytesLabel))
}

// errTooManyPixels refuses an image with a side over maxSide or more than
// megapixels in all.
func errTooManyPixels(megapixels int) error {
	return apierror.New(apierror.CoverImageDimensions,
		apierror.P("side", maxSide), apierror.P("megapixels", megapixels))
}

// decoding is held while an image is decoded and scaled, one at a time: a
// large one takes some hundred megabytes.
var decoding = make(chan struct{}, 1)

// Process reads an uploaded image and returns the cover to store: turned as
// its EXIF data says, shrunk to fit 600×900, and encoded as a JPEG with no
// metadata. A file it refuses gives a coded error (internal/apierror).
func Process(ctx context.Context, r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}
	if len(data) > MaxUploadBytes {
		return nil, ErrTooLarge()
	}

	var decodeConfig func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	orientation, megapixels := 1, maxMegapixels
	switch http.DetectContentType(data) {
	case "image/jpeg":
		decodeConfig, decode = jpeg.DecodeConfig, jpeg.Decode
		info := readJPEGInfo(data)
		orientation = exifOrientation(info.exif)
		if info.progressive {
			megapixels = maxCostlyMegapixels
		}
	case "image/png":
		decodeConfig, decode = png.DecodeConfig, png.Decode
	case "image/webp":
		if animated(data) {
			return nil, apierror.New(apierror.AnimatedCoverImage)
		}
		decodeConfig, decode = webp.DecodeConfig, webp.Decode
		orientation = exifOrientation(webpChunk(data, "EXIF"))
	default:
		return nil, apierror.New(apierror.UnsupportedCoverImage)
	}

	cfg, err := decodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, apierror.New(apierror.UnreadableCoverImage)
	}
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		megapixels = maxCostlyMegapixels
	}
	if cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > megapixels*1_000_000 {
		return nil, errTooManyPixels(megapixels)
	}

	select {
	case decoding <- struct{}{}:
		defer func() { <-decoding }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, apierror.New(apierror.UnreadableCoverImage)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, orient(shrink(img, orientation >= 5), orientation), &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode cover: %w", err)
	}
	return out.Bytes(), nil
}

// shrink returns img on white, since a JPEG has no transparency, scaled down
// to fit the cover's box. sideways says the image is still to be turned a
// quarter, so it must fit the box turned the same way.
func shrink(img image.Image, sideways bool) *image.RGBA {
	boxW, boxH := maxWidth, maxHeight
	if sideways {
		boxW, boxH = boxH, boxW
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > boxW || h > boxH {
		if w*boxH > h*boxW {
			w, h = boxW, max(1, h*boxW/w)
		} else {
			w, h = max(1, w*boxH/h), boxH
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

// orient turns and mirrors src as an EXIF orientation (1–8) asks.
func orient(src *image.RGBA, orientation int) *image.RGBA {
	if orientation == 1 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	}
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}
	return dst
}

var exifHeader = []byte("Exif\x00\x00")

// jpegInfo is what the segments before a JPEG's image data say of it.
type jpegInfo struct {
	exif        []byte // nil when it has none
	progressive bool
}

func readJPEGInfo(data []byte) jpegInfo {
	const (
		progressiveFrame = 0xc2
		app1             = 0xe1
		startOfScan      = 0xda
	)
	var info jpegInfo
	for p := data[2:]; len(p) >= 4 && p[0] == 0xff && p[1] != startOfScan; {
		if p[1] == 0xff { // fill byte before a marker
			p = p[1:]
			continue
		}
		n := int(binary.BigEndian.Uint16(p[2:])) + 2
		if n < 4 || n > len(p) {
			return info
		}
		switch p[1] {
		case progressiveFrame:
			info.progressive = true
		case app1:
			if body, ok := bytes.CutPrefix(p[4:n], exifHeader); ok && info.exif == nil {
				info.exif = body
			}
		}
		p = p[n:]
	}
	return info
}

// webpChunk returns the content of the WebP's first chunk with the given
// four-letter name, or nil when it has none.
func webpChunk(data []byte, name string) []byte {
	for p := data[12:]; len(p) >= 8; {
		size := int64(binary.LittleEndian.Uint32(p[4:]))
		if size > int64(len(p)-8) {
			return nil
		}
		if string(p[:4]) == name {
			return p[8 : 8+size]
		}
		p = p[min(8+size+size%2, int64(len(p))):]
	}
	return nil
}

// animated reports whether a WebP's extended header says it is animated.
func animated(data []byte) bool {
	const animationFlag = 0x02
	h := webpChunk(data, "VP8X")
	return len(h) > 0 && h[0]&animationFlag != 0
}

// exifOrientation reads the orientation (1–8) from EXIF data. Anything
// missing or malformed reads as 1, upright.
func exifOrientation(exif []byte) int {
	exif = bytes.TrimPrefix(exif, exifHeader) // some WebP files keep it
	if len(exif) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(exif[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	const (
		orientationTag = 0x0112
		entrySize      = 12
	)
	ifd := int64(order.Uint32(exif[4:]))
	if ifd+2 > int64(len(exif)) {
		return 1
	}
	entries := exif[ifd+2:]
	for range order.Uint16(exif[ifd:]) {
		if len(entries) < entrySize {
			return 1
		}
		if order.Uint16(entries) == orientationTag {
			if v := order.Uint16(entries[8:]); v >= 1 && v <= 8 {
				return int(v)
			}
			return 1
		}
		entries = entries[entrySize:]
	}
	return 1
}
