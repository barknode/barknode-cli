package main

import (
	"fmt"
	"os"

	"github.com/barknode/barknode-cli/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		if ae, ok := err.(*cmd.APIError); ok {
			fmt.Fprintln(os.Stderr, ae.Error())
			os.Exit(cmd.StatusToExitCode(ae.StatusCode))
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
