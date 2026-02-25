package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	lib "github.com/fdkevin0/gofile"
)

func TestDownloadCommandRejectsInvalidOutput(t *testing.T) {
	root := NewRootCmd()
	root.SetArgs([]string{"download", "https://gofile.io/d/abc123", "--output", "yaml"})

	err := root.Execute()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid --output") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadCommandRejectsInvalidURL(t *testing.T) {
	root := NewRootCmd()
	root.SetArgs([]string{"download", "https://example.com/d/abc123"})

	err := root.Execute()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid gofile share url") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadCommandJSONOutput(t *testing.T) {
	prev := runDownload
	defer func() { runDownload = prev }()

	runDownload = func(ctx context.Context, cfg lib.Config, shareURL, outDir, password string) (*lib.Result, error) {
		return &lib.Result{
			ContentID: "abc123",
			RootDir:   "/tmp/out/abc123",
			Files: []lib.DownloadedFile{
				{LocalPath: "/tmp/out/abc123/a.bin", Size: 6, MD5: "e80b5017098950fc58aad83c8c14978e"},
			},
		}, nil
	}

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"download", "https://gofile.io/d/abc123", "--output", "json"})

	if err := root.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got lib.Result
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
	if got.ContentID != "abc123" || len(got.Files) != 1 {
		t.Fatalf("unexpected result output: %+v", got)
	}
}

func TestDownloadCommandUsesEnvToken(t *testing.T) {
	t.Setenv("GOFILE_TOKEN", "env-token")

	prev := runDownload
	defer func() { runDownload = prev }()

	var captured lib.Config
	runDownload = func(ctx context.Context, cfg lib.Config, shareURL, outDir, password string) (*lib.Result, error) {
		captured = cfg
		return &lib.Result{ContentID: "abc123", RootDir: "/tmp/out/abc123"}, nil
	}

	root := NewRootCmd()
	root.SetArgs([]string{"download", "https://gofile.io/d/abc123", "--timeout", "45s", "--retries", "4"})
	if err := root.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if captured.Token != "env-token" {
		t.Fatalf("expected env token, got %q", captured.Token)
	}
	if captured.HTTPTimeout != 45*time.Second {
		t.Fatalf("unexpected timeout: %v", captured.HTTPTimeout)
	}
	if captured.MaxRetries != 4 {
		t.Fatalf("unexpected retries: %d", captured.MaxRetries)
	}
}

func TestRootCommandSupportsBareShareURL(t *testing.T) {
	prev := runDownload
	defer func() { runDownload = prev }()

	var called bool
	runDownload = func(ctx context.Context, cfg lib.Config, shareURL, outDir, password string) (*lib.Result, error) {
		called = true
		if shareURL != "https://gofile.io/d/abc123" {
			t.Fatalf("unexpected shareURL: %s", shareURL)
		}
		return &lib.Result{ContentID: "abc123", RootDir: "/tmp/out/abc123"}, nil
	}

	root := NewRootCmd()
	root.SetArgs([]string{"https://gofile.io/d/abc123"})
	if err := root.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !called {
		t.Fatal("expected downloader to be called")
	}
}

func TestRootCommandBareShareURLRejectsInvalidURL(t *testing.T) {
	root := NewRootCmd()
	root.SetArgs([]string{"https://example.com/d/abc123"})

	err := root.Execute()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid gofile share url") {
		t.Fatalf("unexpected error: %v", err)
	}
}
