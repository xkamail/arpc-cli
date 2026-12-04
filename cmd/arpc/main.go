// Command arpc is a client for APIs in the acoshift/arpc format.
package main

import (
	"fmt"
	"os"

	"github.com/xkamail/arpc-cli/internal/cli"
)

func main() {
	if err := cli.New().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "arpc:", err)
		os.Exit(1)
	}
}
