package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type MediaConfig struct {
	StorageRoot     string
	MaxPhotoSize    int64
	MaxVideoSize    int64
	MaxDocumentSize int64
}

func LoadMediaConfig() (MediaConfig, error) {

	root := os.Getenv("MEDIA_STORAGE_ROOT")

	if root == "" {
		root = "./data/attachments"
	}

	if strings.TrimSpace(root) == "" {
		return MediaConfig{}, fmt.Errorf(
			"MEDIA_STORAGE_ROOT cannot be blank",
		)
	}

	photoSize, err := mediaSizeFromEnv(
		"MEDIA_MAX_PHOTO_MB",
		20,
	)

	if err != nil {
		return MediaConfig{}, err
	}

	videoSize, err := mediaSizeFromEnv(
		"MEDIA_MAX_VIDEO_MB",
		200,
	)

	if err != nil {
		return MediaConfig{}, err
	}

	documentSize, err := mediaSizeFromEnv(
		"MEDIA_MAX_DOCUMENT_MB",
		50,
	)

	if err != nil {
		return MediaConfig{}, err
	}

	return MediaConfig{
		StorageRoot:     root,
		MaxPhotoSize:    photoSize,
		MaxVideoSize:    videoSize,
		MaxDocumentSize: documentSize,
	}, nil
}

func mediaSizeFromEnv(
	key string,
	defaultValue int64,
) (int64, error) {

	value := os.Getenv(key)

	if value == "" {
		return defaultValue * 1024 * 1024, nil
	}

	size, err := strconv.ParseInt(value, 10, 64)

	if err != nil || size <= 0 || size > 10240 {
		return 0, fmt.Errorf(
			"%s must be an integer between 1 and 10240",
			key,
		)
	}

	return size * 1024 * 1024, nil
}
