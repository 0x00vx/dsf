package compress

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestProcessDOCXRecompressesEmbeddedImageAndPreservesPackage(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "résumé report.docx")
	sourceImage := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			sourceImage.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x / 8) * 16),
				G: uint8((y / 8) * 16),
				B: uint8(((x + y) / 16) * 16),
				A: 255,
			})
		}
	}
	var imageBytes bytes.Buffer
	imageEncoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := imageEncoder.Encode(&imageBytes, sourceImage); err != nil {
		t.Fatalf("encode embedded PNG: %v", err)
	}

	originalBytes := createTestDOCX(t, inputPath, imageBytes.Bytes())
	result := ProcessFile(inputPath, Medium, KeepOriginalSize)
	if result.Err != nil {
		t.Fatalf("ProcessFile() error = %v", result.Err)
	}
	if result.AlreadyOptimized || result.OutputPath != filepath.Join(dir, "résumé report_dsf.docx") {
		t.Fatalf("unexpected DOCX result: %#v", result)
	}
	if result.OutputSize >= result.InputSize {
		t.Fatalf("DOCX output size %d is not smaller than input %d", result.OutputSize, result.InputSize)
	}
	gotOriginal, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read original DOCX: %v", err)
	}
	if !bytes.Equal(gotOriginal, originalBytes) {
		t.Fatal("original DOCX was modified")
	}

	optimized, err := zip.OpenReader(result.OutputPath)
	if err != nil {
		t.Fatalf("open compressed DOCX: %v", err)
	}
	defer optimized.Close()

	entries := make(map[string][]byte)
	for _, file := range optimized.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("open DOCX entry %q: %v", file.Name, err)
		}
		data, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			t.Fatalf("read DOCX entry %q: %v", file.Name, readErr)
		}
		if closeErr != nil {
			t.Fatalf("close DOCX entry %q: %v", file.Name, closeErr)
		}
		entries[file.Name] = data
	}
	if string(entries["word/document.xml"]) != "<document>test</document>" {
		t.Fatalf("document XML changed: %q", entries["word/document.xml"])
	}
	if string(entries["custom/data.bin"]) != "unchanged" {
		t.Fatalf("unmodified entry changed: %q", entries["custom/data.bin"])
	}
	decoded, format, err := image.Decode(bytes.NewReader(entries["word/media/image.png"]))
	if err != nil {
		t.Fatalf("decode repackaged embedded image: %v", err)
	}
	if format != "png" || decoded.Bounds() != sourceImage.Bounds() {
		t.Fatalf("unexpected embedded image format or dimensions: %s, %v", format, decoded.Bounds())
	}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			if got, want := color.NRGBAModel.Convert(decoded.At(x, y)), color.NRGBAModel.Convert(sourceImage.At(x, y)); got != want {
				t.Fatalf("embedded pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func createTestDOCX(t *testing.T, path string, imageData []byte) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	entries := []struct {
		name string
		data []byte
	}{
		{name: "[Content_Types].xml", data: []byte("<Types/>")},
		{name: "word/document.xml", data: []byte("<document>test</document>")},
		{name: "word/media/image.png", data: imageData},
		{name: "custom/data.bin", data: []byte("unchanged")},
	}
	for _, item := range entries {
		header := &zip.FileHeader{Name: item.name, Method: zip.Store}
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create DOCX entry %q: %v", item.name, err)
		}
		if _, err := entry.Write(item.data); err != nil {
			t.Fatalf("write DOCX entry %q: %v", item.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close DOCX package: %v", err)
	}
	data := append([]byte(nil), archive.Bytes()...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write DOCX package: %v", err)
	}
	return data
}
