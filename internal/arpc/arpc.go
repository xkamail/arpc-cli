// Package arpc builds requests for, and judges responses from, APIs in the
// acoshift/arpc format.
package arpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	AuthAPIKey = "api-key"
	AuthBearer = "bearer"

	DefaultAPIKeyHeader = "X-Api-Key"
)

// Request is one invocation of a route.
type Request struct {
	Method  string
	BaseURL string
	Route   string
	Body    []byte // nil when the user gave no body
	Auth    string // AuthAPIKey or AuthBearer
	Header  string // header name for AuthAPIKey
	Secret  string // empty sends no auth header
}

// AuthHeader returns the name of the header that carries the secret.
func (r Request) AuthHeader() string {
	if r.Auth == AuthBearer {
		return "Authorization"
	}
	if r.Header == "" {
		return DefaultAPIKeyHeader
	}
	return r.Header
}

func (r Request) body() []byte {
	if r.Body != nil || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.Body
	}
	return []byte("{}")
}

// HTTP builds the HTTP request.
func (r Request) HTTP(ctx context.Context) (*http.Request, error) {
	route := strings.TrimLeft(r.Route, "/")
	if route == "" {
		return nil, errors.New("route is empty")
	}

	var body io.Reader
	b := r.body()
	if b != nil {
		body = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, strings.TrimRight(r.BaseURL, "/")+"/"+route, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if b != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.Secret != "" {
		v := r.Secret
		if r.Auth == AuthBearer {
			v = "Bearer " + v
		}
		req.Header.Set(r.AuthHeader(), v)
	}
	return req, nil
}

// Describe renders req for verbose output. Only the values of Accept and
// Content-Type are shown; every other header value is redacted.
func (r Request) Describe(req *http.Request) string {
	var s strings.Builder
	fmt.Fprintf(&s, "> %s %s\n", req.Method, req.URL.Redacted())
	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		v := "[redacted]"
		if name == "Accept" || name == "Content-Type" {
			v = req.Header.Get(name)
		}
		fmt.Fprintf(&s, "> %s: %s\n", name, v)
	}
	if r.Secret == "" {
		fmt.Fprintf(&s, "> auth: none (%s not sent)\n", r.AuthHeader())
	}
	if b := r.body(); b != nil {
		fmt.Fprintf(&s, "> body: %s\n", b)
	}
	return s.String()
}

// NewClient returns a client that does not follow redirects: net/http would
// forward a custom API key header to the redirect target.
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Response is a fully read HTTP response.
type Response struct {
	Status int
	Body   []byte
}

// Do sends req and reads the whole response.
func Do(client *http.Client, req *http.Request) (Response, error) {
	res, err := client.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return Response{}, fmt.Errorf("read response: %w", err)
	}
	return Response{Status: res.StatusCode, Body: body}, nil
}

// Result returns the envelope's result. It succeeds only for a 2xx status with
// a JSON body whose "ok" is boolean true.
func (r Response) Result() (json.RawMessage, error) {
	valid := json.Valid(r.Body)
	var env map[string]json.RawMessage
	if valid {
		_ = json.Unmarshal(r.Body, &env) // a non-object has no "ok"
	}

	ok, hasOK := env["ok"]
	success := r.Status >= 200 && r.Status < 300

	var reason string
	switch {
	case !valid:
		reason = "response is not JSON"
	case !hasOK:
		reason = `"ok" is absent`
	case string(ok) != "true":
		reason = `"ok" is not true`
	case !success:
		reason = "status is not 2xx"
	default:
		if result, found := env["result"]; found {
			return result, nil
		}
		return json.RawMessage("null"), nil
	}

	var detail map[string]json.RawMessage
	_ = json.Unmarshal(env["error"], &detail)
	for _, field := range []string{"message", "code"} {
		v, found := detail[field]
		if !found {
			v, found = env[field]
		}
		if found {
			reason += fmt.Sprintf(", %s=%s", field, v)
		}
	}
	return nil, fmt.Errorf("request failed: HTTP %d: %s", r.Status, reason)
}
