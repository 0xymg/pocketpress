package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/draw"
)

const (
	maxVariantDimension = 2048
	maxSourcePixels     = 16_000_000
	maxSourceBytes      = 20 << 20
	maxTransformWait    = 3 * time.Second
)

var (
	ErrUnsupportedImage = errors.New("media: image format or animation cannot be transformed")
	ErrImageTooLarge    = errors.New("media: source image exceeds transformation limits")
	ErrInvalidImage     = errors.New("media: unable to decode source image")
	ErrTransformBusy    = errors.New("media: image transformation slots exhausted")
)

// ImageOptions describes a bounding box and an optional output format. A
// missing axis is bounded by maxVariantDimension. Zero value serves the original.
type ImageOptions struct {
	width   int
	height  int
	format  string
	fit     string
	quality int
}

// ParseImageOptions reads transformation parameters without interpreting
// unrelated query parameters such as cache-busting values.
func ParseImageOptions(query string) (ImageOptions, error) {
	values := make(url.Values)
	for part := range strings.SplitSeq(query, "&") {
		rawName, rawValue, _ := strings.Cut(part, "=")
		name, _ := url.QueryUnescape(rawName)
		switch name {
		case "width", "height", "format", "w", "h", "fm", "fit", "q":
			switch name {
			case "w":
				name = "width"
			case "h":
				name = "height"
			case "fm":
				name = "format"
			}
			value, err := url.QueryUnescape(rawValue)
			if err != nil {
				return ImageOptions{}, fieldError(name, "Invalid query parameter encoding.")
			}
			values.Add(name, value)
		}
	}
	var options ImageOptions
	for _, dimension := range []struct {
		name  string
		value *int
	}{{"width", &options.width}, {"height", &options.height}} {
		raw, present := values[dimension.name]
		if !present {
			continue
		}
		if len(raw) == 1 {
			value, err := strconv.ParseUint(raw[0], 10, 16)
			if err == nil && value >= 1 && value <= maxVariantDimension {
				*dimension.value = int(value)
				continue
			}
		}
		return ImageOptions{}, fieldError(dimension.name, "Enter one integer from 1 to 2048.")
	}
	if raw, present := values["format"]; present {
		if len(raw) == 1 {
			switch strings.ToLower(raw[0]) {
			case "jpg", "jpeg":
				options.format = "jpeg"
			case "png":
				options.format = "png"
			case "webp":
				options.format = "webp"
			}
		}
		if options.format == "" {
			return ImageOptions{}, fieldError("format", "Choose jpeg, png or webp.")
		}
	}
	if raw, found := values["fit"]; found {
		if len(raw) != 1 {
			return ImageOptions{}, fieldError("fit", "Choose one fit mode.")
		}
		switch raw[0] {
		case "contain":
		case "cover", "fill":
			if options.width == 0 || options.height == 0 {
				return ImageOptions{}, fieldError("fit", "This fit mode requires both dimensions.")
			}
			options.fit = raw[0]
		default:
			return ImageOptions{}, fieldError("fit", "Choose contain, cover or fill.")
		}
	}
	if raw, found := values["q"]; found {
		if len(raw) != 1 {
			return ImageOptions{}, fieldError("q", "Choose one JPEG quality.")
		}
		q, err := strconv.Atoi(raw[0])
		if err != nil || q < 1 || q > 100 {
			return ImageOptions{}, fieldError("q", "Enter an integer from 1 to 100.")
		}
		options.quality = q
	}
	if (values.Has("fit") || values.Has("q")) && options.width == 0 && options.height == 0 && options.format == "" {
		return ImageOptions{}, fieldError("dimensions", "Choose a width, height or output format.")
	}
	return options, nil
}

func (o ImageOptions) Requested() bool {
	return o != (ImageOptions{})
}

// ImageVariant contains the encoded, read-only bytes and their HTTP metadata.
type ImageVariant struct {
	Data []byte
	MIME string
	ETag string
}

func (s *Service) Transform(ctx context.Context, id string, options ImageOptions) (ImageVariant, error) {
	m, err := s.Get(ctx, id)
	if err != nil {
		return ImageVariant{}, err
	}
	switch m.Mime {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return ImageVariant{}, ErrUnsupportedImage
	}
	if m.Size > maxSourceBytes {
		return ImageVariant{}, ErrImageTooLarge
	}
	if options.format == "" {
		options.format = strings.TrimPrefix(m.Mime, "image/")
	}
	key := variantKey{fileKey: m.FileKey, options: options}
	if cached, ok := s.variants.get(key); ok {
		return cached, nil
	}
	if err := ctx.Err(); err != nil {
		return ImageVariant{}, err
	}
	// Allow normal bursts (for example a blog grid with several cold images)
	// while bounding the number of requests waiting to start a decode.
	select {
	case s.transformJobs <- struct{}{}:
		defer func() { <-s.transformJobs }()
	default:
		return ImageVariant{}, ErrTransformBusy
	}
	wait := time.NewTimer(maxTransformWait)
	defer wait.Stop()
	select {
	case s.transforms <- struct{}{}:
		defer func() { <-s.transforms }()
	case <-ctx.Done():
		return ImageVariant{}, ctx.Err()
	case <-wait.C:
		return ImageVariant{}, ErrTransformBusy
	}
	if cached, ok := s.variants.get(key); ok {
		return cached, nil
	}
	rc, err := s.openStoredFile(ctx, m)
	if err != nil {
		return ImageVariant{}, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxSourceBytes+1))
	if err != nil {
		return ImageVariant{}, fmt.Errorf("read image for transformation: %w", err)
	}
	if len(data) > maxSourceBytes {
		return ImageVariant{}, ErrImageTooLarge
	}
	variant, err := renderVariant(ctx, data, m.Mime, options)
	if err != nil {
		return ImageVariant{}, err
	}
	s.variants.put(key, variant)
	return variant, nil
}

func renderVariant(ctx context.Context, data []byte, mime string, options ImageOptions) (ImageVariant, error) {
	if sniffMime(data) != mime {
		return ImageVariant{}, ErrInvalidImage
	}
	if isAnimatedImage(data, mime) {
		return ImageVariant{}, ErrUnsupportedImage
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 {
		return ImageVariant{}, ErrInvalidImage
	}
	if config.Width > maxSourcePixels/config.Height {
		return ImageVariant{}, ErrImageTooLarge
	}
	if err := ctx.Err(); err != nil {
		return ImageVariant{}, err
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ImageVariant{}, ErrInvalidImage
	}
	if mime == "image/jpeg" {
		source = applyJPEGOrientation(source, data)
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	outWidth, outHeight := fitDimensions(width, height, options)
	sourceRect := source.Bounds()
	if options.fit != "" {
		outWidth, outHeight = min(width, options.width), min(height, options.height)
		if options.fit == "cover" {
			if width*outHeight > height*outWidth {
				cropWidth := max(1, height*outWidth/outHeight)
				sourceRect.Min.X += (width - cropWidth) / 2
				sourceRect.Max.X = sourceRect.Min.X + cropWidth
			} else {
				cropHeight := max(1, width*outHeight/outWidth)
				sourceRect.Min.Y += (height - cropHeight) / 2
				sourceRect.Max.Y = sourceRect.Min.Y + cropHeight
			}
		}
	}
	if outWidth != width || outHeight != height {
		resized := image.NewNRGBA(image.Rect(0, 0, outWidth, outHeight))
		draw.ApproxBiLinear.Scale(resized, resized.Bounds(), source, sourceRect, draw.Src, nil)
		source = resized
	}
	if err := ctx.Err(); err != nil {
		return ImageVariant{}, err
	}
	var out bytes.Buffer
	switch options.format {
	case "jpeg":
		if mime != "image/jpeg" {
			flat := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
			draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(flat, flat.Bounds(), source, source.Bounds().Min, draw.Over)
			source = flat
		}
		quality := options.quality
		if quality == 0 {
			quality = 85
		}
		err = jpeg.Encode(&out, source, &jpeg.Options{Quality: quality})
	case "png":
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		err = encoder.Encode(&out, source)
	case "webp":
		err = nativewebp.Encode(&out, source, &nativewebp.Options{CompressionLevel: nativewebp.BestSpeed})
	default:
		return ImageVariant{}, fmt.Errorf("unexpected image output format %q", options.format)
	}
	if err != nil {
		return ImageVariant{}, fmt.Errorf("encode image variant: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return ImageVariant{}, err
	}
	return ImageVariant{
		Data: out.Bytes(), MIME: "image/" + options.format,
		ETag: fmt.Sprintf(`"%x"`, sha256.Sum256(out.Bytes())),
	}, nil
}

func fitDimensions(width, height int, options ImageOptions) (int, int) {
	maxWidth, maxHeight := options.width, options.height
	if maxWidth == 0 {
		maxWidth = maxVariantDimension
	}
	if maxHeight == 0 {
		maxHeight = maxVariantDimension
	}
	if width <= maxWidth && height <= maxHeight {
		return width, height
	}
	// int64 keeps the products safe on 32-bit builds.
	if int64(maxWidth)*int64(height) <= int64(maxHeight)*int64(width) {
		return maxWidth, max(1, int((int64(height)*int64(maxWidth)+int64(width)/2)/int64(width)))
	}
	return max(1, int((int64(width)*int64(maxHeight)+int64(height)/2)/int64(height))), maxHeight
}

func isAnimatedImage(data []byte, mime string) bool {
	switch mime {
	case "image/png":
		// APNG's animation-control chunk precedes the first image-data chunk.
		for data = data[8:]; len(data) >= 12; {
			switch string(data[4:8]) {
			case "acTL":
				return true
			case "IDAT", "IEND":
				return false
			}
			size := binary.BigEndian.Uint32(data[:4])
			if uint64(size) > uint64(len(data)-12) {
				return false
			}
			data = data[int(size)+12:]
		}
	case "image/webp":
		return len(data) >= 30 && string(data[12:16]) == "VP8X" && data[20]&0x02 != 0
	}
	return false
}
