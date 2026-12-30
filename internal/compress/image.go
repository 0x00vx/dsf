package compress

import (
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"

	xdraw "golang.org/x/image/draw"
	_ "image/jpeg"
	_ "image/png"
)

func decodeImage(path string) (image.Image, string, error) {
	input, err := os.Open(path)
	if err != nil {
		return nil, "", fmt.Errorf("open input %q: %w", path, err)
	}

	img, format, decodeErr := decodeImageReader(input)
	closeErr := input.Close()
	if decodeErr != nil {
		return nil, "", fmt.Errorf("decode image %q: %w", path, errors.Join(decodeErr, closeErr))
	}
	if closeErr != nil {
		return nil, "", fmt.Errorf("close input %q: %w", path, closeErr)
	}
	return img, format, nil
}

func decodeImageReader(input io.Reader) (image.Image, string, error) {
	img, format, err := image.Decode(input)
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}

func resizeImage(img image.Image, maxDimension MaxDimension) image.Image {
	if maxDimension == KeepOriginalSize {
		return img
	}

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longestEdge := max(width, height)
	if longestEdge <= int(maxDimension) {
		return img
	}

	scale := float64(maxDimension) / float64(longestEdge)
	resizedWidth := max(1, int(math.Round(float64(width)*scale)))
	resizedHeight := max(1, int(math.Round(float64(height)*scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, resizedWidth, resizedHeight))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Src, nil)
	return dst
}
