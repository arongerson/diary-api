package domain

import (
	"bytes"
	"encoding/binary"
	"net/http"
)

const SignatureReadSize = 4096

func ValidateFileSignature(
	format FileFormat,
	header []byte,
) error {

	if len(header) == 0 {
		return ErrInvalidFileContent
	}

	detected := http.DetectContentType(header)

	valid := false

	switch format.ContentType {

	case "image/jpeg":
		valid = detected == "image/jpeg"

	case "image/png":
		valid = detected == "image/png"

	case "image/webp":
		valid = detected == "image/webp"

	case "application/pdf":
		valid = bytes.HasPrefix(
			header,
			[]byte("%PDF-"),
		)

	case "video/webm":
		valid = detected == "video/webm"

	case "image/heic":
		valid = hasFileBrand(
			header,
			"heic", "heix", "hevc", "hevx",
			"heim", "heis", "hevm", "hevs",
		)

	case "image/heif":
		valid = hasFileBrand(
			header,
			"mif1", "msf1",
			"heic", "heix", "hevc", "hevx",
		)

	case "video/quicktime":
		valid = hasFileBrand(header, "qt  ")

	case "video/mp4":
		valid = hasFileBrand(
			header,
			"isom", "iso2", "iso3",
			"iso4", "iso5", "iso6",
			"mp41", "mp42",
			"avc1", "M4V ",
			"dash",
		)
	}

	if !valid {
		return ErrInvalidFileContent
	}

	return nil
}

func hasFileBrand(
	header []byte,
	allowedBrands ...string,
) bool {

	if len(header) < 16 {
		return false
	}

	if string(header[4:8]) != "ftyp" {
		return false
	}

	boxSize := uint64(
		binary.BigEndian.Uint32(header[:4]),
	)

	if boxSize < 16 ||
		boxSize > uint64(len(header)) {
		return false
	}

	matches := func(brand string) bool {

		for _, allowed := range allowedBrands {
			if brand == allowed {
				return true
			}
		}

		return false
	}

	// Major brand.
	if matches(string(header[8:12])) {
		return true
	}

	// Compatible brands.
	// Bytes 12-15 contain the minor version.
	for offset := 16; offset+4 <= int(boxSize); offset += 4 {

		if matches(string(header[offset : offset+4])) {
			return true
		}
	}

	return false
}
