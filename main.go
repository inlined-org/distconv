package main

import (
	"os"

	"inlined.dev/distconv/internal/unarchive"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "distconv",
		Short: "Extract archives and decompress files",
	}

	root.AddCommand(unarchive.NewCommand())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
