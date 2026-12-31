package app

import (
	"errors"
	"strings"
)

var (
	ErrInvalidPath = errors.New("invalid path")
	ErrInvalidName = errors.New(`name must not be empty, ".", "..", or contain "/"`)
)

// CleanPrefix normalises a folder path from the request into an S3 prefix: no leading slash,
// no empty segments, and a trailing slash unless it is the bucket root ("").
func CleanPrefix(raw string) (string, error) {
	var segments []string

	for seg := range strings.SplitSeq(raw, "/") {
		switch seg {
		case "":
			continue
		case ".", "..":
			return "", ErrInvalidPath
		}

		segments = append(segments, seg)
	}

	if len(segments) == 0 {
		return "", nil
	}

	return strings.Join(segments, "/") + "/", nil
}

// cleanKey validates an object key from the request. Keys are passed back verbatim from listings,
// so only the shapes this UI never produces are rejected.
func cleanKey(raw string) (string, error) {
	if raw == "" || strings.HasPrefix(raw, "/") {
		return "", ErrInvalidPath
	}

	return raw, nil
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") || len(name) > 255 {
		return ErrInvalidName
	}

	return nil
}

// ParentPrefix returns the folder containing key ("a/b/" and "a/b.txt" both give "a/").
func ParentPrefix(key string) string {
	trimmed := strings.TrimSuffix(key, "/")

	i := strings.LastIndex(trimmed, "/")
	if i < 0 {
		return ""
	}

	return trimmed[:i+1]
}

// folderPath is CleanPrefix for changes to a folder, which must never apply to the whole bucket.
func folderPath(raw string) (string, error) {
	folder, err := CleanPrefix(raw)
	if err != nil || folder == "" {
		return "", ErrInvalidPath
	}

	return folder, nil
}
