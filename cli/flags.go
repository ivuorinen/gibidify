// Package cli provides command-line interface functionality for gibidify.
package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ivuorinen/gibidify/config"
	"github.com/ivuorinen/gibidify/shared"
)

// Flags holds CLI flags values.
type Flags struct {
	SourceDir   string
	Destination string
	Prefix      string
	Suffix      string
	Concurrency int
	Format      string
	NoColors    bool
	NoProgress  bool
	NoUI        bool
	Verbose     bool
	ShowVersion bool
	LogLevel    string
	// IncludeSensitive keeps credential files (.env, keys) skipped by default.
	IncludeSensitive bool
}

// ParseFlags parses and validates the flags in os.Args. Each call parses
// afresh: main calls it once, and a cached result only made tests reset it.
// It uses its own FlagSet, so flag.CommandLine (which holds the testing
// package's flags) is never touched.
func ParseFlags() (*Flags, error) {
	flags := &Flags{}
	fs := newFlagSet(flags)

	if err := fs.Parse(os.Args[1:]); err != nil {
		// Wrapped, flag.ErrHelp still matches errors.Is in main.
		return nil, shared.WrapError(err, shared.ErrorTypeValidation, shared.CodeValidationArgument, "invalid flags")
	}

	if err := rejectArguments(fs); err != nil {
		return nil, err
	}

	// --verbose only raises the default level; an explicit --log-level wins.
	if flags.Verbose && !isFlagSet(fs, "log-level") {
		flags.LogLevel = string(shared.LogLevelInfo)
	}

	// Validation, the comparison with the destination's extension and the
	// default destination's extension use the normalized format, the exact
	// value StartWriter switches on.
	flags.Format = strings.ToLower(strings.TrimSpace(flags.Format))

	// --version is a terminal action that does not require source/destination validation.
	if flags.ShowVersion {
		return flags, nil
	}

	if err := flags.validate(); err != nil {
		return nil, err
	}

	if err := flags.matchFormatToDestination(isFlagSet(fs, shared.CLIArgFormat)); err != nil {
		return nil, err
	}

	if err := flags.setDefaultDestination(); err != nil {
		return nil, err
	}

	return flags, nil
}

// newFlagSet returns a FlagSet that writes parsed values into flags.
func newFlagSet(flags *Flags) *flag.FlagSet {
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.StringVar(&flags.SourceDir, shared.CLIArgSource, "", "Source directory to scan recursively")
	fs.StringVar(&flags.Destination, "destination", "", "Output file to write aggregated code")
	fs.StringVar(&flags.Prefix, "prefix", "", "Text to add at the beginning of the output file")
	fs.StringVar(&flags.Suffix, "suffix", "", "Text to add at the end of the output file")
	fs.StringVar(&flags.Format, shared.CLIArgFormat, shared.FormatJSON,
		"Output format (json, markdown, yaml); if omitted, the -destination extension picks it when it names one")
	fs.IntVar(&flags.Concurrency, shared.CLIArgConcurrency, runtime.NumCPU(),
		"Number of concurrent workers (default: number of CPU cores)")
	fs.BoolVar(&flags.NoColors, "no-colors", false, "Disable colored output")
	fs.BoolVar(&flags.NoProgress, "no-progress", false, "Disable progress bars")
	fs.BoolVar(&flags.NoUI, "no-ui", false, "Disable all UI output (implies no-colors and no-progress)")
	fs.BoolVar(&flags.Verbose, "verbose", false, "Shorthand for --log-level info")
	fs.BoolVar(&flags.ShowVersion, "version", false, "Print version information and exit")
	fs.BoolVar(&flags.IncludeSensitive, "include-sensitive", false,
		"Include credential files (.env, *.pem, *.key, id_rsa, .npmrc, .netrc) that are skipped by default")
	fs.StringVar(
		&flags.LogLevel, "log-level", string(shared.LogLevelWarn), "Set log level (debug, info, warn, error)",
	)

	return fs
}

// rejectArguments fails when positional arguments follow the flags.
// flag stops at the first non-flag argument, so everything after a stray
// word (a glob expansion, or a source given without -source) was dropped
// and the run went on with default format and destination.
func rejectArguments(fs *flag.FlagSet) error {
	if fs.NArg() == 0 {
		return nil
	}

	return shared.NewStructuredError(
		shared.ErrorTypeValidation,
		shared.CodeValidationArgument,
		fmt.Sprintf("unexpected argument %q: flags must come before arguments; use -source <dir>", fs.Arg(0)),
		"",
		map[string]any{"arguments": fs.Args()},
	)
}

// isFlagSet reports whether the named flag was given on the command line.
func isFlagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})

	return set
}

// validate validates the CLI flags. -concurrency is checked by main once the
// config file, which can lower its ceiling, has been loaded.
func (f *Flags) validate() error {
	if f.SourceDir == "" {
		return shared.NewStructuredError(
			shared.ErrorTypeValidation, shared.CodeValidationRequired, "source directory is required", "", nil,
		)
	}

	// Validate source path for security
	if err := shared.ValidateSourcePath(f.SourceDir); err != nil {
		return fmt.Errorf("validating source path: %w", err)
	}

	// Validate output format
	if err := config.ValidateOutputFormat(f.Format); err != nil {
		return fmt.Errorf("validating output format: %w", err)
	}

	// Validate log level
	if !shared.ValidateLogLevel(f.LogLevel) {
		return shared.NewStructuredError(
			shared.ErrorTypeValidation,
			shared.CodeValidationArgument,
			fmt.Sprintf("invalid log level: %s (must be: debug, info, warn, error)", f.LogLevel),
			"",
			map[string]any{"log_level": f.LogLevel},
		)
	}

	return nil
}

// matchFormatToDestination makes the format and the destination's extension
// agree. Without -format, an extension that names a format picks it, so
// -destination out.md writes markdown instead of the json default. With
// -format, another format's extension is an error: markdown in out.json is a
// slip, not a choice. An extension naming no format (.txt, none, a device)
// leaves the format alone, and a default destination takes its extension from
// the format, so it always agrees. The extension is read from the cleaned
// path, the one validated and written, so out.md/ counts as out.md.
func (f *Flags) matchFormatToDestination(formatGiven bool) error {
	ext := filepath.Ext(filepath.Clean(f.Destination))
	extFormat := formatForExtension(ext)

	switch {
	case extFormat == "" || extFormat == f.Format:
		return nil
	case !formatGiven:
		f.Format = extFormat

		return nil
	default:
		return shared.NewStructuredError(
			shared.ErrorTypeValidation,
			shared.CodeValidationFormatMismatch,
			fmt.Sprintf("-format %s does not match the %s extension of %s", f.Format, ext, f.Destination),
			"",
			map[string]any{"format": f.Format, "destination": f.Destination},
		)
	}
}

// formatForExtension returns the output format a file extension names, or ""
// when it names none. Case is ignored, so OUT.MD is markdown too.
func formatForExtension(ext string) string {
	switch strings.ToLower(ext) {
	case ".json":
		return shared.FormatJSON
	case ".yaml", ".yml":
		return shared.FormatYAML
	case ".md", ".markdown":
		return shared.FormatMarkdown
	default:
		return ""
	}
}

// setDefaultDestination sets the default destination if not provided: the
// source directory's name with the format's extension, which is the format's
// name except for markdown, written .md as markdown files usually are.
func (f *Flags) setDefaultDestination() error {
	if f.Destination == "" {
		absRoot, err := filepath.Abs(f.SourceDir)
		if err != nil {
			return shared.WrapError(
				err, shared.ErrorTypeFileSystem, shared.CodeFSPathResolution, "cannot resolve source path",
			).WithFilePath(f.SourceDir)
		}
		ext := "." + f.Format
		if f.Format == shared.FormatMarkdown {
			ext = ".md"
		}
		f.Destination = shared.BaseName(absRoot) + ext
	}

	// Validate destination path for security
	if err := shared.ValidateDestinationPath(f.Destination); err != nil {
		return fmt.Errorf("validating destination path: %w", err)
	}

	return nil
}
