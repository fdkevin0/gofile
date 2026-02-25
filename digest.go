package gofile

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

func computeFileDigest(path string) (gofileFileDigest, error) {
	f, err := os.Open(path)
	if err != nil {
		return gofileFileDigest{}, fmt.Errorf("open file for digest: %w", err)
	}
	defer f.Close()

	hMD5 := md5.New()
	n, err := io.Copy(hMD5, f)
	if err != nil {
		return gofileFileDigest{}, fmt.Errorf("compute digest: %w", err)
	}

	return gofileFileDigest{
		Size: n,
		MD5:  hex.EncodeToString(hMD5.Sum(nil)),
	}, nil
}

func validateDigestAgainstRemote(d gofileFileDigest, file gofileRemoteFile) error {
	if file.Size > 0 && d.Size != file.Size {
		return fmt.Errorf("size mismatch: local=%d remote=%d", d.Size, file.Size)
	}
	if strings.TrimSpace(file.MD5) != "" && !strings.EqualFold(d.MD5, strings.TrimSpace(file.MD5)) {
		return fmt.Errorf("md5 mismatch: local=%s remote=%s", d.MD5, strings.TrimSpace(file.MD5))
	}
	return nil
}

func toDownloadedFiles(paths []string) ([]DownloadedFile, error) {
	out := make([]DownloadedFile, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		md5sum := ""
		d, digestErr := computeFileDigest(path)
		if digestErr == nil {
			md5sum = d.MD5
		}
		out = append(out, DownloadedFile{
			LocalPath: path,
			Size:      info.Size(),
			MD5:       md5sum,
		})
	}
	return out, nil
}
