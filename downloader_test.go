package gofile

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestExtractContentID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
		want string
		ok   bool
	}{
		{name: "basic", url: "https://gofile.io/d/abc123", want: "abc123", ok: true},
		{name: "www", url: "https://www.gofile.io/d/XYZ987", want: "XYZ987", ok: true},
		{name: "invalid", url: "https://example.com/d/abc123", ok: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ExtractContentID(tt.url)
			if tt.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.ok && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if tt.ok && got != tt.want {
				t.Fatalf("unexpected content id: %q", got)
			}
		})
	}
}

func TestEnsureAccountTokenParsesGzipResponse(t *testing.T) {
	d := &Downloader{
		maxRetries: 1,
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPost {
					t.Fatalf("unexpected method: %s", req.Method)
				}
				if req.URL.String() != "https://api.gofile.io/accounts" {
					t.Fatalf("unexpected url: %s", req.URL.String())
				}

				body := mustGzipJSON(t, map[string]any{
					"status": "ok",
					"data": map[string]any{
						"token": "tok-test-123",
					},
				})
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(body)),
				}
				resp.Header.Set("Content-Encoding", "gzip")
				return resp, nil
			}),
		},
		apiBaseURL: "https://api.gofile.io",
	}

	token, err := d.ensureAccountToken(context.Background())
	if err != nil {
		t.Fatalf("ensureAccountToken failed: %v", err)
	}
	if token != "tok-test-123" {
		t.Fatalf("unexpected token: %s", token)
	}
}

func TestFetchContentParsesGzipWithoutHeader(t *testing.T) {
	d := &Downloader{
		maxRetries: 1,
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet {
					t.Fatalf("unexpected method: %s", req.Method)
				}
				if !strings.HasPrefix(req.URL.String(), "https://api.gofile.io/contents/abc123") {
					t.Fatalf("unexpected url: %s", req.URL.String())
				}

				body := mustGzipJSON(t, map[string]any{
					"status": "ok",
					"data": map[string]any{
						"id":       "abc123",
						"type":     "folder",
						"name":     "root",
						"children": map[string]any{},
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}),
		},
		apiBaseURL: "https://api.gofile.io",
	}

	content, err := d.fetchContent(context.Background(), "abc123", "token-1", "")
	if err != nil {
		t.Fatalf("fetchContent failed: %v", err)
	}
	if content.ID != "abc123" {
		t.Fatalf("unexpected content id: %s", content.ID)
	}
	if content.Type != "folder" {
		t.Fatalf("unexpected content type: %s", content.Type)
	}
}

func TestDownloadFileFallbackToFullWhenRangeIgnored(t *testing.T) {
	tmpDir := t.TempDir()
	d := &Downloader{
		maxRetries: 1,
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if got := req.Header.Get("Range"); got != "bytes=3-" {
					t.Fatalf("unexpected range header: %q", got)
				}
				payload := []byte("abcdef")
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(payload)),
				}
				resp.Header.Set("Content-Length", "6")
				return resp, nil
			}),
		},
	}

	file := gofileRemoteFile{
		Path:     tmpDir,
		Filename: "video.mp4",
		Link:     "https://example.com/download/video.mp4",
	}
	partPath := filepath.Join(tmpDir, "video.mp4.part")
	if err := os.WriteFile(partPath, []byte("abc"), 0o644); err != nil {
		t.Fatalf("write part file: %v", err)
	}

	if err := d.downloadFile(context.Background(), file); err != nil {
		t.Fatalf("downloadFile failed: %v", err)
	}

	finalPath := filepath.Join(tmpDir, "video.mp4")
	got, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if string(got) != "abcdef" {
		t.Fatalf("unexpected final file content: %q", string(got))
	}
}

func TestDownloadFileRejectsHTMLResponse(t *testing.T) {
	tmpDir := t.TempDir()
	d := &Downloader{
		maxRetries: 1,
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				body := "<html><body>forbidden</body></html>"
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
				}
				resp.Header.Set("Content-Type", "text/html; charset=utf-8")
				resp.Header.Set("Content-Length", "35")
				return resp, nil
			}),
		},
	}

	file := gofileRemoteFile{
		Path:     tmpDir,
		Filename: "video.mp4",
		Link:     "https://example.com/download/video.mp4",
	}

	err := d.downloadFile(context.Background(), file)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "unexpected HTML response body") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadFileSkipsWhenExistingDigestMatches(t *testing.T) {
	tmpDir := t.TempDir()
	requestCount := 0
	d := &Downloader{
		maxRetries: 1,
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				requestCount++
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("abcdef")),
				}
				resp.Header.Set("Content-Length", "6")
				return resp, nil
			}),
		},
	}

	file := gofileRemoteFile{
		Path:     tmpDir,
		Filename: "skip.bin",
		Link:     "https://example.com/download/skip.bin",
		Size:     6,
	}

	if err := d.downloadFile(context.Background(), file); err != nil {
		t.Fatalf("first downloadFile failed: %v", err)
	}
	if requestCount != 1 {
		t.Fatalf("unexpected request count after first download: %d", requestCount)
	}

	if err := d.downloadFile(context.Background(), file); err != nil {
		t.Fatalf("second downloadFile failed: %v", err)
	}
	if requestCount != 1 {
		t.Fatalf("expected second pull to skip network request, count=%d", requestCount)
	}
}

func TestDownloadURLEndToEndSingleFile(t *testing.T) {
	d := New(Config{MaxRetries: 1})
	d.apiBaseURL = "https://api.gofile.io"
	d.httpClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch {
			case req.Method == http.MethodPost && req.URL.String() == "https://api.gofile.io/accounts":
				body, _ := json.Marshal(map[string]any{
					"status": "ok",
					"data": map[string]any{
						"token": "tok-1",
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			case req.Method == http.MethodGet && strings.HasPrefix(req.URL.String(), "https://api.gofile.io/contents/abc123"):
				body, _ := json.Marshal(map[string]any{
					"status": "ok",
					"data": map[string]any{
						"id":   "abc123",
						"type": "folder",
						"name": "root",
						"children": map[string]any{
							"child-1": map[string]any{
								"id":   "file-1",
								"type": "file",
								"name": "payload.bin",
								"link": "https://files.example/payload.bin",
								"size": 6,
								"md5":  "e80b5017098950fc58aad83c8c14978e",
							},
						},
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			case req.Method == http.MethodGet && req.URL.String() == "https://files.example/payload.bin":
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("abcdef")),
				}
				resp.Header.Set("Content-Length", "6")
				return resp, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("not found")),
				}, nil
			}
		}),
	}

	tmpDir := t.TempDir()
	res, err := d.DownloadURL(context.Background(), "https://gofile.io/d/abc123", tmpDir)
	if err != nil {
		t.Fatalf("DownloadURL failed: %v", err)
	}
	if res.ContentID != "abc123" {
		t.Fatalf("unexpected content id: %s", res.ContentID)
	}
	if len(res.Files) != 1 {
		t.Fatalf("unexpected files count: %d", len(res.Files))
	}

	finalPath := filepath.Join(tmpDir, "abc123", "payload.bin")
	raw, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(raw) != "abcdef" {
		t.Fatalf("unexpected file content: %q", string(raw))
	}
}

func mustGzipJSON(t *testing.T, payload any) []byte {
	t.Helper()

	var raw bytes.Buffer
	zw := gzip.NewWriter(&raw)
	if err := json.NewEncoder(zw).Encode(payload); err != nil {
		t.Fatalf("encode json: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return raw.Bytes()
}
