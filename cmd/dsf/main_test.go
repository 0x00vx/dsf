package main

import (
	"strings"
	"testing"

	"dsf/internal/compress"
)

func TestPDFEngineWarning(t *testing.T) {
	tests := []struct {
		name   string
		paths  []string
		engine compress.Engine
		want   bool
	}{
		{name: "PDF with pdfcpu", paths: []string{"scan.PDF"}, engine: compress.EnginePDFCPU, want: true},
		{name: "PDF with Ghostscript", paths: []string{"scan.pdf"}, engine: compress.EngineGhostscript},
		{name: "no PDF with pdfcpu", paths: []string{"photo.jpg"}, engine: compress.EnginePDFCPU},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			warning := pdfEngineWarning(test.paths, test.engine)
			if got := strings.Contains(warning, "Ghostscript was not found"); got != test.want {
				t.Fatalf("warning = %q, want warning %t", warning, test.want)
			}
		})
	}
}
