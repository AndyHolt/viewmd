// Package cmd defines the viewmd command-line interface.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/AndyHolt/viewmd/internal/preview"
)

type usageError struct{ error }

func newRootCommand(open func(string) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "viewmd PATH",
		Short:         "Preview local Markdown in the browser",
		Long:          "Preview a Markdown file or browse the Markdown documents in a directory. Keep viewmd running while you view them.",
		Example:       "  viewmd notes.md --no-open\n  viewmd .\n  viewmd completion zsh",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("provide exactly one Markdown file or directory path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error { return runPreview(cmd, args[0], open) },
	}
	cmd.Flags().Bool("no-open", false, "Print the preview URL without opening a browser")
	cmd.Flags().Bool("allow-remote-images", false, "Let the browser load remote HTTPS images directly")
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	return cmd
}

func runPreview(cmd *cobra.Command, path string, open func(string) error) error {
	source, err := preview.Resolve(path)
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
	allowRemoteImages, _ := cmd.Flags().GetBool("allow-remote-images")
	server, err := preview.Listen(cmd.Context(), source, preview.Options{AllowRemoteImages: allowRemoteImages})
	if errors.Is(err, context.Canceled) && cmd.Context().Err() != nil {
		return nil
	}
	if err != nil {
		return err
	}
	defer server.Close()
	url := server.URL()
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), url); err != nil {
		return fmt.Errorf("print preview URL: %w", err)
	}

	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(cmd.Context()) }()
	var openDone <-chan error
	if noOpen, _ := cmd.Flags().GetBool("no-open"); !noOpen {
		// Some openers wait for the browser to exit. Do not wait for them to
		// finish before serving, or let them delay server shutdown.
		done := make(chan error, 1)
		go func() { done <- open(url) }()
		openDone = done
	}
	for {
		select {
		case err := <-serveDone:
			return err
		case err := <-openDone:
			openDone = nil
			if err != nil {
				cmd.PrintErrf("viewmd: could not open browser: %v; open the printed URL manually\n", err)
			}
		}
	}
}

// Execute runs the CLI until completion or cancellation and returns its exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return execute(ctx, args, stdout, stderr, openBrowser)
}

func execute(ctx context.Context, args []string, stdout, stderr io.Writer, open func(string) error) int {
	cmd := newRootCommand(open)
	// A nil argument list tells Cobra to use os.Args rather than no arguments.
	if args == nil {
		args = []string{}
	}
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.ExecuteContext(ctx); err != nil {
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
