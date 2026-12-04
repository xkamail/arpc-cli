# arpc

A command-line client for APIs in the [acoshift/arpc](https://github.com/acoshift/arpc) format.
Use `arpc invoke` in bots and scripts instead of `curl`.

## Install

macOS and Linux (amd64, arm64). Go is not necessary:

```sh
curl -fsSL https://raw.githubusercontent.com/xkamail/arpc-cli/main/install.sh | sh
```

The script downloads the latest release, verifies its checksum and installs `arpc` to
`~/.local/bin`. To change this, set variables on the `sh` side of the pipe:

```sh
curl -fsSL https://raw.githubusercontent.com/xkamail/arpc-cli/main/install.sh |
  ARPC_VERSION=v0.1.0 ARPC_INSTALL_DIR=/usr/local/bin sh
```

With Go:

```sh
go install github.com/xkamail/arpc-cli/cmd/arpc@latest   # installs to $(go env GOPATH)/bin
```

From a clone: `go install ./cmd/arpc`, or `go build -o arpc ./cmd/arpc`.

The install directory must be on your `PATH`. Check with `arpc --version`.

### Upgrade

```sh
arpc upgrade                        # latest release
ARPC_VERSION=v0.1.0 arpc upgrade    # a specific release
```

It downloads the release, verifies its checksum and replaces the current binary. It needs
`curl`, and write access to the folder of the binary.

## Profiles

A profile is a base URL and an auth type.

```sh
arpc profile add myapi --url https://api.example.com
arpc profile list              # shows if a key is set, never the key
arpc profile remove myapi       # also removes the key from the keychain
```

| Flag | Default | Meaning |
|------|---------|---------|
| `--url` | required | Base URL. Trailing slashes are removed. |
| `--auth` | `api-key` | `api-key` sends the raw key in `--header`. `bearer` sends `Authorization: Bearer <token>`. |
| `--header` | `X-Api-Key` | Header name for `api-key`. Not permitted with `bearer`. |

`profile add` does not overwrite a profile. Remove it first.

Profiles are stored in `$XDG_CONFIG_HOME/arpc/config.json`, or `~/.config/arpc/config.json`.
The file contains no secrets.

## Keys and tokens

Keys are stored in the OS keychain (service `arpc-cli`, account = profile name).
`arpc` never accepts a key as an argument. It reads the key from stdin, or from a hidden prompt.

```sh
arpc auth set myapi                       # hidden prompt
some-secret-tool read key | arpc auth set myapi   # from stdin
arpc auth remove myapi
```

On Linux the keychain needs a Secret Service provider. On headless hosts, use `ARPC_API_KEY`.

### Environment override

For headless use, set `ARPC_API_KEY`. It has priority over the keychain.
It is used for any profile that the process invokes, with the auth type of that profile.

```sh
ARPC_API_KEY="$KEY_FROM_YOUR_SECRET_STORE" arpc invoke myapi auth.me
```

If there is no key, the request is sent without an auth header.

## Invoke

```
arpc invoke <profile> <route> [json]
```

```sh
arpc invoke myapi user.list
# {"ok":true,"result":{...}}

arpc invoke myapi auth.me -X GET
arpc invoke myapi user.get '{"id":"<id>"}'
arpc invoke myapi group/user.get '{"id":"<id>"}'    # route with a slash
arpc invoke myapi user.get -d @body.json
arpc invoke myapi user.list --result | jq .
```

| Flag | Meaning |
|------|---------|
| `-d @file` | Read the body from a file (`-d @-` for stdin). |
| `-X`, `--method` | HTTP method. Default `POST`. |
| `--raw` | Compact JSON. The default is pretty JSON. |
| `--result` | On success, print only `.result`. On failure, print nothing to stdout. |
| `--timeout` | Request timeout. Default `30s`. |
| `-v`, `--verbose` | Print method, URL, headers and body to stderr. Auth values are redacted. |

There is no write guard, route allowlist or confirmation prompt. Each caller must apply its own rules.

### Request body

The body is the `[json]` argument or `-d @file`. If you give neither and stdin is not a terminal,
`arpc` reads stdin. If there is no body, or that stdin is empty, `arpc` sends `{}`
(nothing for `GET` and `HEAD`). An empty `[json]` or `-d` file is an error.

In scripts, an open stdin pipe makes `arpc` wait, and `--timeout` does not apply to that wait.
Inside a `while read` loop, `arpc` reads the rest of the loop input.
To prevent both, give a body argument or add `</dev/null`.

## Exit status

Do not trust the HTTP status alone. Some errors return HTTP 200 with `"ok": false`
(a wrong key gives `UNAUTHORIZED`), or even without an `ok` field (`{"message":"id is required"}`).

`arpc` exits with `0` only if the status is 2xx, the body is JSON, and `ok` is boolean `true`.
All other results exit with `1`: transport errors, non-2xx status, `ok` false or absent, and
non-JSON bodies. The response JSON goes to stdout (except with `--result`). The reason goes to stderr:

```
arpc: request failed: HTTP 200: "ok" is not true, message="UNAUTHORIZED"
```

Redirects are not followed, so that the key is not sent to a different host.

## Development

```sh
go test ./...    # uses httptest and a mock keychain
```

To release, publish a GitHub release with a `vX.Y.Z` tag. The `release` workflow builds the
binaries and uploads them to it.
