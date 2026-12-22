package epub

import (
	"bytes"
	"context"
	"image"
	"image/gif"
)

func (b *Builder) validateGIFImage(ctx context.Context, data []byte, cfg image.Config, budget *decodeBudget) preparedImage {
	frames, totalPixels, ok := inspectGIF(data, cfg.Width, cfg.Height)
	if !ok {
		return preparedImage{}
	}

	needed := estimateGIFDecodeBytes(frames, totalPixels)
	if !budget.acquire(ctx, needed) {
		return preparedImage{}
	}

	defer budget.Release(needed)

	if _, err := gif.DecodeAll(bytes.NewReader(data)); err != nil {
		return preparedImage{}
	}

	return b.acceptIfWithinBookLimit(preparedImage{format: gifFormat, data: data})
}

func estimateGIFDecodeBytes(frames int, totalPixels int64) int64 {
	return totalPixels + int64(frames)*gifFrameOverheadBytes + gifDecoderOverheadBytes
}

func inspectGIF(data []byte, screenW int, screenH int) (int, int64, bool) {
	pos, ok := skipGIFHeaderAndGlobalTable(data)
	if !ok {
		return 0, 0, false
	}

	var frames int
	var totalPixels, largestInterlaced int64

	for pos < len(data) {
		switch data[pos] {
		case gifBlockTrailer:
			return frames, totalPixels + largestInterlaced, frames > 0
		case gifBlockExtension:
			pos, ok = skipGIFExtension(data, pos+1)
		case gifBlockImage:
			var framePixels, interlacedPixels int64
			pos, framePixels, interlacedPixels, ok = inspectGIFFrame(data, pos+1, screenW, screenH)
			largestInterlaced = max(largestInterlaced, interlacedPixels)
			frames++
			totalPixels += framePixels
			if frames > maxGIFFrames || totalPixels > maxGIFDecodePixels {
				return 0, 0, false
			}
		default:
			return 0, 0, false
		}

		if !ok {
			return 0, 0, false
		}
	}

	return 0, 0, false
}

func skipGIFHeaderAndGlobalTable(data []byte) (int, bool) {
	if len(data) < gifHeaderBytes {
		return 0, false
	}

	pos := gifHeaderBytes
	if fields := data[10]; fields&0x80 != 0 {
		pos += 3 * (1 << (1 + uint(fields&0x07)))
	}

	if pos > len(data) {
		return 0, false
	}

	return pos, true
}

func skipGIFExtension(data []byte, pos int) (int, bool) {
	if pos >= len(data) {
		return 0, false
	}

	ext := data[pos]
	pos++

	switch ext {
	case gifExtGraphicControl:
		if pos+6 > len(data) || data[pos] != 4 || data[pos+5] != 0 {
			return 0, false
		}

		return pos + 6, true
	case gifExtPlainText:
		if pos+13 > len(data) {
			return 0, false
		}

		return skipGIFSubBlocks(data, pos+13)
	case gifExtApplication:
		return skipGIFApplicationExtension(data, pos)
	case gifExtComment:
		return skipGIFSubBlocks(data, pos)
	default:
		return 0, false
	}
}

func skipGIFApplicationExtension(data []byte, pos int) (int, bool) {
	if pos >= len(data) {
		return 0, false
	}

	appLen := int(data[pos])
	pos++
	if pos+appLen > len(data) {
		return 0, false
	}

	return skipGIFSubBlocks(data, pos+appLen)
}

func inspectGIFFrame(data []byte, pos int, screenW int, screenH int) (int, int64, int64, bool) {
	if pos+9 > len(data) {
		return 0, 0, 0, false
	}

	left := int(data[pos]) | int(data[pos+1])<<8
	top := int(data[pos+2]) | int(data[pos+3])<<8
	fw := int(data[pos+4]) | int(data[pos+5])<<8
	fh := int(data[pos+6]) | int(data[pos+7])<<8
	fields := data[pos+8]
	pos += 9

	if fw <= 0 || fh <= 0 || left+fw > screenW || top+fh > screenH {
		return 0, 0, 0, false
	}

	if fields&0x80 != 0 {
		pos += 3 * (1 << (1 + uint(fields&0x07)))
	}

	if pos >= len(data) || data[pos] < 2 || data[pos] > 8 {
		return 0, 0, 0, false
	}

	nextPos, ok := skipGIFSubBlocks(data, pos+1)

	pixels := int64(fw) * int64(fh)
	if fields&0x40 != 0 {
		return nextPos, pixels, pixels, ok
	}

	return nextPos, pixels, 0, ok
}

func skipGIFSubBlocks(data []byte, pos int) (int, bool) {
	for pos < len(data) {
		blockLen := int(data[pos])
		pos++
		if blockLen == 0 {
			return pos, true
		}

		if pos+blockLen > len(data) {
			return 0, false
		}

		pos += blockLen
	}

	return 0, false
}
