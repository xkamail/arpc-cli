// Package arpccli holds the files at the repository root.
package arpccli

import _ "embed"

// InstallScript is install.sh, which "arpc upgrade" runs.
//
//go:embed install.sh
var InstallScript string
