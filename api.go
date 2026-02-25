package gofile

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (d *Downloader) ensureAccountToken(ctx context.Context) (string, error) {
	if strings.TrimSpace(d.token) != "" {
		return d.token, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.apiBaseURL+"/accounts", nil)
	if err != nil {
		return "", fmt.Errorf("create account request: %w", err)
	}
	d.applyBaseHeaders(req, "")

	resp, err := d.doRequestWithRetry(req)
	if err != nil {
		return "", fmt.Errorf("account request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("account request failed with status %d", resp.StatusCode)
	}

	var envelope gofileAPIResponse
	if err := decodeJSONResponse(resp.Body, resp.Header.Get("Content-Encoding"), &envelope); err != nil {
		return "", fmt.Errorf("parse account response: %w", err)
	}
	if envelope.Status != "ok" {
		return "", fmt.Errorf("account response status is %q", envelope.Status)
	}

	var data gofileAccountData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return "", fmt.Errorf("parse account data: %w", err)
	}
	if strings.TrimSpace(data.Token) == "" {
		return "", fmt.Errorf("account token is empty")
	}

	d.token = data.Token
	return d.token, nil
}

func (d *Downloader) buildContentTree(
	ctx context.Context,
	parentDir string,
	contentID string,
	token string,
	password string,
	pathingCount map[string]int,
) ([]gofileRemoteFile, error) {
	content, err := d.fetchContent(ctx, contentID, token, password)
	if err != nil {
		return nil, err
	}

	if content.Password != "" && content.PasswordStatus != "" && content.PasswordStatus != "passwordOk" {
		return nil, fmt.Errorf("password protected content: %s", contentID)
	}

	if content.Type != "folder" {
		filePath := resolveNamingCollision(pathingCount, parentDir, content.Name, false)
		return []gofileRemoteFile{{
			Path:     filepath.Dir(filePath),
			Filename: filepath.Base(filePath),
			Link:     content.Link,
			Size:     content.Size,
			MD5:      content.MD5,
		}}, nil
	}

	absolutePath := resolveNamingCollision(pathingCount, parentDir, content.Name, true)
	if filepath.Base(parentDir) == contentID {
		absolutePath = parentDir
	}
	if err := os.MkdirAll(absolutePath, 0o755); err != nil {
		return nil, fmt.Errorf("create folder %s: %w", absolutePath, err)
	}

	var result []gofileRemoteFile
	keys := make([]string, 0, len(content.Children))
	for key := range content.Children {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		child := content.Children[key]
		if child.Type == "folder" {
			childFiles, err := d.buildContentTree(ctx, absolutePath, child.ID, token, password, pathingCount)
			if err != nil {
				return nil, err
			}
			result = append(result, childFiles...)
			continue
		}

		filePath := resolveNamingCollision(pathingCount, absolutePath, child.Name, false)
		result = append(result, gofileRemoteFile{
			Path:     filepath.Dir(filePath),
			Filename: filepath.Base(filePath),
			Link:     child.Link,
			Size:     child.Size,
			MD5:      child.MD5,
		})
	}

	return result, nil
}

func (d *Downloader) fetchContent(ctx context.Context, contentID, token, password string) (gofileContentData, error) {
	parsed, err := url.Parse(fmt.Sprintf("%s/contents/%s", d.apiBaseURL, contentID))
	if err != nil {
		return gofileContentData{}, fmt.Errorf("build content url: %w", err)
	}
	q := parsed.Query()
	q.Set("cache", "true")
	q.Set("sortField", "createTime")
	q.Set("sortDirection", "1")
	if password != "" {
		q.Set("password", hashPassword(password))
	}
	parsed.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return gofileContentData{}, fmt.Errorf("create content request: %w", err)
	}
	d.applyBaseHeaders(req, token)
	req.Header.Set("X-Website-Token", "4fd6sg89d7s6")

	resp, err := d.doRequestWithRetry(req)
	if err != nil {
		return gofileContentData{}, fmt.Errorf("content request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gofileContentData{}, fmt.Errorf("content request failed with status %d", resp.StatusCode)
	}

	var envelope gofileAPIResponse
	if err := decodeJSONResponse(resp.Body, resp.Header.Get("Content-Encoding"), &envelope); err != nil {
		return gofileContentData{}, fmt.Errorf("parse content response: %w", err)
	}
	if envelope.Status != "ok" {
		return gofileContentData{}, fmt.Errorf("content response status is %q", envelope.Status)
	}

	var data gofileContentData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return gofileContentData{}, fmt.Errorf("parse content data: %w", err)
	}
	return data, nil
}

func (d *Downloader) doRequestWithRetry(req *http.Request) (*http.Response, error) {
	attempts := max(1, d.maxRetries)
	var lastErr error

	for i := 0; i < attempts; i++ {
		cloned := req.Clone(req.Context())
		resp, err := d.httpClient.Do(cloned)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !isRetryableNetError(err) {
			break
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("unknown request error")
	}
	return nil, lastErr
}

func decodeJSONResponse(body io.Reader, contentEncoding string, target any) error {
	reader := bufio.NewReader(body)
	useGzip := hasGzipEncoding(contentEncoding)
	if !useGzip {
		if signature, err := reader.Peek(2); err == nil && len(signature) == 2 && signature[0] == 0x1f && signature[1] == 0x8b {
			useGzip = true
		}
	}

	var payload io.Reader = reader
	if useGzip {
		gzReader, err := gzip.NewReader(reader)
		if err != nil {
			return fmt.Errorf("create gzip reader: %w", err)
		}
		defer gzReader.Close()
		payload = gzReader
	}

	return json.NewDecoder(payload).Decode(target)
}

func hasGzipEncoding(contentEncoding string) bool {
	if strings.TrimSpace(contentEncoding) == "" {
		return false
	}
	for _, part := range strings.Split(contentEncoding, ",") {
		token := strings.ToLower(strings.TrimSpace(part))
		if token == "gzip" || token == "x-gzip" {
			return true
		}
	}
	return false
}

func (d *Downloader) applyBaseHeaders(req *http.Request, token string) {
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("Accept-Encoding", "gzip")
	if d.userAgent != "" {
		req.Header.Set("User-Agent", d.userAgent)
	} else {
		req.Header.Set("User-Agent", "Mozilla/5.0")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Cookie", "accountToken="+token)
	}
}

func resolveNamingCollision(pathingCount map[string]int, parentDir, childName string, isDir bool) string {
	targetPath := filepath.Join(parentDir, childName)
	count, exists := pathingCount[targetPath]
	if !exists {
		pathingCount[targetPath] = 0
		return targetPath
	}

	count++
	pathingCount[targetPath] = count
	if isDir {
		return fmt.Sprintf("%s(%d)", targetPath, count)
	}

	ext := filepath.Ext(targetPath)
	base := strings.TrimSuffix(targetPath, ext)
	return fmt.Sprintf("%s(%d)%s", base, count, ext)
}

func hashPassword(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

func isRetryableNetError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return false
}
