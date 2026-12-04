// Package cli implements the arpc commands.
package cli

import (
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// New returns the root command.
func New() *cobra.Command {
	root := &cobra.Command{
		Use:           "arpc",
		Short:         "Client for APIs in the acoshift/arpc format",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(profileCmd(), authCmd(), invokeCmd())
	return root
}

func group(use, short string, sub ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		// Without Args and RunE, cobra exits 0 on an unknown subcommand.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(sub...)
	return cmd
}

func terminal(r io.Reader) (fd int, ok bool) {
	f, isFile := r.(*os.File)
	if !isFile {
		return 0, false
	}
	return int(f.Fd()), term.IsTerminal(int(f.Fd()))
}
