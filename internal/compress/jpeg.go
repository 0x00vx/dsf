package compress

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
)

func encodeJPEG(inputPath string, output io.Writer, quality int, maxDimension MaxDimension) error {
	img, format, err := decodeImage(inputPath)
	if err != nil {
		return err
	}
	if format != "jpeg" {
		return fmt.Errorf("file extension indicates JPEG but content is %s", format)
	}

	metadata, err := readJPEGMetadata(inputPath)
	if err != nil {
		return err
	}
	return encodeJPEGImage(output, resizeImage(img, maxDimension), metadata, quality)
}

func encodeJPEGBytes(data []byte, quality int) ([]byte, error) {
	img, format, err := decodeImageReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode embedded JPEG: %w", err)
	}
	if format != "jpeg" {
		return nil, fmt.Errorf("embedded JPEG content is %s", format)
	}
	metadata, err := scanJPEGMetadata(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read embedded JPEG metadata: %w", err)
	}
	var output bytes.Buffer
	if err := encodeJPEGImage(&output, img, metadata, quality); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func encodeJPEGImage(output io.Writer, img image.Image, metadata [][]byte, quality int) error {
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: quality}); err != nil {
		return fmt.Errorf("encode JPEG: %w", err)
	}
	if err := writeJPEGWithMetadata(output, encoded.Bytes(), metadata); err != nil {
		return fmt.Errorf("write JPEG metadata: %w", err)
	}
	return nil
}

func readJPEGMetadata(path string) ([][]byte, error) {
	input, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open JPEG metadata %q: %w", path, err)
	}
	segments, readErr := scanJPEGMetadata(input)
	closeErr := input.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read JPEG metadata %q: %w", path, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close JPEG metadata %q: %w", path, closeErr)
	}
	return segments, nil
}

func scanJPEGMetadata(input io.Reader) ([][]byte, error) {
	reader := bufio.NewReader(input)
	var soi [2]byte
	if _, err := io.ReadFull(reader, soi[:]); err != nil {
		return nil, err
	}
	if soi != [2]byte{0xff, 0xd8} {
		return nil, fmt.Errorf("missing JPEG start marker")
	}

	var metadata [][]byte
	for {
		marker, err := readJPEGMarker(reader)
		if err != nil {
			return nil, err
		}
		switch {
		case marker == 0xda || marker == 0xd9:
			return metadata, nil
		case marker == 0x01 || marker >= 0xd0 && marker <= 0xd7:
			continue
		}

		var lengthBytes [2]byte
		if _, err := io.ReadFull(reader, lengthBytes[:]); err != nil {
			return nil, err
		}
		length := int(binary.BigEndian.Uint16(lengthBytes[:]))
		if length < 2 {
			return nil, fmt.Errorf("invalid JPEG segment length %d", length)
		}
		segment := make([]byte, 4+length-2)
		segment[0] = 0xff
		segment[1] = marker
		copy(segment[2:4], lengthBytes[:])
		if _, err := io.ReadFull(reader, segment[4:]); err != nil {
			return nil, err
		}
		if marker >= 0xe1 && marker <= 0xed || marker == 0xef || marker == 0xfe {
			metadata = append(metadata, segment)
		}
	}
}

func readJPEGMarker(reader *bufio.Reader) (byte, error) {
	prefix, err := reader.ReadByte()
	if err != nil {
		return 0, err
	}
	if prefix != 0xff {
		return 0, fmt.Errorf("invalid JPEG marker prefix 0x%02x", prefix)
	}

	marker, err := reader.ReadByte()
	for err == nil && marker == 0xff {
		marker, err = reader.ReadByte()
	}
	if err != nil {
		return 0, err
	}
	if marker == 0x00 {
		return 0, fmt.Errorf("unexpected stuffed byte in JPEG header")
	}
	return marker, nil
}

func writeJPEGWithMetadata(output io.Writer, encoded []byte, metadata [][]byte) error {
	if len(encoded) < 2 || encoded[0] != 0xff || encoded[1] != 0xd8 {
		return fmt.Errorf("encoded JPEG has no start marker")
	}
	offset := 2
	if len(encoded) >= 6 && encoded[offset] == 0xff && encoded[offset+1] == 0xe0 {
		length := int(binary.BigEndian.Uint16(encoded[offset+2 : offset+4]))
		if length < 2 || offset+2+length > len(encoded) {
			return fmt.Errorf("invalid encoded JPEG APP0 segment")
		}
		offset += 2 + length
	}

	if _, err := output.Write(encoded[:offset]); err != nil {
		return err
	}
	for _, segment := range metadata {
		if _, err := output.Write(segment); err != nil {
			return err
		}
	}
	_, err := output.Write(encoded[offset:])
	return err
}
