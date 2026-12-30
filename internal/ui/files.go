package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var supportedExtensions = map[string]struct{}{
	".docx": {},
	".jpeg": {},
	".jpg":  {},
	".pdf":  {},
	".png":  {},
}

// File describes a top-level file and whether the current phase can process it.
type File struct {
	Name      string
	Path      string
	Type      string
	Size      int64
	Supported bool
}

// ListFiles returns the files directly inside dir, sorted by name.
func ListFiles(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read directory %q: %w", dir, err)
	}

	files := make([]File, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect %q: %w", path, err)
		}
		if info.IsDir() {
			continue
		}

		extension := strings.ToLower(filepath.Ext(entry.Name()))
		fileType := "FILE"
		if extension != "" {
			fileType = strings.TrimPrefix(strings.ToUpper(extension), ".")
		}
		_, supported := supportedExtensions[extension]

		files = append(files, File{
			Name:      entry.Name(),
			Path:      path,
			Type:      fileType,
			Size:      info.Size(),
			Supported: supported,
		})
	}

	return files, nil
}

func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, nextUnit := range units {
		value /= unit
		if value < unit || nextUnit == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, nextUnit)
		}
	}
	return fmt.Sprintf("%d B", size)
}
