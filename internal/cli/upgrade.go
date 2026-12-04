package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	arpccli "github.com/xkamail/arpc-cli"
)

func upgradeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "upgrade",
		Short: "Replace this binary with the latest release",
		Long: `Replace this binary with the latest release.

Set ARPC_VERSION to install a specific release tag.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			exe, err = filepath.EvalSymlinks(exe)
			if err != nil {
				return err
			}
			return upgrade(cmd.Context(), exe, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
}

// upgrade runs the embedded install script against the directory of exe.
func upgrade(ctx context.Context, exe string, stdout, stderr io.Writer) error {
	if filepath.Base(exe) != "arpc" {
		return fmt.Errorf("cannot upgrade %s: the file must be named arpc", exe)
	}
	sh := exec.CommandContext(ctx, "sh", "-s")
	sh.Stdin = strings.NewReader(arpccli.InstallScript)
	sh.Env = append(os.Environ(), "ARPC_INSTALL_DIR="+filepath.Dir(exe))
	sh.Stdout, sh.Stderr = stdout, stderr
	if err := sh.Run(); err != nil {
		return fmt.Errorf("upgrade failed: %w", err)
	}
	return nil
}
