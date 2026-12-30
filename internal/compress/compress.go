package compress

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Level controls the image compression strength.
type Level uint8

const (
	Light Level = iota
	Medium
	Strong
)

// MaxDimension limits the longest image edge in pixels.
type MaxDimension int

const (
	KeepOriginalSize MaxDimension = 0
	MaxDimension1920 MaxDimension = 1920
	MaxDimension1280 MaxDimension = 1280
)

// Engine identifies the implementation used to process a file.
type Engine string

const (
	EngineGo          Engine = "Go"
	EnginePDFCPU      Engine = "pdfcpu"
	EngineGhostscript Engine = "Ghostscript"
)

func (level Level) String() string {
	switch level {
	case Light:
		return "Light"
	case Medium:
		return "Medium"
	case Strong:
		return "Strong"
	default:
		return "Unknown"
	}
}

func (level Level) jpegQuality() int {
	switch level {
	case Light:
		return 85
	case Medium:
		return 75
	case Strong:
		return 60
	default:
		return 0
	}
}

// Result describes the processing outcome for one input file.
type Result struct {
	InputPath        string
	OutputPath       string
	InputSize        int64
	OutputSize       int64
	Engine           Engine
	AlreadyOptimized bool
	Err              error
}

// ProcessFiles processes each path concurrently, with no more workers than CPUs.
func ProcessFiles(paths []string, level Level, maxDimension MaxDimension) <-chan Result {
	results := make(chan Result)
	if len(paths) == 0 {
		close(results)
		return results
	}

	go func() {
		defer close(results)
		jobs := make(chan string)
		workerCount := min(runtime.NumCPU(), len(paths))
		var workers sync.WaitGroup
		workers.Add(workerCount)
		for range workerCount {
			go func() {
				defer workers.Done()
				for path := range jobs {
					results <- ProcessFile(path, level, maxDimension)
				}
			}()
		}

		for _, path := range paths {
			jobs <- path
		}
		close(jobs)
		workers.Wait()
	}()
	return results
}

// ProcessFile compresses one supported image, DOCX, or PDF without changing the input.
func ProcessFile(inputPath string, level Level, maxDimension MaxDimension) Result {
	result := Result{InputPath: inputPath}
	info, err := os.Stat(inputPath)
	if err != nil {
		result.Err = fmt.Errorf("inspect input: %w", err)
		return result
	}
	if info.IsDir() {
		result.Err = errors.New("input is a directory")
		return result
	}
	result.InputSize = info.Size()
	result.OutputSize = info.Size()
	if level > Strong {
		result.Err = fmt.Errorf("invalid compression level %d", level)
		return result
	}
	if maxDimension != KeepOriginalSize &&
		maxDimension != MaxDimension1920 &&
		maxDimension != MaxDimension1280 {
		result.Err = fmt.Errorf("invalid maximum image dimension %d", maxDimension)
		return result
	}

	extension := strings.ToLower(filepath.Ext(inputPath))
	var encode func(io.Writer) error
	switch extension {
	case ".jpg", ".jpeg":
		result.Engine = EngineGo
		quality := level.jpegQuality()
		if quality == 0 {
			result.Err = fmt.Errorf("invalid compression level %d", level)
			return result
		}
		encode = func(writer io.Writer) error {
			return encodeJPEG(inputPath, writer, quality, maxDimension)
		}
	case ".png":
		result.Engine = EngineGo
		if level > Strong {
			result.Err = fmt.Errorf("invalid compression level %d", level)
			return result
		}
		encode = func(writer io.Writer) error {
			return encodePNG(inputPath, writer, maxDimension)
		}
	case ".docx":
		result.Engine = EngineGo
		encode = func(writer io.Writer) error {
			return encodeDOCX(inputPath, writer, level)
		}
	case ".pdf":
		result.Engine, encode = pdfEncoder(inputPath, level)
	default:
		result.Err = fmt.Errorf("unsupported format %q", extension)
		return result
	}

	tempPath, tempSize, err := encodeToTemp(inputPath, encode)
	if err != nil {
		result.Err = err
		return result
	}
	if tempSize >= result.InputSize {
		result.AlreadyOptimized = true
		if err := os.Remove(tempPath); err != nil {
			result.Err = fmt.Errorf("remove temporary output %q: %w", tempPath, err)
		}
		return result
	}

	outputPath, outputFile, err := createOutputFile(inputPath, 0o666)
	if err != nil {
		result.Err = errors.Join(err, removeTempFile(tempPath))
		return result
	}
	tempFile, err := os.Open(tempPath)
	if err != nil {
		result.Err = cleanupOutput(outputPath, outputFile, errors.Join(
			fmt.Errorf("open temporary output %q: %w", tempPath, err),
			removeTempFile(tempPath),
		))
		return result
	}

	_, copyErr := io.Copy(outputFile, tempFile)
	tempCloseErr := tempFile.Close()
	outputCloseErr := outputFile.Close()
	if err := errors.Join(copyErr, tempCloseErr, outputCloseErr); err != nil {
		result.Err = cleanupOutput(outputPath, nil, errors.Join(
			fmt.Errorf("write output %q: %w", outputPath, err),
			removeTempFile(tempPath),
		))
		return result
	}
	if err := os.Remove(tempPath); err != nil {
		result.Err = cleanupOutput(outputPath, nil, fmt.Errorf("remove temporary output %q: %w", tempPath, err))
		return result
	}

	result.OutputPath = outputPath
	result.OutputSize = tempSize
	return result
}

func encodeToTemp(inputPath string, encode func(io.Writer) error) (string, int64, error) {
	temp, err := os.CreateTemp(filepath.Dir(inputPath), ".dsf-*.tmp")
	if err != nil {
		return "", 0, fmt.Errorf("create temporary output next to %q: %w", inputPath, err)
	}
	tempPath := temp.Name()
	if err := encode(temp); err != nil {
		return "", 0, cleanupTemp(temp, tempPath, fmt.Errorf("encode %q: %w", inputPath, err))
	}
	if err := temp.Sync(); err != nil {
		return "", 0, cleanupTemp(temp, tempPath, fmt.Errorf("flush temporary output %q: %w", tempPath, err))
	}
	if err := temp.Close(); err != nil {
		return "", 0, cleanupTemp(nil, tempPath, fmt.Errorf("close temporary output %q: %w", tempPath, err))
	}
	info, err := os.Stat(tempPath)
	if err != nil {
		return "", 0, cleanupTemp(nil, tempPath, fmt.Errorf("inspect temporary output %q: %w", tempPath, err))
	}
	return tempPath, info.Size(), nil
}

func cleanupTemp(temp *os.File, tempPath string, cause error) error {
	if temp != nil {
		if err := temp.Close(); err != nil {
			cause = errors.Join(cause, fmt.Errorf("close temporary output %q: %w", tempPath, err))
		}
	}
	if err := removeTempFile(tempPath); err != nil {
		cause = errors.Join(cause, err)
	}
	return cause
}

func removeTempFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove temporary output %q: %w", path, err)
	}
	return nil
}

func cleanupOutput(path string, output *os.File, cause error) error {
	if output != nil {
		if err := output.Close(); err != nil {
			cause = errors.Join(cause, fmt.Errorf("close incomplete output %q: %w", path, err))
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		cause = errors.Join(cause, fmt.Errorf("remove incomplete output %q: %w", path, err))
	}
	return cause
}

func createOutputFile(inputPath string, permission os.FileMode) (string, *os.File, error) {
	extension := filepath.Ext(inputPath)
	name := strings.TrimSuffix(filepath.Base(inputPath), extension)
	dir := filepath.Dir(inputPath)

	for suffix := 1; ; suffix++ {
		outputName := name + "_dsf"
		if suffix > 1 {
			outputName += fmt.Sprintf("_%d", suffix)
		}
		path := filepath.Join(dir, outputName+extension)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, permission)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("create output %q: %w", path, err)
		}
		return path, file, nil
	}
}
