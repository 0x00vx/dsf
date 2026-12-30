package compress

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOutputPathAvoidsExistingNamesAndPreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "annual report.pdf")
	originalContents := []byte("original")
	if err := os.WriteFile(input, originalContents, 0o600); err != nil {
		t.Fatalf("create input file: %v", err)
	}

	first, err := OutputPath(input)
	if err != nil {
		t.Fatalf("OutputPath() error = %v", err)
	}
	if want := filepath.Join(dir, "annual report_dsf.pdf"); first != want {
		t.Fatalf("first output path = %q, want %q", first, want)
	}
	if err := os.WriteFile(first, []byte("existing output"), 0o600); err != nil {
		t.Fatalf("create first output: %v", err)
	}

	second, err := OutputPath(input)
	if err != nil {
		t.Fatalf("OutputPath() with existing output error = %v", err)
	}
	if want := filepath.Join(dir, "annual report_dsf_2.pdf"); second != want {
		t.Fatalf("second output path = %q, want %q", second, want)
	}
	if err := os.WriteFile(second, []byte("second output"), 0o600); err != nil {
		t.Fatalf("create second output: %v", err)
	}

	third, err := OutputPath(input)
	if err != nil {
		t.Fatalf("OutputPath() with two existing outputs error = %v", err)
	}
	if want := filepath.Join(dir, "annual report_dsf_3.pdf"); third != want {
		t.Fatalf("third output path = %q, want %q", third, want)
	}

	gotOriginal, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read original file: %v", err)
	}
	if string(gotOriginal) != string(originalContents) {
		t.Fatalf("original contents changed to %q", gotOriginal)
	}
}
