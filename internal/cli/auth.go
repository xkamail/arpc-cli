package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"

	"github.com/xkamail/arpc-cli/internal/config"
)

const (
	keyringService = "arpc-cli"
	envAPIKey      = "ARPC_API_KEY"
)

// lookupKey returns the key for a profile, or "" when there is none.
func lookupKey(profile string) (string, error) {
	if v := strings.TrimRight(os.Getenv(envAPIKey), "\r\n"); v != "" {
		return v, nil
	}
	v, err := keyring.Get(keyringService, profile)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read keychain: %w", err)
	}
	return v, nil
}

func keyStatus(profile string) string {
	switch _, err := keyring.Get(keyringService, profile); {
	case err == nil:
		return "yes"
	case errors.Is(err, keyring.ErrNotFound):
		return "no"
	default:
		return "unknown"
	}
}

func deleteKey(profile string) (found bool, err error) {
	err = keyring.Delete(keyringService, profile)
	if errors.Is(err, keyring.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("delete from keychain: %w", err)
	}
	return true, nil
}

func authCmd() *cobra.Command {
	cmd := group("auth", "Manage keys and tokens in the keychain", authSetCmd(), authRemoveCmd())
	// Usage errors under auth must not echo input: it can be a key.
	cmd.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return errors.New("unknown auth command: use set or remove")
		}
		return nil
	}
	cmd.SetFlagErrorFunc(func(*cobra.Command, error) error {
		return errors.New("auth commands take no such flag: give the key on stdin or at the prompt")
	})
	return cmd
}

func authSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <profile>",
		Short: "Store a key or token, read from stdin or a hidden prompt",
		// Not cobra.ExactArgs: its error must never invite a key on argv.
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("auth set takes only <profile>: give the key on stdin or at the prompt")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := config.Load()
			if err != nil {
				return err
			}
			if _, err := c.Profile(args[0]); err != nil {
				return err
			}
			key, err := readKey(cmd)
			if err != nil {
				return err
			}
			if err := keyring.Set(keyringService, args[0], key); err != nil {
				return fmt.Errorf("write keychain: %w", err)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "key stored for profile %q\n", args[0])
			return nil
		},
	}
}

func readKey(cmd *cobra.Command) (string, error) {
	var b []byte
	var err error
	if fd, ok := terminal(cmd.InOrStdin()); ok {
		b, err = promptKey(fd, cmd.InOrStdin(), cmd.ErrOrStderr())
	} else {
		b, err = io.ReadAll(cmd.InOrStdin())
	}
	if err != nil {
		return "", fmt.Errorf("read key: %w", err)
	}
	key := strings.TrimRight(string(b), "\r\n")
	if key == "" {
		return "", errors.New("key is empty")
	}
	if strings.ContainsFunc(key, unicode.IsControl) {
		return "", errors.New("key contains control characters or more than one line")
	}
	return key, nil
}

// promptKey reads a hidden line in raw mode. term.ReadPassword stays in
// canonical mode, where macOS cannot take a line over 1023 bytes.
func promptKey(fd int, in io.Reader, out io.Writer) ([]byte, error) {
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, state)

	rw := struct {
		io.Reader
		io.Writer
	}{in, out}
	line, err := term.NewTerminal(rw, "").ReadPassword("Key or token: ")
	return []byte(line), err
}

func authRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <profile>",
		Short: "Remove a stored key or token",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			found, err := deleteKey(args[0])
			if err != nil {
				return err
			}
			if !found {
				fmt.Fprintf(cmd.ErrOrStderr(), "no key stored for profile %q\n", args[0])
			}
			return nil
		},
	}
}
