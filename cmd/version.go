package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print barknode version",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Println("barknode v" + version)
		},
	}
}
