package compress

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
)

func encodePNG(inputPath string, output io.Writer, maxDimension MaxDimension) error {
	img, format, err := decodeImage(inputPath)
	if err != nil {
		return err
	}
	if format != "png" {
		return fmt.Errorf("file extension indicates PNG but content is %s", format)
	}

	return encodePNGImage(output, resizeImage(img, maxDimension))
}

func encodePNGBytes(data []byte) ([]byte, error) {
	img, format, err := decodeImageReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode embedded PNG: %w", err)
	}
	if format != "png" {
		return nil, fmt.Errorf("embedded PNG content is %s", format)
	}
	var output bytes.Buffer
	if err := encodePNGImage(&output, img); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func encodePNGImage(output io.Writer, img image.Image) error {
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(output, img); err != nil {
		return fmt.Errorf("encode PNG: %w", err)
	}
	return nil
}
