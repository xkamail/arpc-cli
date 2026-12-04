package arpc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRequestHTTP(t *testing.T) {
	tests := []struct {
		name    string
		req     Request
		url     string
		body    string
		headers map[string]string // "" means the header must be absent
	}{
		{
			name: "api-key with default body",
			req:  Request{Method: "POST", BaseURL: "https://x.test", Route: "user.get", Auth: AuthAPIKey, Secret: "s3cret"},
			url:  "https://x.test/user.get", body: "{}",
			headers: map[string]string{"Accept": "application/json", "Content-Type": "application/json", "X-Api-Key": "s3cret", "Authorization": ""},
		},
		{
			name: "slashes in base and route",
			req:  Request{Method: "POST", BaseURL: "https://x.test/api/", Route: "/group/user.get", Body: []byte(`{"id":"1"}`)},
			url:  "https://x.test/api/group/user.get", body: `{"id":"1"}`,
			headers: map[string]string{"X-Api-Key": ""},
		},
		{
			name: "bearer",
			req:  Request{Method: "POST", BaseURL: "https://x.test", Route: "auth.me", Auth: AuthBearer, Header: "X-Api-Key", Secret: "tok"},
			url:  "https://x.test/auth.me", body: "{}",
			headers: map[string]string{"Authorization": "Bearer tok", "X-Api-Key": ""},
		},
		{
			name: "custom header",
			req:  Request{Method: "POST", BaseURL: "https://x.test", Route: "a", Auth: AuthAPIKey, Header: "X-Token", Secret: "k"},
			url:  "https://x.test/a", body: "{}",
			headers: map[string]string{"X-Token": "k", "X-Api-Key": ""},
		},
		{
			name:    "GET without body",
			req:     Request{Method: "GET", BaseURL: "https://x.test", Route: "auth.me"},
			url:     "https://x.test/auth.me",
			headers: map[string]string{"Accept": "application/json", "Content-Type": ""},
		},
		{
			name: "GET with body",
			req:  Request{Method: "GET", BaseURL: "https://x.test", Route: "docs", Body: []byte(`{"a":1}`)},
			url:  "https://x.test/docs", body: `{"a":1}`,
			headers: map[string]string{"Content-Type": "application/json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := tt.req.HTTP(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if req.Method != tt.req.Method || req.URL.String() != tt.url {
				t.Errorf("got %s %s, want %s %s", req.Method, req.URL, tt.req.Method, tt.url)
			}
			var body []byte
			if req.Body != nil {
				body, _ = io.ReadAll(req.Body)
			}
			if string(body) != tt.body {
				t.Errorf("body = %q, want %q", body, tt.body)
			}
			for name, want := range tt.headers {
				if got := req.Header.Get(name); got != want {
					t.Errorf("header %s = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestRequestHTTPEmptyRoute(t *testing.T) {
	if _, err := (Request{Method: "POST", BaseURL: "https://x.test", Route: "/"}).HTTP(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

func TestDescribeRedactsSecret(t *testing.T) {
	for _, auth := range []string{AuthAPIKey, AuthBearer} {
		r := Request{Method: "POST", BaseURL: "https://x.test", Route: "a", Auth: auth, Secret: "s3cret"}
		req, err := r.HTTP(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		got := r.Describe(req)
		if strings.Contains(got, "s3cret") {
			t.Errorf("%s: secret leaked:\n%s", auth, got)
		}
		for _, want := range []string{"POST https://x.test/a", r.AuthHeader() + ": [redacted]", "body: {}"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: missing %q:\n%s", auth, want, got)
			}
		}
	}
}

func TestResult(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		result string
		errs   []string // nil means success
	}{
		{name: "ok", status: 200, body: `{"ok":true,"result":{"count":3}}`, result: `{"count":3}`},
		{name: "ok without result", status: 200, body: `{"ok":true}`, result: "null"},
		{name: "unauthorized as 200", status: 200, body: `{"ok":false,"error":{"message":"UNAUTHORIZED"}}`, errs: []string{"HTTP 200", `message="UNAUTHORIZED"`}},
		{name: "error with code", status: 200, body: `{"ok":false,"error":{"message":"bad","code":"E1"}}`, errs: []string{`message="bad"`, `code="E1"`}},
		{name: "ok absent", status: 200, body: `{"message":"id is required"}`, errs: []string{`"ok" is absent`, `message="id is required"`}},
		{name: "ok is a string", status: 200, body: `{"ok":"true"}`, errs: []string{`"ok" is not true`}},
		{name: "ok has wrong case", status: 200, body: `{"OK":true}`, errs: []string{`"ok" is absent`}},
		{name: "not found", status: 400, body: `{"ok":false,"error":{"message":"not found"}}`, errs: []string{"HTTP 400", `message="not found"`}},
		{name: "internal", status: 500, body: `{"ok":false,"error":{}}`, errs: []string{"HTTP 500"}},
		{name: "ok true but 500", status: 500, body: `{"ok":true}`, errs: []string{"status is not 2xx"}},
		{name: "array", status: 200, body: `[1]`, errs: []string{`"ok" is absent`}},
		{name: "html", status: 502, body: `<html>`, errs: []string{"HTTP 502", "not JSON"}},
		{name: "trailing data", status: 200, body: `{"ok":true} x`, errs: []string{"not JSON"}},
		{name: "empty", status: 200, errs: []string{"not JSON"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			req, err := (Request{Method: "POST", BaseURL: srv.URL, Route: "a"}).HTTP(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			res, err := Do(NewClient(time.Second), req)
			if err != nil {
				t.Fatal(err)
			}
			result, err := res.Result()
			if (err != nil) != (tt.errs != nil) {
				t.Fatalf("err = %v", err)
			}
			if string(result) != tt.result {
				t.Errorf("result = %s, want %s", result, tt.result)
			}
			for _, want := range tt.errs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q is missing %q", err, want)
				}
			}
		})
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("redirect followed")
	}))
	defer target.Close()
	srv := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer srv.Close()

	req, err := (Request{Method: "POST", BaseURL: srv.URL, Route: "a", Secret: "k"}).HTTP(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	res, err := Do(NewClient(time.Second), req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.Result(); err == nil || res.Status != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, err = %v", res.Status, err)
	}
}
