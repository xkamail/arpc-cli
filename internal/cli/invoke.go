package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/xkamail/arpc-cli/internal/arpc"
	"github.com/xkamail/arpc-cli/internal/config"
)

func invokeCmd() *cobra.Command {
	var (
		data, method             string
		raw, resultOnly, verbose bool
		timeout                  time.Duration
	)
	cmd := &cobra.Command{
		Use:   "invoke <profile> <route> [json]",
		Short: "Call a route",
		Long: `Call a route.

The body comes from [json], or -d @file, or stdin when stdin is not a terminal.
Without a body, {} is sent (nothing for GET).

Exit status is 0 only for a 2xx response whose "ok" is true.`,
		Args: cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := config.Load()
			if err != nil {
				return err
			}
			p, err := c.Profile(args[0])
			if err != nil {
				return err
			}
			body, err := readBody(cmd, args[2:], data)
			if err != nil {
				return err
			}
			key, err := lookupKey(args[0])
			if err != nil {
				// Some routes need no auth, so continue without it.
				fmt.Fprintf(cmd.ErrOrStderr(), "arpc: warning: %v; sending without auth\n", err)
			}

			r := arpc.Request{
				Method:  strings.ToUpper(method),
				BaseURL: p.URL,
				Route:   args[1],
				Body:    body,
				Auth:    p.Auth,
				Header:  p.Header,
				Secret:  key,
			}
			req, err := r.HTTP(cmd.Context())
			if err != nil {
				return err
			}
			if verbose {
				fmt.Fprint(cmd.ErrOrStderr(), r.Describe(req))
			}
			res, err := arpc.Do(arpc.NewClient(timeout), req)
			if err != nil {
				return fmt.Errorf("transport error: %w", err)
			}
			if verbose {
				fmt.Fprintf(cmd.ErrOrStderr(), "< HTTP %d\n", res.Status)
			}

			result, failure := res.Result()
			out := res.Body
			if resultOnly {
				out = result // nil on failure
			}
			if json.Valid(out) {
				if err := writeJSON(cmd.OutOrStdout(), out, raw); err != nil {
					return err
				}
			}
			return failure
		},
	}
	f := cmd.Flags()
	f.StringVarP(&data, "data", "d", "", "read the body from @file (@- for stdin)")
	f.StringVarP(&method, "method", "X", http.MethodPost, "HTTP method")
	f.BoolVar(&raw, "raw", false, "compact JSON output")
	f.BoolVar(&resultOnly, "result", false, `on success, print only ".result"`)
	f.BoolVarP(&verbose, "verbose", "v", false, "print request info to stderr (auth redacted)")
	f.DurationVar(&timeout, "timeout", 30*time.Second, "request timeout")
	return cmd
}

// readBody returns the body the user gave, or nil when they gave none.
func readBody(cmd *cobra.Command, args []string, data string) ([]byte, error) {
	var body []byte
	var err error
	switch fromData := cmd.Flags().Changed("data"); {
	case len(args) > 0 && fromData:
		return nil, errors.New("give the body as [json] or -d, not both")
	case len(args) > 0:
		body = []byte(args[0])
	case fromData:
		path, ok := strings.CutPrefix(data, "@")
		if !ok {
			return nil, errors.New("-d takes @file; give inline JSON as the [json] argument")
		}
		if path == "-" {
			body, err = io.ReadAll(cmd.InOrStdin())
		} else {
			body, err = os.ReadFile(path)
		}
	default:
		if _, ok := terminal(cmd.InOrStdin()); ok {
			return nil, nil
		}
		body, err = io.ReadAll(cmd.InOrStdin())
		if err == nil && len(bytes.TrimSpace(body)) == 0 {
			return nil, nil // e.g. </dev/null under cron
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if !json.Valid(body) {
		return nil, errors.New("body is not valid JSON")
	}
	return body, nil
}

func writeJSON(w io.Writer, b []byte, compact bool) error {
	var out bytes.Buffer
	var err error
	if compact {
		err = json.Compact(&out, b)
	} else {
		err = json.Indent(&out, bytes.TrimSpace(b), "", "  ")
	}
	if err != nil {
		return err
	}
	out.WriteByte('\n')
	_, err = w.Write(out.Bytes())
	return err
}
