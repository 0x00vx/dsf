package compress

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func encodeDOCX(inputPath string, output io.Writer, level Level) error {
	archive, err := zip.OpenReader(inputPath)
	if err != nil {
		return fmt.Errorf("open DOCX package: %w", err)
	}

	hasContentTypes := false
	hasDocument := false
	for _, file := range archive.File {
		switch file.Name {
		case "[Content_Types].xml":
			hasContentTypes = true
		case "word/document.xml":
			hasDocument = true
		}
	}
	if !hasContentTypes || !hasDocument {
		err := fmt.Errorf("invalid DOCX package: missing required document entries")
		return errors.Join(err, archive.Close())
	}

	writer := zip.NewWriter(output)
	if err := writer.SetComment(archive.Comment); err != nil {
		return errors.Join(
			fmt.Errorf("preserve DOCX ZIP comment: %w", err),
			writer.Close(),
			archive.Close(),
		)
	}
	var processErr error
	for _, file := range archive.File {
		if processErr = repackageDOCXEntry(file, writer, level); processErr != nil {
			processErr = fmt.Errorf("process DOCX entry %q: %w", file.Name, processErr)
			break
		}
	}
	writerCloseErr := writer.Close()
	archiveCloseErr := archive.Close()
	if err := errors.Join(processErr, writerCloseErr, archiveCloseErr); err != nil {
		return fmt.Errorf("repackage DOCX: %w", err)
	}
	return nil
}

func repackageDOCXEntry(file *zip.File, writer *zip.Writer, level Level) error {
	extension := strings.ToLower(filepath.Ext(file.Name))
	isEmbeddedImage := strings.HasPrefix(strings.ToLower(file.Name), "word/media/") &&
		(extension == ".jpg" || extension == ".jpeg" || extension == ".png")
	if !isEmbeddedImage {
		return copyZipEntryRaw(file, writer)
	}

	reader, err := file.Open()
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return fmt.Errorf("read embedded image: %w", err)
	}

	compressed, err := recompressImageBytes(data, extension, level)
	if err != nil {
		return err
	}
	if len(compressed) >= len(data) {
		return copyZipEntryRaw(file, writer)
	}

	header := file.FileHeader
	header.Method = zip.Deflate
	entry, err := writer.CreateHeader(&header)
	if err != nil {
		return err
	}
	if _, err := entry.Write(compressed); err != nil {
		return fmt.Errorf("write compressed embedded image: %w", err)
	}
	return nil
}

func recompressImageBytes(data []byte, extension string, level Level) ([]byte, error) {
	switch extension {
	case ".jpg", ".jpeg":
		quality := level.jpegQuality()
		if quality == 0 {
			return nil, fmt.Errorf("invalid compression level %d", level)
		}
		return encodeJPEGBytes(data, quality)
	case ".png":
		if level > Strong {
			return nil, fmt.Errorf("invalid compression level %d", level)
		}
		return encodePNGBytes(data)
	default:
		return nil, fmt.Errorf("unsupported embedded image format %q", extension)
	}
}

func copyZipEntryRaw(file *zip.File, writer *zip.Writer) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	_, verifyErr := io.Copy(io.Discard, reader)
	closeErr := reader.Close()
	if err := errors.Join(verifyErr, closeErr); err != nil {
		return fmt.Errorf("verify ZIP entry: %w", err)
	}

	raw, err := file.OpenRaw()
	if err != nil {
		return err
	}
	header := file.FileHeader
	entry, err := writer.CreateRaw(&header)
	if err != nil {
		return err
	}
	if _, err := io.Copy(entry, raw); err != nil {
		return fmt.Errorf("copy ZIP entry data: %w", err)
	}
	return nil
}
