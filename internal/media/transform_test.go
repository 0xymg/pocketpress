package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
	"testing"
)

func TestFitDimensions(t *testing.T) {
	for _, tc := range []struct {
		name                string
		source, limit, want image.Point
	}{
		{"width only", image.Pt(800, 600), image.Pt(320, 0), image.Pt(320, 240)},
		{"height only", image.Pt(800, 600), image.Pt(0, 150), image.Pt(200, 150)},
		{"bounding box", image.Pt(800, 600), image.Pt(300, 100), image.Pt(133, 100)},
		{"no upscale", image.Pt(80, 60), image.Pt(300, 100), image.Pt(80, 60)},
		{"default bounds", image.Pt(3000, 1500), image.Point{}, image.Pt(2048, 1024)},
		{"at least one pixel", image.Pt(1, 6000), image.Pt(1, 1), image.Pt(1, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			width, height := fitDimensions(tc.source.X, tc.source.Y, ImageOptions{width: tc.limit.X, height: tc.limit.Y})
			if got := image.Pt(width, height); got != tc.want {
				t.Fatalf("size = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRenderVariantTransparency(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"png", "webp", "jpeg"} {
		t.Run(format, func(t *testing.T) {
			img, err := renderVariant(context.Background(), source.Bytes(), "image/png", ImageOptions{width: 4, format: format})
			if err != nil {
				t.Fatal(err)
			}
			decoded, detectedFormat, err := image.Decode(bytes.NewReader(img.Data))
			if err != nil || detectedFormat != format || img.MIME != "image/"+format {
				t.Fatalf("decoded format = %q, MIME = %q, error = %v", detectedFormat, img.MIME, err)
			}
			if got := decoded.Bounds().Size(); got != image.Pt(4, 4) {
				t.Fatalf("dimensions = %v, want 4×4", got)
			}
			want := color.NRGBA{}
			if format == "jpeg" {
				want = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			if got := color.NRGBAModel.Convert(decoded.At(0, 0)); got != want {
				t.Errorf("pixel = %v, want %v", got, want)
			}
		})
	}
}

func TestRenderVariantHonorsJPEGOrientation(t *testing.T) {
	var source bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 8, 4))
	for y := range 4 {
		for x := range 8 {
			img.SetGray(x, y, color.Gray{Y: uint8(40 + 20*x)})
		}
	}
	if err := jpeg.Encode(&source, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	// EXIF APP1 with one big-endian IFD0 entry: orientation 6 (90° clockwise).
	segment := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	data := bytes.Join([][]byte{source.Bytes()[:2], segment, source.Bytes()[2:]}, nil)
	variant, err := renderVariant(context.Background(), data, "image/jpeg", ImageOptions{format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(variant.Data))
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds().Size(); got != image.Pt(4, 8) {
		t.Errorf("dimensions = %v, want 4×8", got)
	}
	top := color.GrayModel.Convert(decoded.At(0, 0)).(color.Gray).Y
	bottom := color.GrayModel.Convert(decoded.At(0, 7)).(color.Gray).Y
	if top >= bottom {
		t.Errorf("unexpected rotation, top = %d, bottom = %d", top, bottom)
	}
}

func TestRenderVariantRejectsOversizeAndAnimation(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	pngBytes := source.Bytes()
	oversize := bytes.Clone(pngBytes)
	binary.BigEndian.PutUint32(oversize[16:20], 5000)
	binary.BigEndian.PutUint32(oversize[20:24], 5000)
	binary.BigEndian.PutUint32(oversize[29:33], crc32.ChecksumIEEE(oversize[12:29]))
	animated := bytes.Join([][]byte{pngBytes[:33], []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00\xf3\x8d\x93\x70"), pngBytes[33:]}, nil)
	for _, tc := range []struct {
		data []byte
		want error
	}{
		{oversize, ErrImageTooLarge},
		{animated, ErrUnsupportedImage},
		{pngBytes[:33], ErrInvalidImage},
	} {
		_, err := renderVariant(context.Background(), tc.data, "image/png", ImageOptions{format: "png"})
		if !errors.Is(err, tc.want) {
			t.Errorf("error = %v, want %v", err, tc.want)
		}
	}
}

func TestVariantCacheEvictsLeastRecentlyUsed(t *testing.T) {
	var cache variantCache
	variant := ImageVariant{Data: []byte("image")}
	for i := range variantCacheEntries {
		cache.put(variantKey{fileKey: strconv.Itoa(i)}, variant)
	}
	if _, found := cache.get(variantKey{fileKey: "0"}); !found {
		t.Fatal("first variant missing at cache capacity")
	}
	cache.put(variantKey{fileKey: "new"}, variant)
	if _, found := cache.get(variantKey{fileKey: "1"}); found {
		t.Error("least recently used variant still cached")
	}
	if _, found := cache.get(variantKey{fileKey: "0"}); !found {
		t.Error("recently read variant was evicted")
	}
}
