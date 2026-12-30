package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dsf/internal/compress"
)

func TestListFiles(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"photo.JPG":        "image",
		"notes.txt":        "text",
		"résumé photo.png": "png",
		"scan.pdf":         "pdf",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("create test file: %v", err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subfolder"), 0o700); err != nil {
		t.Fatalf("create test subdirectory: %v", err)
	}

	files, err := ListFiles(dir)
	if err != nil {
		t.Fatalf("ListFiles() error = %v", err)
	}
	if len(files) != 4 {
		t.Fatalf("ListFiles() returned %d files, want 4", len(files))
	}

	gotNames := []string{files[0].Name, files[1].Name, files[2].Name, files[3].Name}
	wantNames := []string{"notes.txt", "photo.JPG", "résumé photo.png", "scan.pdf"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("file order = %#v, want %#v", gotNames, wantNames)
	}
	if files[0].Supported || !files[1].Supported || !files[2].Supported || !files[3].Supported {
		t.Fatalf("unexpected support flags: %#v", files)
	}
	if files[1].Type != "JPG" || files[1].Size != int64(len("image")) {
		t.Fatalf("photo metadata = %#v", files[1])
	}
}

func TestPickerSelectAllSkipsUnsupported(t *testing.T) {
	model := newPickerModel([]File{
		{Name: "photo.jpg", Supported: true},
		{Name: "notes.txt", Supported: false},
		{Name: "scan.png", Supported: true},
	})

	model.handleKey("a")
	got := model.selectedFiles()
	if len(got) != 2 || got[0].Name != "photo.jpg" || got[1].Name != "scan.png" {
		t.Fatalf("select all returned %#v", got)
	}

	model.cursor = 1
	model.handleKey(" ")
	if len(model.selected) != 2 {
		t.Fatalf("space selected an unsupported file: %#v", model.selected)
	}

	model.handleKey("a")
	if len(model.selected) != 0 {
		t.Fatalf("second select-all press should clear all selections, got %#v", model.selected)
	}
}

func TestPickerEnterRequiresSelectionAndEscapeCancels(t *testing.T) {
	model := newPickerModel([]File{{Name: "photo.jpg", Supported: true}})
	if cmd := model.handleKey("enter"); cmd != nil || model.confirmed {
		t.Fatal("Enter should not continue without a selection")
	}
	model.handleKey(" ")
	if cmd := model.handleKey("enter"); cmd == nil || !model.confirmed {
		t.Fatal("Enter should continue after a supported file is selected")
	}

	model = newPickerModel([]File{{Name: "photo.jpg", Supported: true}})
	model.handleKey("esc")
	if !model.canceled {
		t.Fatal("Esc should cancel the picker")
	}
}

func TestPickerViewMarksUnsupportedFiles(t *testing.T) {
	model := newPickerModel([]File{
		{Name: "photo.jpg", Type: "JPG", Size: 10, Supported: true},
		{Name: "notes.txt", Type: "TXT", Size: 5},
	})

	view := model.View().Content
	if !strings.Contains(view, "photo.jpg") || !strings.Contains(view, "notes.txt [unsupported]") {
		t.Fatalf("picker view does not show file names and unsupported status:\n%s", view)
	}
}

func TestLevelPickerDefaultsToMedium(t *testing.T) {
	model := &levelPickerModel{cursor: 1}
	model.handleKey("enter")
	if !model.confirmed || model.level.String() != "Medium" {
		t.Fatalf("default level = %q, confirmed = %t", model.level, model.confirmed)
	}
}

func TestMaxDimensionPickerDefaultsToOriginalAndOffersLimits(t *testing.T) {
	model := &maxDimensionPickerModel{}
	if cmd := model.handleKey("enter"); cmd == nil ||
		!model.confirmed || model.maxDimension != compress.KeepOriginalSize {
		t.Fatalf("default maximum dimension = %d, confirmed = %t", model.maxDimension, model.confirmed)
	}

	model = &maxDimensionPickerModel{}
	model.handleKey("down")
	model.handleKey("enter")
	if model.maxDimension != compress.MaxDimension1920 {
		t.Fatalf("second option = %d, want %d", model.maxDimension, compress.MaxDimension1920)
	}

	model = &maxDimensionPickerModel{}
	model.handleKey("down")
	model.handleKey("down")
	model.handleKey("enter")
	if model.maxDimension != compress.MaxDimension1280 {
		t.Fatalf("third option = %d, want %d", model.maxDimension, compress.MaxDimension1280)
	}

	view := (&maxDimensionPickerModel{}).View().Content
	for _, option := range []string{"Keep original size", "Maximum 1920 px", "Maximum 1280 px"} {
		if !strings.Contains(view, option) {
			t.Fatalf("size picker does not show %q:\n%s", option, view)
		}
	}
}
