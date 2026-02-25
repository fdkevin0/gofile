package gofile

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var shareURLPattern = regexp.MustCompile(`https?://(?:www\.)?gofile\.io/d/([A-Za-z0-9]+)`)

type Config struct {
	Token        string
	HTTPTimeout  time.Duration
	MaxRetries   int
	UserAgent    string
	SkipExisting bool
}

type Downloader struct {
	token        string
	maxRetries   int
	userAgent    string
	skipExisting bool
	httpClient   *http.Client
	apiBaseURL   string
}

type DownloadedFile struct {
	LocalPath string
	Size      int64
	MD5       string
}

type Result struct {
	ContentID string
	RootDir   string
	Files     []DownloadedFile
}

type gofileAPIResponse struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

type gofileAccountData struct {
	Token string `json:"token"`
}

type gofileContentData struct {
	ID             string                       `json:"id"`
	Type           string                       `json:"type"`
	Name           string                       `json:"name"`
	Link           string                       `json:"link"`
	Size           int64                        `json:"size"`
	MD5            string                       `json:"md5"`
	Password       string                       `json:"password"`
	PasswordStatus string                       `json:"passwordStatus"`
	Children       map[string]gofileContentData `json:"children"`
}

type gofileRemoteFile struct {
	Path     string
	Filename string
	Link     string
	Size     int64
	MD5      string
}

type gofileFileDigest struct {
	Size int64  `json:"size"`
	MD5  string `json:"md5"`
}

func New(cfg Config) *Downloader {
	timeout := cfg.HTTPTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	retries := cfg.MaxRetries
	if retries <= 0 {
		retries = 3
	}
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = "Mozilla/5.0"
	}
	return &Downloader{
		token:        strings.TrimSpace(cfg.Token),
		maxRetries:   retries,
		userAgent:    ua,
		skipExisting: cfg.SkipExisting,
		httpClient:   &http.Client{Timeout: timeout},
		apiBaseURL:   "https://api.gofile.io",
	}
}
