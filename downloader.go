package gofile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func ExtractContentID(rawURL string) (string, error) {
	m := shareURLPattern.FindStringSubmatch(strings.TrimSpace(rawURL))
	if len(m) < 2 {
		return "", fmt.Errorf("invalid gofile share url: %s", rawURL)
	}
	return m[1], nil
}

func (d *Downloader) DownloadURL(ctx context.Context, shareURL, baseDir string) (*Result, error) {
	return d.DownloadURLWithPassword(ctx, shareURL, baseDir, "")
}

func (d *Downloader) DownloadURLWithPassword(ctx context.Context, shareURL, baseDir, password string) (*Result, error) {
	contentID, err := ExtractContentID(shareURL)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create base dir: %w", err)
	}

	root := filepath.Join(baseDir, contentID)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create content root dir: %w", err)
	}

	if d.skipExisting && dirHasFiles(root) {
		files, err := toDownloadedFiles(listFilesRecursive(root))
		if err != nil {
			return nil, fmt.Errorf("collect existing files: %w", err)
		}
		return &Result{ContentID: contentID, RootDir: root, Files: files}, nil
	}

	token, err := d.ensureAccountToken(ctx)
	if err != nil {
		return nil, err
	}

	remoteFiles, err := d.buildContentTree(ctx, root, contentID, token, password, map[string]int{})
	if err != nil {
		return nil, fmt.Errorf("fetch content tree %s: %w", contentID, err)
	}
	for _, f := range remoteFiles {
		if err := d.downloadFile(ctx, f); err != nil {
			return nil, fmt.Errorf("download %s: %w", f.Link, err)
		}
	}

	files, err := toDownloadedFiles(listFilesRecursive(root))
	if err != nil {
		return nil, fmt.Errorf("collect downloaded files: %w", err)
	}
	return &Result{
		ContentID: contentID,
		RootDir:   root,
		Files:     files,
	}, nil
}
