package domain

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestValidateFileSignature(t *testing.T) {

	tests := []struct {
		name     string
		filename string
		header   []byte
		wantErr  error
	}{
		{
			name:     "jpeg",
			filename: "photo.jpg",
			header:   []byte{0xff, 0xd8, 0xff, 0xe0},
		},
		{
			name:     "png",
			filename: "photo.png",
			header: []byte{
				0x89, 0x50, 0x4e, 0x47,
				0x0d, 0x0a, 0x1a, 0x0a,
			},
		},
		{
			name:     "pdf",
			filename: "receipt.pdf",
			header:   []byte("%PDF-1.7\n"),
		},
		{
			name:     "mp4",
			filename: "video.mp4",
			header:   testFileTypeBox("mp42"),
		},
		{
			name:     "quicktime",
			filename: "video.mov",
			header:   testFileTypeBox("qt  "),
		},
		{
			name:     "heic",
			filename: "photo.heic",
			header:   testFileTypeBox("heic"),
		},
		{
			name:     "heif",
			filename: "photo.heif",
			header:   testFileTypeBox("mif1"),
		},
		{
			name:     "fake_pdf",
			filename: "receipt.pdf",
			header:   []byte("This is plain text"),
			wantErr:  ErrInvalidFileContent,
		},
		{
			name:     "renamed_executable",
			filename: "receipt.pdf",
			header:   []byte("MZ"),
			wantErr:  ErrInvalidFileContent,
		},
		{
			name:     "wrong_image_format",
			filename: "photo.png",
			header:   []byte{0xff, 0xd8, 0xff},
			wantErr:  ErrInvalidFileContent,
		},
		{
			name:     "wrong_video_format",
			filename: "video.mp4",
			header:   testFileTypeBox("qt  "),
			wantErr:  ErrInvalidFileContent,
		},
		{
			name:     "empty_content",
			filename: "photo.jpg",
			wantErr:  ErrInvalidFileContent,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			format, err := ResolveFileFormat(
				tt.filename,
			)

			if err != nil {
				t.Fatal(err)
			}

			err = ValidateFileSignature(
				format,
				tt.header,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func testFileTypeBox(brand string) []byte {

	header := make([]byte, 20)

	binary.BigEndian.PutUint32(
		header[:4],
		uint32(len(header)),
	)

	copy(header[4:8], "ftyp")
	copy(header[8:12], brand)
	copy(header[16:20], brand)

	return header
}
