package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/xkamail/arpc-cli/internal/config"
)

// setup isolates the config file, the keychain, and the environment.
func setup(t *testing.T) *httptest.Server {
	t.Helper()
	keyring.MockInit()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(envAPIKey, "")

	// Echoes the request, so tests can assert on what was sent.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/denied":
			io.WriteString(w, `{"ok":false,"error":{"message":"UNAUTHORIZED"}}`)
		default:
			io.WriteString(w, `{"ok":true,"result":{"method":"`+r.Method+`","path":"`+r.URL.Path+
				`","key":"`+r.Header.Get("X-Api-Key")+`","authz":"`+r.Header.Get("Authorization")+
				`","body":`+orNull(body)+`}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func orNull(b []byte) string {
	if len(b) == 0 {
		return "null"
	}
	return string(b)
}

func run(stdin string, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	cmd := New()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func mustRun(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	out, _, err := run(stdin, args...)
	if err != nil {
		t.Fatalf("arpc %v: %v", args, err)
	}
	return out
}

func TestInvokeOutput(t *testing.T) {
	srv := setup(t)
	mustRun(t, "", "profile", "add", "p", "--url", srv.URL+"//")

	got := mustRun(t, "", "invoke", "p", "group/user.get", "--result", "--raw")
	want := `{"method":"POST","path":"/group/user.get","key":"","authz":"","body":{}}` + "\n"
	if got != want {
		t.Errorf("--result --raw = %q, want %q", got, want)
	}

	got = mustRun(t, "", "invoke", "p", "a", "--result")
	if !strings.HasPrefix(got, "{\n  \"method\": \"POST\"") || strings.Contains(got, `"ok"`) {
		t.Errorf("--result = %q", got)
	}

	got = mustRun(t, "", "invoke", "p", "a", "-X", "get", "--raw")
	if !strings.Contains(got, `"ok":true`) || !strings.Contains(got, `"method":"GET"`) || !strings.Contains(got, `"body":null`) {
		t.Errorf("GET = %q", got)
	}

	out, _, err := run("", "invoke", "p", "denied", "--raw")
	if err == nil || !strings.Contains(err.Error(), "UNAUTHORIZED") || !strings.Contains(out, `"ok":false`) {
		t.Errorf("denied: out = %q, err = %v", out, err)
	}

	out, _, err = run("", "invoke", "p", "denied", "--result")
	if err == nil || out != "" {
		t.Errorf("denied --result: out = %q, err = %v", out, err)
	}
}

func TestInvokeBodySources(t *testing.T) {
	srv := setup(t)
	mustRun(t, "", "profile", "add", "p", "--url", srv.URL)
	file := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(file, []byte(`{"from":"file"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name, stdin, want string
		args              []string
	}{
		{name: "argument wins over stdin", stdin: `{"from":"stdin"}`, args: []string{`{"from":"arg"}`}, want: `"body":{"from":"arg"}`},
		{name: "file", stdin: `{"from":"stdin"}`, args: []string{"-d", "@" + file}, want: `"body":{"from":"file"}`},
		{name: "stdin", stdin: `{"from":"stdin"}`, want: `"body":{"from":"stdin"}`},
		{name: "empty stdin", stdin: "\n", want: `"body":{}`},
	} {
		got := mustRun(t, tt.stdin, append([]string{"invoke", "p", "a", "--raw"}, tt.args...)...)
		if !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q is missing %q", tt.name, got, tt.want)
		}
	}

	for _, args := range [][]string{{"{bad"}, {""}, {"{}", "-d", "@" + file}, {"-d", "{}"}} {
		if _, _, err := run("", append([]string{"invoke", "p", "a"}, args...)...); err == nil {
			t.Errorf("%q: want error", args)
		}
	}
}

func TestAuth(t *testing.T) {
	srv := setup(t)
	mustRun(t, "", "profile", "add", "k", "--url", srv.URL)
	mustRun(t, "", "profile", "add", "b", "--url", srv.URL, "--auth", "bearer")

	if _, _, err := run("x", "auth", "set", "missing"); err == nil {
		t.Error("auth set on a missing profile: want error")
	}
	_, _, err := run("", "auth", "set", "k", "argv-secret")
	if err == nil || strings.Contains(err.Error(), "argv-secret") {
		t.Errorf("key on argv: err = %v", err)
	}

	for _, args := range [][]string{{"auth", "argv-secret"}, {"auth", "set", "k", "-argv-secret"}} {
		if _, _, err := run("", args...); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: err = %v", args, err)
		}
	}

	mustRun(t, "kc-secret\n", "auth", "set", "k")
	mustRun(t, "kc-token\r\n", "auth", "set", "b")

	if got := mustRun(t, "", "invoke", "k", "a", "--raw"); !strings.Contains(got, `"key":"kc-secret","authz":""`) {
		t.Errorf("api-key = %q", got)
	}
	if got := mustRun(t, "", "invoke", "b", "a", "--raw"); !strings.Contains(got, `"key":"","authz":"Bearer kc-token"`) {
		t.Errorf("bearer = %q", got)
	}

	t.Setenv(envAPIKey, "env-secret")
	if got := mustRun(t, "", "invoke", "k", "a", "--raw"); !strings.Contains(got, `"key":"env-secret"`) {
		t.Errorf("env override = %q", got)
	}
	_, verbose, err := run("", "invoke", "k", "denied", "-v")
	if all := verbose + err.Error(); strings.Contains(all, "secret") || !strings.Contains(all, "X-Api-Key: [redacted]") {
		t.Errorf("verbose = %q", all)
	}

	list := mustRun(t, "", "profile", "list")
	if strings.Contains(list, "secret") || strings.Contains(list, "kc-token") || !strings.Contains(list, "yes") {
		t.Errorf("list = %q", list)
	}

	mustRun(t, "", "profile", "remove", "k")
	if _, err := keyring.Get(keyringService, "k"); err != keyring.ErrNotFound {
		t.Errorf("key after profile remove: %v", err)
	}
	mustRun(t, "", "auth", "remove", "b")
	if list := mustRun(t, "", "profile", "list"); !strings.Contains(list, "no") {
		t.Errorf("list after auth remove = %q", list)
	}
}

func TestProfileAddRejects(t *testing.T) {
	setup(t)
	mustRun(t, "", "profile", "add", "p", "--url", "https://x.test/")
	for _, args := range [][]string{
		{"p", "--url", "https://other.test"},
		{"q", "--url", "x.test"},
		{"q", "--url", "https://user:pw@x.test"},
		{"q", "--url", "https://x.test?a=1"},
		{"q", "--url", "https://x.test", "--auth", "basic"},
		{"q", "--url", "https://x.test", "--auth", "bearer", "--header", "X-A"},
		{"q", "--url", "https://x.test", "--header", "X-Api-Key: abc"},
		{"q", "--url", "https://x.test", "--header", "accept"},
		{"q", "--url", "https://x.test", "--header", "content-type"},
		{"bad name", "--url", "https://x.test"},
	} {
		if _, _, err := run("", append([]string{"profile", "add"}, args...)...); err == nil {
			t.Errorf("%q: want error", args)
		}
	}
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Profiles) != 1 || c.Profiles["p"].URL != "https://x.test" {
		t.Errorf("profiles = %+v", c.Profiles)
	}
}

func TestUnknownSubcommandFails(t *testing.T) {
	setup(t)
	for _, args := range [][]string{{"nope"}, {"auth", "nope"}, {"profile", "nope"}} {
		if _, _, err := run("", args...); err == nil {
			t.Errorf("%q: want error", args)
		}
	}
}
