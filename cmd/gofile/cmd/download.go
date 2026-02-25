package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	lib "github.com/fdkevin0/gofile"
	"github.com/spf13/cobra"
)

type downloadOptions struct {
	outDir       string
	token        string
	password     string
	timeout      time.Duration
	retries      int
	userAgent    string
	skipExisting bool
	output       string
}

var runDownload = func(ctx context.Context, cfg lib.Config, shareURL, outDir, password string) (*lib.Result, error) {
	d := lib.New(cfg)
	return d.DownloadURLWithPassword(ctx, shareURL, outDir, password)
}

func newDownloadCmd() *cobra.Command {
	opts := &downloadOptions{}
	cmd := &cobra.Command{
		Use:   "download <share-url>",
		Short: "Download a gofile.io share URL",
		Args:  cobra.ExactArgs(1),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if opts.retries < 1 {
				return fmt.Errorf("--retries must be >= 1")
			}
			if opts.output != "text" && opts.output != "json" {
				return fmt.Errorf("invalid --output %q (expected text|json)", opts.output)
			}
			_, err := lib.ExtractContentID(args[0])
			if err != nil {
				return err
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			token := strings.TrimSpace(opts.token)
			if token == "" {
				token = strings.TrimSpace(os.Getenv("GOFILE_TOKEN"))
			}
			password := opts.password
			if password == "" {
				password = os.Getenv("GOFILE_PASSWORD")
			}

			cfg := lib.Config{
				Token:        token,
				HTTPTimeout:  opts.timeout,
				MaxRetries:   opts.retries,
				UserAgent:    opts.userAgent,
				SkipExisting: opts.skipExisting,
			}
			res, err := runDownload(cmd.Context(), cfg, args[0], opts.outDir, password)
			if err != nil {
				return fmt.Errorf("download failed: %w", err)
			}

			switch opts.output {
			case "json":
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(res)
			case "text":
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "ContentID: %s\n", res.ContentID)
				fmt.Fprintf(out, "RootDir: %s\n", res.RootDir)
				fmt.Fprintf(out, "Files: %d\n", len(res.Files))
				for _, f := range res.Files {
					fmt.Fprintf(out, "- %s (%d bytes, md5=%s)\n", f.LocalPath, f.Size, f.MD5)
				}
				return nil
			default:
				return fmt.Errorf("invalid --output %q (expected text|json)", opts.output)
			}
		},
	}

	cmd.Flags().StringVarP(&opts.outDir, "out", "o", ".", "Base output directory")
	cmd.Flags().StringVar(&opts.token, "token", "", "GoFile account token (or GOFILE_TOKEN)")
	cmd.Flags().StringVar(&opts.password, "password", "", "Share password for protected content (or GOFILE_PASSWORD)")
	cmd.Flags().DurationVar(&opts.timeout, "timeout", 30*time.Second, "HTTP timeout")
	cmd.Flags().IntVar(&opts.retries, "retries", 3, "Max retries for network timeouts")
	cmd.Flags().StringVar(&opts.userAgent, "user-agent", "Mozilla/5.0", "HTTP User-Agent")
	cmd.Flags().BoolVar(&opts.skipExisting, "skip-existing", false, "Skip remote download if output already has files")
	cmd.Flags().StringVar(&opts.output, "output", "text", "Output format: text|json")
	return cmd
}
