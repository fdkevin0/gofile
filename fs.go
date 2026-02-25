package gofile

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func dirHasFiles(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if dirHasFiles(filepath.Join(dir, entry.Name())) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

func listFilesRecursive(root string) []string {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	sort.Strings(files)
	return files
}

func extractFileSize(header http.Header, partSize int64) (int64, bool, error) {
	if partSize == 0 {
		contentLength := header.Get("Content-Length")
		if contentLength == "" {
			return 0, false, nil
		}
		size, err := strconv.ParseInt(contentLength, 10, 64)
		if err != nil {
			return 0, false, fmt.Errorf("invalid Content-Length: %w", err)
		}
		return size, true, nil
	}

	contentRange := header.Get("Content-Range")
	if contentRange != "" {
		parts := strings.Split(contentRange, "/")
		if len(parts) != 2 {
			return 0, false, fmt.Errorf("invalid Content-Range: %s", contentRange)
		}
		size, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, false, fmt.Errorf("invalid Content-Range total size: %w", err)
		}
		return size, true, nil
	}

	contentLength := header.Get("Content-Length")
	if contentLength == "" {
		return 0, false, nil
	}
	remain, err := strconv.ParseInt(contentLength, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("invalid Content-Length: %w", err)
	}
	return partSize + remain, true, nil
}
