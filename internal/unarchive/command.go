package unarchive

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const (
	flagOutput        = "output"
	flagStripPrefix   = "strip_prefix"
	flagFormat        = "format"
	flagMaxFiles      = "max_files"
	flagMaxSize       = "max_size"
	flagMaxFileSize   = "max_file_size"
	flagMaxWindowSize = "max_window_size"

	defaultMaxFiles    = 100_000
	defaultMaxSize     = 10 << 30
	defaultMaxWindow   = 64 << 20
	defaultMaxFileSize = 2 << 30
)

type options struct {
	source      string
	output      string
	stripPrefix string
	override    string
	limits      limits
}

func defaultLimits() limits {
	return limits{
		files:  defaultMaxFiles,
		total:  defaultMaxSize,
		file:   defaultMaxFileSize,
		window: defaultMaxWindow,
	}
}

func defaultOutput(source, override string) (string, error) {
	dir, name := filepath.Split(source)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)

	if override != "" {
		// The final suffix is already stripped. Each dot adds another layer.
		for range strings.Count(strings.TrimPrefix(override, "."), ".") {
			inner := filepath.Ext(stem)
			if inner == "" {
				break
			}

			stem = strings.TrimSuffix(stem, inner)
		}
	} else if inner := filepath.Ext(stem); strings.EqualFold(inner, ".tar") {
		stem = strings.TrimSuffix(stem, inner)
	}

	if ext == "" || stem == "" || stem == extractRoot || strings.Contains(stem, `\`) {
		return "", fmt.Errorf("cannot infer output for %q, specify --%s", source, flagOutput)
	}

	if _, err := cleanPath(stem); err != nil {
		return "", err
	}

	return dir + stem, nil
}

func NewCommand() *cobra.Command {
	opts := options{limits: defaultLimits()}

	cmd := &cobra.Command{
		Use:          "unarchive <path>",
		Short:        "Extract an archive or decompress a file",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateWindow(opts.limits.window); err != nil {
				return err
			}

			run := opts
			run.source = args[0]

			if run.output == "" {
				output, err := defaultOutput(run.source, run.override)
				if err != nil {
					return err
				}

				run.output = output
			}

			return extract(cmd.Context(), run)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.output, flagOutput, "", "Output directory or file (default: input path without its extension)")

	flags.StringVar(&opts.stripPrefix, flagStripPrefix, "", "Extract only this subtree and remove its path prefix")
	flags.StringVar(&opts.override, flagFormat, "", "Override the detected format")

	flags.Uint64Var(&opts.limits.files, flagMaxFiles, opts.limits.files, "Maximum number of extracted files (0 disables)")
	flags.Var(&opts.limits.total, flagMaxSize, "Maximum total output size (e.g. 500MB or 1.5GiB, 0 disables)")
	flags.Var(&opts.limits.file, flagMaxFileSize, "Maximum size per file (e.g. 500MB or 1.5GiB, 0 disables)")

	flags.Var(&opts.limits.window, flagMaxWindowSize, "Maximum Zstandard window or XZ dictionary size")

	return cmd
}
