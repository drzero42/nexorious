package customcover_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/customcover"
)

var (
	red  = color.RGBA{R: 255, A: 255}
	blue = color.RGBA{B: 255, A: 255}
)

// leftRed is a w×h image, red in its left half and blue in its right.
func leftRed(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.Set(x, y, red)
			} else {
				img.Set(x, y, blue)
			}
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// exifJPEG is img as a JPEG with an EXIF segment naming orientation.
func exifJPEG(t *testing.T, img image.Image, orientation uint16) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	exif = binary.BigEndian.AppendUint16(exif, orientation)
	exif = append(exif, 0, 0, 0, 0, 0, 0)
	seg := []byte{0xff, 0xe1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(exif)+2))
	seg = append(seg, exif...)
	return append(append(append([]byte{}, b.Bytes()[:2]...), seg...), b.Bytes()[2:]...)
}

// hugeJPEG is the start of a JPEG that claims w×h pixels and has none.
func hugeJPEG(progressive bool, w, h uint16) []byte {
	frame := byte(0xc0)
	if progressive {
		frame = 0xc2
	}
	out := []byte{0xff, 0xd8, 0xff, frame, 0, 11, 8}
	out = binary.BigEndian.AppendUint16(out, h)
	out = binary.BigEndian.AppendUint16(out, w)
	return append(out, 1, 1, 0x11, 0, 0xff, 0xda, 0, 2)
}

// hugePNG is the start of a PNG that claims w×h pixels of the given bit depth
// and has none.
func hugePNG(depth byte, w, h uint32) []byte {
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, depth, 6, 0, 0, 0)
	out := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d")
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

// webp1x1 is a lossless 1×1 WebP.
func webp1x1(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// animatedWebP is the header of an animated WebP.
func animatedWebP() []byte {
	return []byte("RIFF\x24\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00ANIM\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00")
}

func process(t *testing.T, in []byte) image.Image {
	t.Helper()
	out, err := customcover.Process(t.Context(), bytes.NewReader(in))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("the result is not a JPEG: %v", err)
	}
	return img
}

func isRed(c color.Color) bool {
	r, _, b, _ := c.RGBA()
	return r > 0xc000 && b < 0x4000
}

func TestProcess_ShrinksToFitAndNeverEnlarges(t *testing.T) {
	for _, tc := range []struct{ w, h, wantW, wantH int }{
		{1200, 1800, 600, 900},
		{1200, 600, 600, 300},
		{500, 1800, 250, 900},
		{100, 50, 100, 50},
		{3000, 1, 600, 1},
	} {
		got := process(t, encodePNG(t, leftRed(tc.w, tc.h))).Bounds().Size()
		if got != image.Pt(tc.wantW, tc.wantH) {
			t.Errorf("%d×%d became %v, want %d×%d", tc.w, tc.h, got, tc.wantW, tc.wantH)
		}
	}
}

func TestProcess_AppliesEXIFRotationAndDropsMetadata(t *testing.T) {
	// The red left half ends up where each orientation puts it.
	for orientation, redAt := range map[uint16]image.Point{
		1: {5, 20}, 2: {75, 20}, 3: {75, 20}, 4: {5, 20},
		5: {20, 5}, 6: {20, 5}, 7: {20, 75}, 8: {20, 75},
	} {
		in := exifJPEG(t, leftRed(80, 40), orientation)
		img := process(t, in)
		want := image.Pt(80, 40)
		if orientation >= 5 {
			want = image.Pt(40, 80)
		}
		if got := img.Bounds().Size(); got != want {
			t.Errorf("orientation %d: size %v, want %v", orientation, got, want)
			continue
		}
		if !isRed(img.At(redAt.X, redAt.Y)) || isRed(img.At(want.X-1-redAt.X, want.Y-1-redAt.Y)) {
			t.Errorf("orientation %d: the image is turned the wrong way", orientation)
		}
		out, err := customcover.Process(t.Context(), bytes.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte("Exif")) {
			t.Errorf("orientation %d: the result still has EXIF data", orientation)
		}
	}
}

// A rotated photo is fitted as it is seen, not as its pixels are stored.
func TestProcess_FitsTheRotatedImage(t *testing.T) {
	if got := process(t, exifJPEG(t, leftRed(1800, 1200), 6)).Bounds().Size(); got != image.Pt(600, 900) {
		t.Errorf("size = %v, want 600×900", got)
	}
}

func TestProcess_AcceptsWebP(t *testing.T) {
	if got := process(t, webp1x1(t)).Bounds().Size(); got != image.Pt(1, 1) {
		t.Errorf("size = %v, want 1×1", got)
	}
}

func TestProcess_Refuses(t *testing.T) {
	whole := encodePNG(t, leftRed(100, 100))
	tooManyPixels := func(megapixels int) error {
		return apierror.New(apierror.CoverImageDimensions, apierror.P("side", 10000), apierror.P("megapixels", megapixels))
	}
	for name, tc := range map[string]struct {
		in   []byte
		want error
	}{
		"empty":           {nil, apierror.New(apierror.UnsupportedCoverImage)},
		"text":            {[]byte("hello"), apierror.New(apierror.UnsupportedCoverImage)},
		"gif":             {[]byte("GIF89a\x01\x00\x01\x00"), apierror.New(apierror.UnsupportedCoverImage)},
		"svg":             {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), apierror.New(apierror.UnsupportedCoverImage)},
		"animated webp":   {animatedWebP(), apierror.New(apierror.AnimatedCoverImage)},
		"cut short":       {whole[:len(whole)/2], apierror.New(apierror.UnreadableCoverImage)},
		"too many pixels": {hugePNG(8, 9000, 9000), tooManyPixels(25)},
		"too long":        {hugePNG(8, 1, 20000), tooManyPixels(25)},
		// 16 megapixels: fine for an ordinary image, which then fails to decode.
		"16-bit":      {hugePNG(16, 4000, 4000), tooManyPixels(13)},
		"8-bit":       {hugePNG(8, 4000, 4000), apierror.New(apierror.UnreadableCoverImage)},
		"progressive": {hugeJPEG(true, 4000, 4000), tooManyPixels(13)},
		"baseline":    {hugeJPEG(false, 4000, 4000), apierror.New(apierror.UnreadableCoverImage)},
		"over 10 MB":  {append(whole, make([]byte, customcover.MaxUploadBytes)...), customcover.ErrTooLarge()},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := customcover.Process(t.Context(), bytes.NewReader(tc.in))
			var got *apierror.Error
			if !errors.As(err, &got) {
				t.Fatalf("err = %v, want a coded error", err)
			}
			if got.Error() != tc.want.Error() {
				t.Errorf("err = %q, want %q", got, tc.want)
			}
		})
	}
	if msg := apierror.New(apierror.UnsupportedCoverImage).Error(); !strings.Contains(msg, "JPEG, PNG") {
		t.Errorf("the refusal %q does not say what is accepted", msg)
	}
}
