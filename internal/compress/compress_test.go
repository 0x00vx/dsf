package compress

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestProcessJPEGPreservesOriginalMetadataAndUniqueOutputName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "café images")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("create test directory: %v", err)
	}
	inputPath := filepath.Join(dir, "image 01.JPG")
	source := makeNoiseImage(256, 256)
	var original bytes.Buffer
	if err := jpeg.Encode(&original, source, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("encode source JPEG: %v", err)
	}
	originalBytes := insertJPEGAPP1(original.Bytes(), []byte("Exif\x00\x00test"))
	if err := os.WriteFile(inputPath, originalBytes, 0o600); err != nil {
		t.Fatalf("write source JPEG: %v", err)
	}

	existingOutput := filepath.Join(dir, "image 01_dsf.JPG")
	existingBytes := []byte("keep this file")
	if err := os.WriteFile(existingOutput, existingBytes, 0o600); err != nil {
		t.Fatalf("write existing output: %v", err)
	}

	result := ProcessFile(inputPath, Medium, KeepOriginalSize)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if result.AlreadyOptimized || result.OutputPath != filepath.Join(dir, "image 01_dsf_2.JPG") {
		t.Fatalf("unexpected JPEG result: %#v", result)
	}
	if result.Engine != EngineGo {
		t.Fatalf("JPEG engine = %q, want %q", result.Engine, EngineGo)
	}
	if result.OutputSize >= result.InputSize {
		t.Fatalf("JPEG output size %d is not smaller than input %d", result.OutputSize, result.InputSize)
	}

	gotOriginal, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read original JPEG: %v", err)
	}
	if !bytes.Equal(gotOriginal, originalBytes) {
		t.Fatal("original JPEG was modified")
	}
	gotExisting, err := os.ReadFile(existingOutput)
	if err != nil {
		t.Fatalf("read pre-existing output: %v", err)
	}
	if !bytes.Equal(gotExisting, existingBytes) {
		t.Fatal("pre-existing output was overwritten")
	}

	outputBytes, err := os.ReadFile(result.OutputPath)
	if err != nil {
		t.Fatalf("read compressed JPEG: %v", err)
	}
	decoded, format, err := image.Decode(bytes.NewReader(outputBytes))
	if err != nil {
		t.Fatalf("decode compressed JPEG: %v", err)
	}
	if format != "jpeg" || decoded.Bounds().Size() != source.Bounds().Size() {
		t.Fatalf("unexpected compressed JPEG format or dimensions: %s, %v", format, decoded.Bounds())
	}
	if !bytes.Contains(outputBytes, []byte{0xff, 0xe1, 0x00, 0x0c, 'E', 'x', 'i', 'f', 0x00, 0x00, 't', 'e', 's', 't'}) {
		t.Fatal("JPEG APP1 metadata was not preserved")
	}
}

func TestProcessPNGLosslesslyAndDiscardsLargerOutput(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "résumé image.png")
	source := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			source.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x / 8) * 16),
				G: uint8((y / 8) * 16),
				B: uint8(((x + y) / 16) * 16),
				A: 255,
			})
		}
	}
	var original bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&original, source); err != nil {
		t.Fatalf("encode source PNG: %v", err)
	}
	originalBytes := original.Bytes()
	if err := os.WriteFile(inputPath, originalBytes, 0o600); err != nil {
		t.Fatalf("write source PNG: %v", err)
	}

	result := ProcessFile(inputPath, Strong, KeepOriginalSize)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if result.AlreadyOptimized || result.OutputPath != filepath.Join(dir, "résumé image_dsf.png") {
		t.Fatalf("unexpected PNG result: %#v", result)
	}
	if result.OutputSize >= result.InputSize {
		t.Fatalf("PNG output size %d is not smaller than input %d", result.OutputSize, result.InputSize)
	}

	gotOriginal, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read original PNG: %v", err)
	}
	if !bytes.Equal(gotOriginal, originalBytes) {
		t.Fatal("original PNG was modified")
	}
	outputFile, err := os.Open(result.OutputPath)
	if err != nil {
		t.Fatalf("open compressed PNG: %v", err)
	}
	decoded, format, decodeErr := image.Decode(outputFile)
	closeErr := outputFile.Close()
	if decodeErr != nil {
		t.Fatalf("decode compressed PNG: %v", decodeErr)
	}
	if closeErr != nil {
		t.Fatalf("close compressed PNG: %v", closeErr)
	}
	if format != "png" || decoded.Bounds() != source.Bounds() {
		t.Fatalf("unexpected compressed PNG format or dimensions: %s, %v", format, decoded.Bounds())
	}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			want := color.NRGBAModel.Convert(source.At(x, y))
			got := color.NRGBAModel.Convert(decoded.At(x, y))
			if got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestProcessFilesContinuesAfterCorruptInput(t *testing.T) {
	dir := t.TempDir()
	corruptPath := filepath.Join(dir, "corrupt.jpg")
	if err := os.WriteFile(corruptPath, []byte("not an image"), 0o600); err != nil {
		t.Fatalf("write corrupt input: %v", err)
	}
	validPath := filepath.Join(dir, "valid.jpg")
	var valid bytes.Buffer
	if err := jpeg.Encode(&valid, makeNoiseImage(128, 128), &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("encode valid JPEG: %v", err)
	}
	if err := os.WriteFile(validPath, valid.Bytes(), 0o600); err != nil {
		t.Fatalf("write valid input: %v", err)
	}

	results := make(map[string]Result)
	for result := range ProcessFiles([]string{corruptPath, validPath}, Medium, KeepOriginalSize) {
		results[result.InputPath] = result
	}
	if results[corruptPath].Err == nil {
		t.Fatal("corrupt file did not report an error")
	}
	if results[validPath].Err != nil {
		t.Fatalf("valid file was not processed after corrupt input: %v", results[validPath].Err)
	}
	if results[validPath].OutputPath == "" && !results[validPath].AlreadyOptimized {
		t.Fatalf("valid file has no successful result: %#v", results[validPath])
	}
}

func TestProcessPNGAlreadyOptimizedDiscardsTemporaryOutput(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "tiny.png")
	source := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	source.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&encoded, source); err != nil {
		t.Fatalf("encode source PNG: %v", err)
	}
	if err := os.WriteFile(inputPath, encoded.Bytes(), 0o600); err != nil {
		t.Fatalf("write source PNG: %v", err)
	}

	result := ProcessFile(inputPath, Medium, KeepOriginalSize)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if !result.AlreadyOptimized || result.OutputPath != "" || result.InputSize != result.OutputSize {
		t.Fatalf("unexpected already-optimized result: %#v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "tiny_dsf.png")); !os.IsNotExist(err) {
		t.Fatalf("unexpected output file; stat error = %v", err)
	}
}

func TestResizeImageUsesMaximumEdgeWithoutUpscaling(t *testing.T) {
	tests := []struct {
		name         string
		width        int
		height       int
		maxDimension MaxDimension
		wantWidth    int
		wantHeight   int
	}{
		{name: "1920 limit", width: 4000, height: 3000, maxDimension: MaxDimension1920, wantWidth: 1920, wantHeight: 1440},
		{name: "1280 limit", width: 4000, height: 3000, maxDimension: MaxDimension1280, wantWidth: 1280, wantHeight: 960},
		{name: "does not upscale", width: 640, height: 480, maxDimension: MaxDimension1920, wantWidth: 640, wantHeight: 480},
		{name: "keeps original size", width: 640, height: 480, maxDimension: KeepOriginalSize, wantWidth: 640, wantHeight: 480},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resizeImage(image.NewNRGBA(image.Rect(0, 0, test.width, test.height)), test.maxDimension)
			if got.Bounds().Dx() != test.wantWidth || got.Bounds().Dy() != test.wantHeight {
				t.Fatalf("resized bounds = %v, want %dx%d", got.Bounds(), test.wantWidth, test.wantHeight)
			}
		})
	}
}

func TestProcessJPEGDownscalesAndPreservesEXIFOrientation(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "oriented.jpg")
	source := makeNoiseImage(2400, 1600)
	var sourceJPEG bytes.Buffer
	if err := jpeg.Encode(&sourceJPEG, source, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode source JPEG: %v", err)
	}
	exifPayload := makeEXIFOrientationPayload(6)
	if err := os.WriteFile(inputPath, insertJPEGAPP1(sourceJPEG.Bytes(), exifPayload), 0o600); err != nil {
		t.Fatalf("write source JPEG: %v", err)
	}

	result := ProcessFile(inputPath, Medium, MaxDimension1920)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if result.AlreadyOptimized || result.OutputPath == "" {
		t.Fatalf("unexpected JPEG result: %#v", result)
	}
	output, err := os.ReadFile(result.OutputPath)
	if err != nil {
		t.Fatalf("read downscaled JPEG: %v", err)
	}
	decoded, format, err := image.Decode(bytes.NewReader(output))
	if err != nil {
		t.Fatalf("decode downscaled JPEG: %v", err)
	}
	if format != "jpeg" || decoded.Bounds().Dx() != 1920 || decoded.Bounds().Dy() != 1280 {
		t.Fatalf("downscaled JPEG = %s %v, want jpeg 1920x1280", format, decoded.Bounds())
	}
	if !bytes.Contains(output, exifPayload) {
		t.Fatal("JPEG EXIF orientation metadata was not preserved")
	}

	displayWidth, displayHeight := decoded.Bounds().Dy(), decoded.Bounds().Dx()
	if displayWidth != 1280 || displayHeight != 1920 {
		t.Fatalf("EXIF-oriented display size = %dx%d, want 1280x1920", displayWidth, displayHeight)
	}
}

func TestProcessPNGDownscalesAndPreservesTransparencyAndColor(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "transparent.png")
	source := image.NewNRGBA(image.Rect(0, 0, 2560, 1280))
	for y := 0; y < source.Bounds().Dy(); y++ {
		for x := 0; x < source.Bounds().Dx(); x++ {
			if x < 1280 {
				source.SetNRGBA(x, y, color.NRGBA{R: 220, G: 30, B: 40, A: 0})
				continue
			}
			source.SetNRGBA(x, y, color.NRGBA{R: 20, G: 120, B: 200, A: 128})
		}
	}
	var sourcePNG bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&sourcePNG, source); err != nil {
		t.Fatalf("encode source PNG: %v", err)
	}
	if err := os.WriteFile(inputPath, sourcePNG.Bytes(), 0o600); err != nil {
		t.Fatalf("write source PNG: %v", err)
	}

	result := ProcessFile(inputPath, Medium, MaxDimension1280)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if result.AlreadyOptimized || result.OutputPath == "" {
		t.Fatalf("unexpected PNG result: %#v", result)
	}
	output, err := os.ReadFile(result.OutputPath)
	if err != nil {
		t.Fatalf("read downscaled PNG: %v", err)
	}
	decoded, format, err := image.Decode(bytes.NewReader(output))
	if err != nil {
		t.Fatalf("decode downscaled PNG: %v", err)
	}
	if format != "png" || decoded.Bounds().Dx() != 1280 || decoded.Bounds().Dy() != 640 {
		t.Fatalf("downscaled PNG = %s %v, want png 1280x640", format, decoded.Bounds())
	}
	if output[25] == 3 {
		t.Fatal("PNG was converted to indexed color")
	}
	if got := color.NRGBAModel.Convert(decoded.At(100, 320)).(color.NRGBA); got.A != 0 {
		t.Fatalf("transparent pixel alpha = %d, want 0", got.A)
	}
	if got := color.NRGBAModel.Convert(decoded.At(1000, 320)).(color.NRGBA); got != (color.NRGBA{R: 20, G: 120, B: 200, A: 128}) {
		t.Fatalf("semi-transparent pixel = %#v, want original color and alpha", got)
	}
}

func makeNoiseImage(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*31 + y*17 + x*y) % 256),
				G: uint8((x*13 + y*47 + x*y*3) % 256),
				B: uint8((x*71 + y*7 + x*y*5) % 256),
				A: 255,
			})
		}
	}
	return img
}

func makeEXIFOrientationPayload(orientation uint16) []byte {
	return []byte{
		'E', 'x', 'i', 'f', 0, 0,
		'I', 'I', 42, 0, 8, 0, 0, 0,
		1, 0,
		0x12, 0x01, 3, 0, 1, 0, 0, 0, byte(orientation), byte(orientation >> 8), 0, 0,
		0, 0, 0, 0,
	}
}

func insertJPEGAPP1(encoded, payload []byte) []byte {
	segment := []byte{0xff, 0xe1, 0, 0}
	length := len(payload) + 2
	segment[2] = byte(length >> 8)
	segment[3] = byte(length)
	segment = append(segment, payload...)
	result := make([]byte, 0, len(encoded)+len(segment))
	result = append(result, encoded[:2]...)
	result = append(result, segment...)
	return append(result, encoded[2:]...)
}
