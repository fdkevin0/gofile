package gofile

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (d *Downloader) downloadFile(ctx context.Context, file gofileRemoteFile) error {
	if file.Path == "" || file.Filename == "" || file.Link == "" {
		return fmt.Errorf("invalid file metadata")
	}

	if err := os.MkdirAll(file.Path, 0o755); err != nil {
		return fmt.Errorf("create file path: %w", err)
	}

	finalPath := filepath.Join(file.Path, file.Filename)
	if ok, err := d.verifyAndMaybeSkipExistingFile(finalPath, file); err != nil {
		_ = os.Remove(finalPath)
	} else if ok {
		return nil
	}

	tmpPath := finalPath + ".part"
	var partSize int64
	if info, err := os.Stat(tmpPath); err == nil {
		partSize = info.Size()
	}

	var lastErr error
	for i := 0; i < max(1, d.maxRetries); i++ {
		if err := d.downloadFileAttempt(ctx, file.Link, tmpPath, finalPath, partSize); err == nil {
			if err := d.validateDownloadedFile(finalPath, file); err != nil {
				lastErr = err
				_ = os.Remove(finalPath)
				continue
			}
			return nil
		} else {
			lastErr = err
		}
		if info, statErr := os.Stat(tmpPath); statErr == nil {
			partSize = info.Size()
		}
	}

	if lastErr != nil {
		return fmt.Errorf("exceeded retry limit: %w", lastErr)
	}
	return fmt.Errorf("exceeded retry limit")
}

func (d *Downloader) verifyAndMaybeSkipExistingFile(finalPath string, file gofileRemoteFile) (bool, error) {
	info, err := os.Stat(finalPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.IsDir() || info.Size() <= 0 {
		return false, nil
	}

	digest, err := computeFileDigest(finalPath)
	if err != nil {
		return false, err
	}
	if err := validateDigestAgainstRemote(digest, file); err != nil {
		return false, err
	}
	return true, nil
}

func (d *Downloader) validateDownloadedFile(finalPath string, file gofileRemoteFile) error {
	digest, err := computeFileDigest(finalPath)
	if err != nil {
		return err
	}
	return validateDigestAgainstRemote(digest, file)
}

func (d *Downloader) downloadFileAttempt(ctx context.Context, link, tmpPath, finalPath string, partSize int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return fmt.Errorf("create download request: %w", err)
	}
	d.applyBaseHeaders(req, d.token)
	if partSize > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", partSize))
	}

	resp, err := d.doRequestWithRetry(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if !isValidDownloadStatus(resp.StatusCode, partSize) {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	bodyReader := io.Reader(resp.Body)
	buffered := bufio.NewReader(resp.Body)
	head, _ := buffered.Peek(512)
	if isHTMLPayload(resp.Header.Get("Content-Type"), head) {
		return fmt.Errorf("unexpected HTML response body (possible auth failure or expired link)")
	}
	bodyReader = buffered

	effectivePartSize := partSize
	if partSize > 0 && resp.StatusCode == http.StatusOK {
		effectivePartSize = 0
	}

	totalSize, hasTotalSize, err := extractFileSize(resp.Header, effectivePartSize)
	if err != nil {
		return err
	}

	openFlag := os.O_CREATE | os.O_WRONLY
	if effectivePartSize > 0 {
		openFlag |= os.O_APPEND
	} else {
		openFlag |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmpPath, openFlag, 0o644)
	if err != nil {
		return fmt.Errorf("open temp file: %w", err)
	}
	if _, err := io.Copy(f, bodyReader); err != nil {
		_ = f.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	info, err := os.Stat(tmpPath)
	if err != nil {
		return fmt.Errorf("stat temp file: %w", err)
	}
	if hasTotalSize && info.Size() != totalSize {
		return fmt.Errorf("download incomplete: %d != %d", info.Size(), totalSize)
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return fmt.Errorf("finalize file: %w", err)
	}
	return nil
}

func isHTMLPayload(contentType string, prefix []byte) bool {
	if strings.Contains(strings.ToLower(contentType), "text/html") {
		return true
	}
	trimmed := bytes.TrimSpace(prefix)
	trimmedLower := bytes.ToLower(trimmed)
	return bytes.HasPrefix(trimmedLower, []byte("<!doctype html")) || bytes.HasPrefix(trimmedLower, []byte("<html"))
}

func isValidDownloadStatus(statusCode int, partSize int64) bool {
	switch statusCode {
	case http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusInternalServerError:
		return false
	}
	if partSize == 0 {
		return statusCode == http.StatusOK || statusCode == http.StatusPartialContent
	}
	return statusCode == http.StatusPartialContent || statusCode == http.StatusOK
}
