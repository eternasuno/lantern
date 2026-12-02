package epub

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	_ "image/png"
	"strings"
)

const (
	maxEPUBImageWidth        = 1200
	maxEPUBImageHeight       = 1600
	imageReencodeMinBytes    = 128 << 10
	maxImageDecodeDimension  = 6144
	maxImageDecodePixels     = 12_000_000
	maxGIFFrames             = 128
	maxGIFDecodePixels       = 24_000_000
	bytesPerRGBAPixel        = 4
	bytesPerRGBA64Pixel      = 8
	pngDecoderOverheadBytes  = 512 << 10
	jpegDecoderOverheadBytes = 512 << 10
	gifDecoderOverheadBytes  = 512 << 10
	gifFrameOverheadBytes    = 1024
	gifHeaderBytes           = 13
	gifBlockExtension        = 0x21
	gifBlockImage            = 0x2c
	gifBlockTrailer          = 0x3b
	gifExtPlainText          = 0x01
	gifExtGraphicControl     = 0xf9
	gifExtComment            = 0xfe
	gifExtApplication        = 0xff
	// A progressive JPEG keeps one [64]int32 block (256 bytes) per 8x8 samples
	// of every component until the last scan, i.e. 4 bytes per component pixel.
	jpegCoefficientBytesPerPixel = 4
	epubJPEGQuality              = 75
	pngSignature                 = "\x89PNG\r\n\x1a\n"
	pngIHDRMinBytes              = 29
	pngIHDRTypeOffset            = 12
	pngIHDRInterlaceAt           = 28
	maxCachedFailedImages        = 4096
)

type imageFormat struct {
	mediaType   string
	ext         string
	decodeName  string
	optimizable bool
}

var (
	jpegFormat = imageFormat{mediaType: "image/jpeg", ext: ".jpg", decodeName: "jpeg", optimizable: true}
	pngFormat  = imageFormat{mediaType: "image/png", ext: ".png", decodeName: "png", optimizable: true}
	gifFormat  = imageFormat{mediaType: "image/gif", ext: ".gif", decodeName: "gif", optimizable: false}
)

func validateImageConfig(data []byte, fmtInfo imageFormat) (image.Config, bool) {
	cfg, decodedName, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || decodedName != fmtInfo.decodeName {
		return image.Config{}, false
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return image.Config{}, false
	}

	if cfg.Width > maxImageDecodeDimension || cfg.Height > maxImageDecodeDimension {
		return image.Config{}, false
	}

	if int64(cfg.Width)*int64(cfg.Height) > maxImageDecodePixels {
		return image.Config{}, false
	}

	return cfg, true
}

func (b *Builder) optimizeOrKeepImage(ctx context.Context, data []byte, fmtInfo imageFormat, cfg image.Config, budget *decodeBudget) preparedImage {
	if !fmtInfo.optimizable {
		return b.validateGIFImage(ctx, data, fmtInfo, cfg, budget)
	}

	if !needsOptimization(cfg, len(data)) {
		needed := estimateDecodeBytes(fmtInfo, data, cfg, 0, 0)
		if _, ok := decodeWithBudget(ctx, budget, needed, data); !ok {
			return preparedImage{}
		}

		return b.acceptIfWithinBookLimit(preparedImage{format: fmtInfo, data: data})
	}

	targetW, targetH := fitImageDimensions(cfg.Width, cfg.Height)
	needed := estimateDecodeBytes(fmtInfo, data, cfg, targetW, targetH)
	src, ok := decodeWithBudget(ctx, budget, needed, data)
	if !ok {
		return preparedImage{}
	}

	encoded, ok := encodeDownscaledJPEG(src, targetW, targetH)
	if ok && len(encoded) < len(data) {
		return b.acceptIfWithinBookLimit(preparedImage{format: jpegFormat, data: encoded})
	}

	return b.acceptIfWithinBookLimit(preparedImage{format: fmtInfo, data: data})
}

func encodeDownscaledJPEG(src image.Image, targetW int, targetH int) ([]byte, bool) {
	encodedSrc := src
	bounds := src.Bounds()
	if bounds.Dx() != targetW || bounds.Dy() != targetH || !imageIsOpaque(src) {
		encodedSrc = resampleOntoWhite(src, targetW, targetH)
	}

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, encodedSrc, &jpeg.Options{Quality: epubJPEGQuality}); err != nil {
		return nil, false
	}

	return encoded.Bytes(), true
}

func imageIsOpaque(src image.Image) bool {
	type opaquer interface {
		Opaque() bool
	}

	if o, ok := src.(opaquer); ok {
		return o.Opaque()
	}

	return false
}

func needsOptimization(cfg image.Config, byteLen int) bool {
	return cfg.Width > maxEPUBImageWidth || cfg.Height > maxEPUBImageHeight || byteLen > imageReencodeMinBytes
}

func fitImageDimensions(width int, height int) (int, int) {
	targetW := width
	targetH := height

	if targetW > maxEPUBImageWidth {
		targetH = max(1, (targetH*maxEPUBImageWidth)/targetW)
		targetW = maxEPUBImageWidth
	}

	if targetH > maxEPUBImageHeight {
		targetW = max(1, (targetW*maxEPUBImageHeight)/targetH)
		targetH = maxEPUBImageHeight
	}

	return targetW, targetH
}

func resampleOntoWhite(src image.Image, dstW int, dstH int) *image.RGBA {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	for y := range dstH {
		srcY := bounds.Min.Y + ((2*y+1)*srcH)/(2*dstH)
		rowOffset := y * dst.Stride

		for x := range dstW {
			srcX := bounds.Min.X + ((2*x+1)*srcW)/(2*dstW)
			r, g, b, a := src.At(srcX, srcY).RGBA()
			white := uint32(0xffff) - a
			pix := dst.Pix[rowOffset+x*4 : rowOffset+x*4+4]
			pix[0] = uint8((r + white) >> 8)
			pix[1] = uint8((g + white) >> 8)
			pix[2] = uint8((b + white) >> 8)
			pix[3] = 0xff
		}
	}

	return dst
}

func normalizeImageFormat(mediaType string, ext string) (imageFormat, bool) {
	cleanType := mediaType
	if separator := strings.IndexByte(cleanType, ';'); separator >= 0 {
		cleanType = cleanType[:separator]
	}

	switch strings.ToLower(strings.TrimSpace(cleanType)) {
	case "image/jpeg":
		return jpegFormat, true
	case "image/png":
		return pngFormat, true
	case "image/gif":
		return gifFormat, true
	case "":
		return imageFormatFromExt(ext)
	default:
		return imageFormat{}, false
	}
}

func imageFormatFromExt(ext string) (imageFormat, bool) {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".jpg", ".jpeg":
		return jpegFormat, true
	case ".png":
		return pngFormat, true
	case ".gif":
		return gifFormat, true
	default:
		return imageFormat{}, false
	}
}
