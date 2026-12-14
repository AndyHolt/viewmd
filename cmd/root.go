// Package cmd defines the viewmd command-line interface.
package cmd

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/AndyHolt/viewmd/internal/preview"
)

type usageError struct{ error }

func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "viewmd PATH",
		Short:         "Preview local Markdown in the browser",
		Long:          "PATH is a supported Markdown file or a directory.\n\nBrowser preview is not available in this build.",
		Example:       "  viewmd notes.md --no-open\n  viewmd completion zsh",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("provide exactly one Markdown file or directory path")}
			}
			return nil
		},
		RunE: runPreview,
	}
	cmd.Flags().Bool("no-open", false, "Print the preview URL without opening a browser")
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	return cmd
}

func runPreview(cmd *cobra.Command, args []string) error {
	source, err := preview.Resolve(args[0])
	if err != nil {
		return err
	}
	if file, ok := source.(preview.FileSource); ok {
		contents, err := file.ReadMarkdown()
		if err != nil {
			return err
		}
		if preview.IsLargeMarkdown(len(contents)) {
			sizeMiB := float64(len(contents)) / (1 << 20)
			cmd.PrintErrf("viewmd: warning: %q is %.1f MiB; previewing it may be slow\n", file.Name(), sizeMiB)
		}
	}
	return errors.New("browser preview is not available in this build")
}

// Execute runs the CLI with the supplied arguments and returns its exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	cmd := newRootCommand()
	// A nil argument list tells Cobra to use os.Args rather than no arguments.
	if args == nil {
		args = []string{}
	}
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(stderr, "viewmd: %v\n", err)
		var usage usageError
		if errors.As(err, &usage) {
			fmt.Fprintln(stderr, "Run 'viewmd --help' for usage.")
			return 2
		}
		return 1
	}
	return 0
}
