package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dsf/internal/compress"
	"dsf/internal/ui"
)

func run() error {
	files, err := ui.ListFiles(".")
	if err != nil {
		return fmt.Errorf("list files in current directory: %w", err)
	}
	if len(files) == 0 {
		fmt.Println("No files found in the current directory.")
		return nil
	}

	selected, canceled, err := ui.SelectFiles(files)
	if err != nil {
		return err
	}
	if canceled {
		fmt.Println("Selection canceled.")
		return nil
	}

	level, canceled, err := ui.SelectCompressionLevel()
	if err != nil {
		return err
	}
	if canceled {
		fmt.Println("Compression level selection canceled.")
		return nil
	}

	maxDimension, canceled, err := ui.SelectMaxDimension()
	if err != nil {
		return err
	}
	if canceled {
		fmt.Println("Image size selection canceled.")
		return nil
	}

	paths := make([]string, 0, len(selected))
	for _, file := range selected {
		paths = append(paths, file.Path)
	}
	if warning := pdfEngineWarning(paths, compress.PDFEngine()); warning != "" {
		fmt.Println(warning)
	}
	fmt.Printf("Processing %d file(s) with %s compression.\n", len(paths), level)

	var (
		completed   int
		totalBefore int64
		totalAfter  int64
		failures    []compress.Result
		engines     = make(map[compress.Engine]int)
	)
	for result := range compress.ProcessFiles(paths, level, maxDimension) {
		completed++
		totalBefore += result.InputSize
		totalAfter += result.OutputSize
		if result.Engine != "" {
			engines[result.Engine]++
		}

		switch {
		case result.Err != nil:
			fmt.Printf("[%d/%d] %s: failed: %v\n", completed, len(paths), filepath.Base(result.InputPath), result.Err)
			failures = append(failures, result)
		case result.AlreadyOptimized:
			fmt.Printf("[%d/%d] %s: already optimized\n", completed, len(paths), filepath.Base(result.InputPath))
		default:
			fmt.Printf("[%d/%d] %s -> %s (%d bytes)\n",
				completed, len(paths), filepath.Base(result.InputPath), filepath.Base(result.OutputPath), result.OutputSize)
		}
	}

	savedPercent := 0.0
	if totalBefore > 0 {
		savedPercent = float64(totalBefore-totalAfter) * 100 / float64(totalBefore)
	}
	fmt.Println("Summary:")
	fmt.Printf("  Before: %d bytes\n", totalBefore)
	fmt.Printf("  After:  %d bytes\n", totalAfter)
	fmt.Printf("  Saved:  %.1f%%\n", savedPercent)
	fmt.Printf("  Failures: %d\n", len(failures))
	engineNames := make([]string, 0, len(engines))
	for engine := range engines {
		engineNames = append(engineNames, string(engine))
	}
	sort.Strings(engineNames)
	fmt.Print("  Engines:")
	for _, engine := range engineNames {
		fmt.Printf(" %s (%d file(s))", engine, engines[compress.Engine(engine)])
	}
	fmt.Println()
	if len(failures) > 0 {
		for _, failure := range failures {
			fmt.Printf("    %s: %v\n", filepath.Base(failure.InputPath), failure.Err)
		}
	}
	return nil
}

func pdfEngineWarning(paths []string, engine compress.Engine) string {
	if engine != compress.EnginePDFCPU {
		return ""
	}
	for _, path := range paths {
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			return "Warning: Ghostscript was not found. PDF files will use pdfcpu, which optimizes structure but does not recompress or downscale images."
		}
	}
	return ""
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "dsf:", err)
		os.Exit(1)
	}
}
