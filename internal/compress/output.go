package compress

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// OutputPath returns the first unused output path next to inputPath.
func OutputPath(inputPath string) (string, error) {
	info, err := os.Stat(inputPath)
	if err != nil {
		return "", fmt.Errorf("inspect input %q: %w", inputPath, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("input %q is a directory", inputPath)
	}

	extension := filepath.Ext(inputPath)
	name := strings.TrimSuffix(filepath.Base(inputPath), extension)
	dir := filepath.Dir(inputPath)

	for suffix := 1; ; suffix++ {
		outputName := name + "_dsf"
		if suffix > 1 {
			outputName += "_" + strconv.Itoa(suffix)
		}
		candidate := filepath.Join(dir, outputName+extension)

		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("inspect output path %q: %w", candidate, err)
		}
	}
}
