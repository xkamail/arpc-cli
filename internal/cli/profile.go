package cli

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/xkamail/arpc-cli/internal/arpc"
	"github.com/xkamail/arpc-cli/internal/config"
)

var (
	profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	headerName  = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")
)

func profileCmd() *cobra.Command {
	return group("profile", "Manage profiles", profileAddCmd(), profileListCmd(), profileRemoveCmd())
}

func profileAddCmd() *cobra.Command {
	var url, auth, header string
	cmd := &cobra.Command{
		Use:   "add <name> --url <baseURL>",
		Short: "Add a profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !profileName.MatchString(name) {
				return fmt.Errorf("invalid profile name %q: use letters, digits, '.', '_', '-'", name)
			}
			base, err := config.NormalizeURL(url)
			if err != nil {
				return err
			}
			p := config.Profile{URL: base, Auth: auth}
			switch auth {
			case arpc.AuthAPIKey:
				if !headerName.MatchString(header) {
					return errors.New("--header must be a header name only, without a value")
				}
				// -v shows Accept and Content-Type; net/http ignores Host.
				switch http.CanonicalHeaderKey(header) {
				case "Accept", "Content-Type", "Host":
					return fmt.Errorf("--header %s cannot carry a key", header)
				}
				p.Header = header
			case arpc.AuthBearer:
				if cmd.Flags().Changed("header") {
					return errors.New("--header does not apply to --auth bearer")
				}
			default:
				return fmt.Errorf("invalid --auth %q: use %s or %s", auth, arpc.AuthAPIKey, arpc.AuthBearer)
			}

			c, err := config.Load()
			if err != nil {
				return err
			}
			// No overwrite: it would send the stored key to a new URL.
			if _, exists := c.Profiles[name]; exists {
				return fmt.Errorf("profile %q already exists: remove it first", name)
			}
			c.Profiles[name] = p
			return c.Save()
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "base URL of the API")
	cmd.Flags().StringVar(&auth, "auth", arpc.AuthAPIKey, "auth type: api-key or bearer")
	cmd.Flags().StringVar(&header, "header", arpc.DefaultAPIKeyHeader, "header name for api-key auth")
	_ = cmd.MarkFlagRequired("url")
	return cmd
}

func profileListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List profiles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := config.Load()
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tURL\tAUTH\tHEADER\tKEY")
			for _, name := range slices.Sorted(maps.Keys(c.Profiles)) {
				p := c.Profiles[name]
				header := arpc.Request{Auth: p.Auth, Header: p.Header}.AuthHeader()
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", name, p.URL, p.Auth, header, keyStatus(name))
			}
			return w.Flush()
		},
	}
}

func profileRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a profile and its stored key",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := config.Load()
			if err != nil {
				return err
			}
			if _, err := c.Profile(args[0]); err != nil {
				return err
			}
			// Key first, so a keychain failure does not orphan it.
			if _, err := deleteKey(args[0]); err != nil {
				return err
			}
			delete(c.Profiles, args[0])
			return c.Save()
		},
	}
}
