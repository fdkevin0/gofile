package cmd

import "github.com/spf13/cobra"

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "gofile",
		Short:        "Download files and folders from gofile.io share links",
		SilenceUsage: true,
		Args:         cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}

			downloadCmd := newDownloadCmd()
			downloadCmd.SetContext(cmd.Context())
			downloadCmd.SetOut(cmd.OutOrStdout())
			downloadCmd.SetErr(cmd.ErrOrStderr())
			downloadCmd.SetIn(cmd.InOrStdin())
			downloadCmd.SetArgs(args)
			return downloadCmd.Execute()
		},
	}

	root.AddCommand(newDownloadCmd())
	root.AddCommand(newVersionCmd())
	return root
}

func Execute() error {
	return NewRootCmd().Execute()
}
