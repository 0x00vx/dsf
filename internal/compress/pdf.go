package compress

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func pdfEncoder(inputPath string, level Level) (Engine, func(io.Writer) error) {
	if executable := findGhostscript(); executable != "" {
		return EngineGhostscript, func(output io.Writer) error {
			return encodePDFWithGhostscript(executable, inputPath, output, level)
		}
	}
	return EnginePDFCPU, func(output io.Writer) error {
		return encodePDFWithPDFCPU(inputPath, output)
	}
}

// PDFEngine reports which PDF engine is currently available on PATH.
func PDFEngine() Engine {
	if findGhostscript() != "" {
		return EngineGhostscript
	}
	return EnginePDFCPU
}

func encodePDFWithPDFCPU(inputPath string, output io.Writer) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("open PDF: %w", err)
	}

	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return errors.Join(fmt.Errorf("load pdfcpu configuration: %w", err), input.Close())
	}
	optimizeErr := api.Optimize(context.Background(), input, output, conf, nil)
	closeErr := input.Close()
	if err := errors.Join(optimizeErr, closeErr); err != nil {
		return fmt.Errorf("optimize PDF: %w", err)
	}
	return nil
}

func findGhostscript() string {
	for _, name := range []string{"gswin64c.exe", "gswin32c.exe"} {
		if executable, err := exec.LookPath(name); err == nil {
			return executable
		}
	}
	return ""
}

func encodePDFWithGhostscript(executable, inputPath string, output io.Writer, level Level) error {
	temp, err := os.CreateTemp(filepath.Dir(inputPath), ".dsf-ghostscript-*.pdf")
	if err != nil {
		return fmt.Errorf("create temporary Ghostscript output: %w", err)
	}
	tempPath := temp.Name()
	if err := temp.Close(); err != nil {
		return cleanupGhostscriptTemp(tempPath, fmt.Errorf("close temporary Ghostscript output: %w", err))
	}
	args, err := ghostscriptArguments(inputPath, tempPath, level)
	if err != nil {
		return cleanupGhostscriptTemp(tempPath, err)
	}

	command := exec.CommandContext(context.Background(), executable, args...)
	var stderr limitedBuffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			err = fmt.Errorf("%w: %s", err, message)
		}
		return cleanupGhostscriptTemp(tempPath, fmt.Errorf("run Ghostscript: %w", err))
	}

	optimized, err := os.Open(tempPath)
	if err != nil {
		return cleanupGhostscriptTemp(tempPath, fmt.Errorf("open Ghostscript output: %w", err))
	}
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return cleanupGhostscriptTemp(tempPath, errors.Join(
			fmt.Errorf("load pdfcpu validation configuration: %w", err),
			optimized.Close(),
		))
	}
	if err := api.Validate(context.Background(), optimized, conf, nil); err != nil {
		return cleanupGhostscriptTemp(tempPath, errors.Join(
			fmt.Errorf("validate Ghostscript output: %w", err),
			optimized.Close(),
		))
	}
	if _, err := optimized.Seek(0, io.SeekStart); err != nil {
		return cleanupGhostscriptTemp(tempPath, errors.Join(
			fmt.Errorf("rewind Ghostscript output: %w", err),
			optimized.Close(),
		))
	}
	_, copyErr := io.Copy(output, optimized)
	closeErr := optimized.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return cleanupGhostscriptTemp(tempPath, fmt.Errorf("read Ghostscript output: %w", err))
	}
	return cleanupGhostscriptTemp(tempPath, nil)
}

func ghostscriptArguments(inputPath, outputPath string, level Level) ([]string, error) {
	setting := ""
	switch level {
	case Light:
		setting = "/printer"
	case Medium:
		setting = "/ebook"
	case Strong:
		setting = "/screen"
	default:
		return nil, fmt.Errorf("invalid compression level %d", level)
	}
	return []string{
		"-dSAFER",
		"-dBATCH",
		"-dNOPAUSE",
		"-dQUIET",
		"-sDEVICE=pdfwrite",
		"-dCompatibilityLevel=1.7",
		"-dPDFSETTINGS=" + setting,
		"-sOutputFile=" + outputPath,
		inputPath,
	}, nil
}

func cleanupGhostscriptTemp(path string, cause error) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		cause = errors.Join(cause, fmt.Errorf("remove temporary Ghostscript output %q: %w", path, err))
	}
	return cause
}

type limitedBuffer struct {
	bytes.Buffer
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	const limit = 64 * 1024
	remaining := limit - buffer.Len()
	if remaining > 0 {
		if len(data) > remaining {
			_, _ = buffer.Buffer.Write(data[:remaining])
		} else {
			_, _ = buffer.Buffer.Write(data)
		}
	}
	return len(data), nil
}
