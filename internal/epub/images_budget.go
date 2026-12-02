package epub

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"sync"
	"sync/atomic"
)

type decodeBudget struct {
	mu      sync.Mutex
	limit   int64
	inUse   int64
	changed chan struct{}
}

func newDecodeBudget(limit int64) *decodeBudget {
	return &decodeBudget{
		limit:   limit,
		changed: make(chan struct{}),
	}
}

func (d *decodeBudget) acquire(ctx context.Context, needed int64) bool {
	if needed <= 0 || needed > d.limit {
		return false
	}

	for {
		d.mu.Lock()
		if d.inUse+needed <= d.limit {
			d.inUse += needed
			d.mu.Unlock()
			return true
		}
		waitCh := d.changed
		d.mu.Unlock()

		select {
		case <-ctx.Done():
			return false
		case <-waitCh:
		}
	}
}

func (d *decodeBudget) release(amount int64) {
	d.mu.Lock()
	d.inUse -= amount
	close(d.changed)
	d.changed = make(chan struct{})
	d.mu.Unlock()
}

func tryReserveBookImageBytes(collectedBytes *atomic.Int64, byteBudget int64, size int64) bool {
	if size <= 0 || size > byteBudget {
		return false
	}

	for {
		cur := collectedBytes.Load()
		if cur > byteBudget || size > byteBudget-cur {
			return false
		}

		if collectedBytes.CompareAndSwap(cur, cur+size) {
			return true
		}
	}
}

func decodeWithBudget(ctx context.Context, budget *decodeBudget, needed int64, data []byte) (image.Image, bool) {
	if !budget.acquire(ctx, needed) {
		return nil, false
	}

	defer budget.release(needed)

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}

	return src, true
}

// estimateDecodeBytes is a conservative upper bound on the heap the standard
// library holds while decoding PNG/JPEG data, plus the downscaled RGBA target
// when dstW/dstH are non-zero.
func estimateDecodeBytes(fmtInfo imageFormat, data []byte, cfg image.Config, dstW int, dstH int) int64 {
	pixels := int64(cfg.Width) * int64(cfg.Height)
	dstBytes := int64(dstW) * int64(dstH) * bytesPerRGBAPixel

	if fmtInfo.decodeName == jpegFormat.decodeName {
		return pixels*jpegBytesPerPixel(cfg.ColorModel, data) + dstBytes + jpegDecoderOverheadBytes
	}

	srcBPP := pngBytesPerPixel(cfg.ColorModel)
	srcPixels := pixels
	if pngInterlaced(data) {
		srcPixels += maxAdam7PassPixels(cfg.Width, cfg.Height)
	}

	// image/png also keeps two scanline filter buffers plus inflate window/reader state.
	return srcPixels*srcBPP + dstBytes + 2*(int64(cfg.Width)*srcBPP+1) + pngDecoderOverheadBytes
}

func pngInterlaced(data []byte) bool {
	if len(data) < pngIHDRMinBytes || string(data[:len(pngSignature)]) != pngSignature {
		return true
	}

	if string(data[pngIHDRTypeOffset:pngIHDRTypeOffset+4]) != "IHDR" {
		return true
	}

	return data[pngIHDRInterlaceAt] != 0
}

func maxAdam7PassPixels(width int, height int) int64 {
	type adam7Pass struct {
		xFactor, yFactor, xOffset, yOffset int
	}

	passes := [7]adam7Pass{
		{8, 8, 0, 0},
		{8, 8, 4, 0},
		{4, 8, 0, 4},
		{4, 4, 2, 0},
		{2, 4, 0, 2},
		{2, 2, 1, 0},
		{1, 2, 0, 1},
	}

	var maxPixels int64
	for _, p := range passes {
		pw := (width - p.xOffset + p.xFactor - 1) / p.xFactor
		ph := (height - p.yOffset + p.yFactor - 1) / p.yFactor
		if pw <= 0 || ph <= 0 {
			continue
		}

		if n := int64(pw) * int64(ph); n > maxPixels {
			maxPixels = n
		}
	}

	return maxPixels
}

func pngBytesPerPixel(model color.Model) int64 {
	switch model {
	case color.RGBAModel, color.NRGBAModel, color.GrayModel:
		return bytesPerRGBAPixel
	default:
		if _, isPalette := model.(color.Palette); isPalette {
			return bytesPerRGBAPixel
		}

		// 16-bit PNGs (RGBA64/NRGBA64/Gray16) or unknown models decode to up to 8 bytes/pixel.
		return bytesPerRGBA64Pixel
	}
}

func jpegBytesPerPixel(model color.Model, data []byte) int64 {
	var components, imageBytes int64

	switch model {
	case color.GrayModel:
		components, imageBytes = 1, 1
	case color.YCbCrModel:
		components, imageBytes = 3, 3
	default:
		// CMYK/YCCK: a YCbCr image plus a black plane, then a CMYK copy.
		components, imageBytes = 4, 8
	}

	if jpegProgressive(data) {
		imageBytes += components * jpegCoefficientBytesPerPixel
	}

	return imageBytes
}

// jpegProgressive reports whether the first start-of-frame marker is a
// progressive one. Anything it cannot parse is treated as progressive so the
// estimate stays an upper bound.
func jpegProgressive(data []byte) bool {
	const (
		markerPrefix  = 0xff
		markerTEM     = 0x01
		markerRST0    = 0xd0
		markerSOI     = 0xd8
		markerSOF0    = 0xc0
		markerSOF1    = 0xc1
		markerSOF2    = 0xc2
		segmentHeader = 4
	)

	for i := 2; i+segmentHeader <= len(data); {
		if data[i] != markerPrefix {
			return true
		}

		marker := data[i+1]

		switch {
		case marker == markerPrefix:
			i++
		case marker == markerTEM || (marker >= markerRST0 && marker <= markerSOI):
			i += 2
		case marker == markerSOF0 || marker == markerSOF1:
			return false
		case marker == markerSOF2:
			return true
		default:
			i = nextJPEGSegmentOffset(data, i)
		}
	}

	return true
}

func nextJPEGSegmentOffset(data []byte, offset int) int {
	segLen := int(data[offset+2])<<8 | int(data[offset+3])
	if segLen < 2 {
		return len(data)
	}

	return offset + 2 + segLen
}
