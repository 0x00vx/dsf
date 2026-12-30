package compress

import (
	"bytes"
	"compress/flate"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestProcessPDFWithScannedImages(t *testing.T) {
	tests := []struct {
		name   string
		filter string
	}{
		{name: "JPEG scanned image", filter: "DCTDecode"},
		{name: "Flate scanned image", filter: "FlateDecode"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "scan page.pdf")
			pdf, err := makeScannedImagePDF(900, 1200, test.filter)
			if err != nil {
				t.Fatalf("create scanned PDF: %v", err)
			}
			if err := os.WriteFile(inputPath, pdf, 0o600); err != nil {
				t.Fatalf("write scanned PDF: %v", err)
			}

			var optimized bytes.Buffer
			if err := encodePDFWithPDFCPU(inputPath, &optimized); err != nil {
				t.Fatalf("optimize scanned PDF: %v", err)
			}
			validatePDFData(t, optimized.Bytes())

			result := ProcessFile(inputPath, Medium, KeepOriginalSize)
			if result.Err != nil {
				t.Fatalf("ProcessFile() error = %v", result.Err)
			}
			if result.Engine != PDFEngine() {
				t.Fatalf("ProcessFile() engine = %q, want %q", result.Engine, PDFEngine())
			}
			saved := len(pdf) - optimized.Len()
			t.Logf("scanned PDF size: before=%d bytes, optimized=%d bytes, saved=%d bytes (%.2f%%)",
				len(pdf), optimized.Len(), saved, float64(saved)*100/float64(len(pdf)))

			if result.AlreadyOptimized {
				if result.OutputPath != "" || result.InputSize != result.OutputSize {
					t.Fatalf("unexpected already-optimized result: %#v", result)
				}
				if _, err := os.Stat(filepath.Join(dir, "scan page_dsf.pdf")); !os.IsNotExist(err) {
					t.Fatalf("unexpected output file; stat error = %v", err)
				}
			} else {
				if result.OutputPath != filepath.Join(dir, "scan page_dsf.pdf") {
					t.Fatalf("output path = %q", result.OutputPath)
				}
				output, err := os.ReadFile(result.OutputPath)
				if err != nil {
					t.Fatalf("read optimized PDF: %v", err)
				}
				validatePDFData(t, output)
			}

			originalAfter, err := os.ReadFile(inputPath)
			if err != nil {
				t.Fatalf("read original PDF: %v", err)
			}
			if !bytes.Equal(originalAfter, pdf) {
				t.Fatal("original PDF was modified")
			}
		})
	}
}

func TestGhostscriptArgumentsPreservePathsAndUseLevelPreset(t *testing.T) {
	tests := []struct {
		level   Level
		setting string
	}{
		{level: Light, setting: "/printer"},
		{level: Medium, setting: "/ebook"},
		{level: Strong, setting: "/screen"},
	}
	inputPath := `D:\Assets Image\scan page.pdf`
	outputPath := `D:\Assets Image\.dsf output.pdf`
	for _, test := range tests {
		args, err := ghostscriptArguments(inputPath, outputPath, test.level)
		if err != nil {
			t.Fatalf("ghostscriptArguments() error = %v", err)
		}
		if args[len(args)-1] != inputPath {
			t.Fatalf("input path argument = %q, want %q", args[len(args)-1], inputPath)
		}
		if !slices.Contains(args, "-sOutputFile="+outputPath) ||
			!slices.Contains(args, "-dPDFSETTINGS="+test.setting) {
			t.Fatalf("arguments do not include expected output and preset: %#v", args)
		}
		if strings.Contains(args[len(args)-1], `"`) {
			t.Fatalf("input path should be passed as a single unquoted argument: %q", args[len(args)-1])
		}
	}
}

func TestPDFEngineSelectionFollowsPATH(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if engine := PDFEngine(); engine != EnginePDFCPU {
		t.Fatalf("PDFEngine() without Ghostscript = %q, want %q", engine, EnginePDFCPU)
	}

	ghostscriptPath := filepath.Join(dir, "gswin64c.exe")
	if err := os.WriteFile(ghostscriptPath, []byte("test executable"), 0o700); err != nil {
		t.Fatalf("create Ghostscript executable placeholder: %v", err)
	}
	if engine := PDFEngine(); engine != EngineGhostscript {
		t.Fatalf("PDFEngine() with Ghostscript = %q, want %q", engine, EngineGhostscript)
	}
}

func validatePDFData(t *testing.T, data []byte) {
	t.Helper()
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		t.Fatalf("load pdfcpu configuration: %v", err)
	}
	if err := api.Validate(context.Background(), bytes.NewReader(data), conf, nil); err != nil {
		t.Fatalf("validate optimized PDF: %v", err)
	}
}

func makeScannedImagePDF(width, height int, filter string) ([]byte, error) {
	scan := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8(246)
			if y%97 < 3 || x%311 < 2 {
				value = 55
			} else if (x+y*3)%47 < 4 && y%9 < 6 {
				value = 25
			}
			scan.SetGray(x, y, color.Gray{Y: value})
		}
	}

	var imageStream bytes.Buffer
	switch filter {
	case "DCTDecode":
		if err := jpeg.Encode(&imageStream, scan, &jpeg.Options{Quality: 88}); err != nil {
			return nil, err
		}
	case "FlateDecode":
		writer, err := flate.NewWriter(&imageStream, flate.BestSpeed)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(scan.Pix); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported test filter %q", filter)
	}

	imageObject := fmt.Sprintf(
		"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /%s /Length %d >>\nstream\n",
		width, height, filter, imageStream.Len(),
	)
	content := []byte("q 612 0 0 792 0 0 cm /Im0 Do Q\n")
	contentObject := fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content)
	objects := [][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>"),
		append(append([]byte(imageObject), imageStream.Bytes()...), []byte("\nendstream")...),
		[]byte(contentObject),
	}

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, object := range objects {
		offsets[i+1] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n", i+1)
		pdf.Write(object)
		pdf.WriteString("\nendobj\n")
	}
	xrefOffset := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, xrefOffset)
	return pdf.Bytes(), nil
}
