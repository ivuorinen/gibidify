package cli

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

const testDirPlaceholder = "testdir"

// setupTestArgs prepares test arguments by replacing testdir with actual temp directory.
func setupTestArgs(t *testing.T, args []string, want *Flags) ([]string, *Flags) {
	t.Helper()

	if !containsFlag(args, testutil.TestCLIFlagSource) {
		return args, want
	}

	tempDir := t.TempDir()
	modifiedArgs := replaceTestDirInArgs(args, tempDir)

	// Handle nil want parameter (used for error test cases)
	if want == nil {
		return modifiedArgs, nil
	}

	modifiedWant := updateWantFlags(*want, tempDir)

	return modifiedArgs, &modifiedWant
}

// replaceTestDirInArgs replaces testdir placeholder with actual temp directory in args.
func replaceTestDirInArgs(args []string, tempDir string) []string {
	modifiedArgs := make([]string, len(args))
	copy(modifiedArgs, args)

	for i, arg := range modifiedArgs {
		if arg == testDirPlaceholder {
			modifiedArgs[i] = tempDir

			break
		}
	}

	return modifiedArgs
}

// updateWantFlags updates the want flags with temp directory replacements. A
// default destination keeps the extension the case wrote, so the case checks
// the extension ParseFlags picks instead of one rebuilt from the format.
func updateWantFlags(want Flags, tempDir string) Flags {
	modifiedWant := want

	if want.SourceDir == testDirPlaceholder {
		modifiedWant.SourceDir = tempDir
		if ext, ok := strings.CutPrefix(want.Destination, testDirPlaceholder+"."); ok {
			modifiedWant.Destination = testutil.BaseName(tempDir) + "." + ext
		}
	}

	return modifiedWant
}

// runParseFlagsTest runs a single parse flags test.
func runParseFlagsTest(t *testing.T, args []string, want *Flags, wantErr bool, errContains string) {
	t.Helper()

	// Capture and restore original os.Args
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	modifiedArgs, modifiedWant := setupTestArgs(t, args, want)
	setupCommandLineArgs(modifiedArgs)

	got, err := ParseFlags()

	if wantErr {
		if err == nil {
			t.Error("ParseFlags() expected error, got nil")

			return
		}
		if errContains != "" && !strings.Contains(err.Error(), errContains) {
			t.Errorf("ParseFlags() error = %v, want error containing %v", err, errContains)
		}

		return
	}

	if err != nil {
		t.Errorf("ParseFlags() unexpected error = %v", err)

		return
	}

	verifyFlags(t, got, modifiedWant)
}

func TestParseFlags(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		want        *Flags
		wantErr     bool
		errContains string
	}{
		{
			name: "valid basic flags",
			args: []string{testutil.TestCLIFlagSource, "testdir", testutil.TestCLIFlagFormat, "markdown"},
			want: &Flags{
				SourceDir:   "testdir",
				Format:      "markdown",
				Concurrency: runtime.NumCPU(),
				Destination: "testdir.md",
				LogLevel:    string(shared.LogLevelWarn),
			},
			wantErr: false,
		},
		{
			name: "valid with all flags",
			args: []string{
				testutil.TestCLIFlagSource, "testdir",
				testutil.TestCLIFlagDestination, testutil.TestOutputMD,
				"-prefix", "# Header",
				"-suffix", "# Footer",
				testutil.TestCLIFlagFormat, "markdown",
				testutil.TestCLIFlagConcurrency, "4",
				"-verbose",
				"-no-colors",
				"-no-progress",
			},
			want: &Flags{
				SourceDir:   "testdir",
				Destination: testutil.TestOutputMD,
				Prefix:      "# Header",
				Suffix:      "# Footer",
				Format:      "markdown",
				Concurrency: 4,
				Verbose:     true,
				NoColors:    true,
				NoProgress:  true,
				LogLevel:    string(shared.LogLevelInfo), // -verbose raises the default level
			},
			wantErr: false,
		},
		{
			name: "explicit log-level wins over verbose",
			args: []string{
				testutil.TestCLIFlagSource, "testdir",
				testutil.TestCLIFlagDestination, testutil.TestOutputMD,
				"-verbose",
				"-log-level", "error",
			},
			want: &Flags{
				SourceDir:   "testdir",
				Destination: testutil.TestOutputMD,
				Format:      "markdown", // from the destination's extension
				Concurrency: runtime.NumCPU(),
				Verbose:     true,
				LogLevel:    string(shared.LogLevelError),
			},
			wantErr: false,
		},
		{
			// Validation lowercased the format but StartWriter compared the raw
			// value, so "-format JSON" failed only after collecting the tree.
			name: "format is case-insensitive",
			args: []string{testutil.TestCLIFlagSource, "testdir", testutil.TestCLIFlagFormat, "JSON"},
			want: &Flags{
				SourceDir:   "testdir",
				Format:      "json",
				Concurrency: runtime.NumCPU(),
				Destination: "testdir.json",
				LogLevel:    string(shared.LogLevelWarn),
			},
		},
		{
			name: "format is trimmed",
			args: []string{testutil.TestCLIFlagSource, "testdir", testutil.TestCLIFlagFormat, " yaml "},
			want: &Flags{
				SourceDir:   "testdir",
				Format:      "yaml",
				Concurrency: runtime.NumCPU(),
				Destination: "testdir.yaml",
				LogLevel:    string(shared.LogLevelWarn),
			},
		},
		{
			name:        "missing source directory",
			args:        []string{testutil.TestCLIFlagFormat, "markdown"},
			wantErr:     true,
			errContains: "source directory is required",
		},
		{
			name:        "invalid format",
			args:        []string{testutil.TestCLIFlagSource, "testdir", testutil.TestCLIFlagFormat, "invalid"},
			wantErr:     true,
			errContains: "validating output format",
		},
		{
			// flag stops parsing at "stray"; the flags after it used to be dropped.
			name: "positional argument before flags",
			args: []string{
				testutil.TestCLIFlagSource, "testdir", "stray",
				testutil.TestCLIFlagFormat, "yaml", testutil.TestCLIFlagDestination, "out.yaml",
			},
			wantErr:     true,
			errContains: `unexpected argument "stray"`,
		},
		{
			name:        "source given as an argument",
			args:        []string{"testdir", testutil.TestCLIFlagFormat, "yaml"},
			wantErr:     true,
			errContains: `unexpected argument "testdir"`,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				runParseFlagsTest(t, tt.args, tt.want, tt.wantErr, tt.errContains)
			},
		)
	}
}

// validateFlagsValidationResult validates flag validation test results.
func validateFlagsValidationResult(t *testing.T, err error, wantErr bool, errContains string) {
	t.Helper()

	if wantErr {
		if err == nil {
			t.Error("Flags.validate() expected error, got nil")

			return
		}
		if errContains != "" && !strings.Contains(err.Error(), errContains) {
			t.Errorf("Flags.validate() error = %v, want error containing %v", err, errContains)
		}

		return
	}

	if err != nil {
		t.Errorf("Flags.validate() unexpected error = %v", err)
	}
}

func TestFlagsvalidate(t *testing.T) {
	tempDir := t.TempDir()

	tests := []struct {
		name        string
		flags       *Flags
		wantErr     bool
		errContains string
	}{
		{
			name: "valid flags",
			flags: &Flags{
				SourceDir:   tempDir,
				Format:      "markdown",
				Concurrency: 4,
				LogLevel:    "warn",
			},
			wantErr: false,
		},
		{
			name: "empty source directory",
			flags: &Flags{
				Format:      "markdown",
				Concurrency: 4,
				LogLevel:    "warn",
			},
			wantErr:     true,
			errContains: "source directory is required",
		},
		{
			name: "invalid format",
			flags: &Flags{
				SourceDir:   tempDir,
				Format:      "invalid",
				Concurrency: 4,
				LogLevel:    "warn",
			},
			wantErr:     true,
			errContains: "validating output format",
		},
		{
			name: "invalid log level",
			flags: &Flags{
				SourceDir:   tempDir,
				Format:      "json",
				Concurrency: 4,
				LogLevel:    "invalid",
			},
			wantErr:     true,
			errContains: "invalid log level",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				err := tt.flags.validate()
				validateFlagsValidationResult(t, err, tt.wantErr, tt.errContains)
			},
		)
	}
}

// validateDefaultDestinationResult validates default destination test results.
func validateDefaultDestinationResult(
	t *testing.T,
	flags *Flags,
	err error,
	wantDestination string,
	wantErr bool,
	errContains string,
) {
	t.Helper()

	if wantErr {
		if err == nil {
			t.Error("Flags.setDefaultDestination() expected error, got nil")

			return
		}
		if errContains != "" && !strings.Contains(err.Error(), errContains) {
			t.Errorf("Flags.setDefaultDestination() error = %v, want error containing %v", err, errContains)
		}

		return
	}

	if err != nil {
		t.Errorf("Flags.setDefaultDestination() unexpected error = %v", err)

		return
	}

	if flags.Destination != wantDestination {
		t.Errorf("Flags.Destination = %v, want %v", flags.Destination, wantDestination)
	}
}

func TestFlagssetDefaultDestination(t *testing.T) {
	tempDir := t.TempDir()
	baseName := testutil.BaseName(tempDir)

	tests := []struct {
		name            string
		flags           *Flags
		wantDestination string
		wantErr         bool
		errContains     string
	}{
		{
			name: "set default destination markdown",
			flags: &Flags{
				SourceDir: tempDir,
				Format:    "markdown",
				LogLevel:  "warn",
			},
			wantDestination: baseName + ".md",
			wantErr:         false,
		},
		{
			name: "set default destination json",
			flags: &Flags{
				SourceDir: tempDir,
				Format:    "json",
				LogLevel:  "warn",
			},
			wantDestination: baseName + ".json",
			wantErr:         false,
		},
		{
			name: "set default destination yaml",
			flags: &Flags{
				SourceDir: tempDir,
				Format:    "yaml",
				LogLevel:  "warn",
			},
			wantDestination: baseName + ".yaml",
			wantErr:         false,
		},
		{
			name: "preserve existing destination",
			flags: &Flags{
				SourceDir:   tempDir,
				Format:      "yaml",
				Destination: "custom-output.yaml",
				LogLevel:    "warn",
			},
			wantDestination: "custom-output.yaml",
			wantErr:         false,
		},
		{
			name: "nonexistent source path still generates destination",
			flags: &Flags{
				SourceDir: "/nonexistent/path/that/should/not/exist",
				Format:    "markdown",
				LogLevel:  "warn",
			},
			wantDestination: "exist.md", // Based on filepath.Base of the path
			wantErr:         false,      // filepath.Abs does not check existence
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				err := tt.flags.setDefaultDestination()
				validateDefaultDestinationResult(t, tt.flags, err, tt.wantDestination, tt.wantErr, tt.errContains)
			},
		)
	}
}

// TestParseFlagsErrorsAreStructured verifies ParseFlags fails with a
// StructuredError carrying the code main's formatter picks suggestions by. An
// undefined flag, a missing -source and an invalid -log-level were plain
// errors, formatted only because run's "parsing flags" prefix contains "flag".
func TestParseFlagsErrorsAreStructured(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code string
	}{
		{"undefined flag", []string{"-bogus"}, shared.CodeValidationArgument},
		{"missing source", []string{testutil.TestCLIFlagFormat, "json"}, shared.CodeValidationRequired},
		{
			"invalid log level",
			[]string{testutil.TestCLIFlagSource, testDirPlaceholder, "-log-level", "loud"},
			shared.CodeValidationArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origArgs := os.Args
			t.Cleanup(func() { os.Args = origArgs })
			args, _ := setupTestArgs(t, tt.args, nil)
			setupCommandLineArgs(args)

			_, err := ParseFlags()

			var se *shared.StructuredError
			if !errors.As(err, &se) || se.Code != tt.code {
				t.Errorf("ParseFlags() error = %v, want a StructuredError with code %s", err, tt.code)
			}
		})
	}
}

// Helper functions

// setupCommandLineArgs sets up command line arguments for testing.
func setupCommandLineArgs(args []string) {
	os.Args = append([]string{"gibidify"}, args...)
}

// containsFlag checks if a flag is present in the arguments.
func containsFlag(args []string, flagName string) bool {
	return slices.Contains(args, flagName)
}

// verifyFlags compares two Flags structs for testing.
func verifyFlags(t *testing.T, got, want *Flags) {
	t.Helper()

	if got.SourceDir != want.SourceDir {
		t.Errorf("SourceDir = %v, want %v", got.SourceDir, want.SourceDir)
	}
	if got.Destination != want.Destination {
		t.Errorf("Destination = %v, want %v", got.Destination, want.Destination)
	}
	if got.Prefix != want.Prefix {
		t.Errorf("Prefix = %v, want %v", got.Prefix, want.Prefix)
	}
	if got.Suffix != want.Suffix {
		t.Errorf("Suffix = %v, want %v", got.Suffix, want.Suffix)
	}
	if got.Format != want.Format {
		t.Errorf("Format = %v, want %v", got.Format, want.Format)
	}
	if got.Concurrency != want.Concurrency {
		t.Errorf("Concurrency = %v, want %v", got.Concurrency, want.Concurrency)
	}
	if got.NoColors != want.NoColors {
		t.Errorf("NoColors = %v, want %v", got.NoColors, want.NoColors)
	}
	if got.NoProgress != want.NoProgress {
		t.Errorf("NoProgress = %v, want %v", got.NoProgress, want.NoProgress)
	}
	if got.Verbose != want.Verbose {
		t.Errorf("Verbose = %v, want %v", got.Verbose, want.Verbose)
	}
	if got.LogLevel != want.LogLevel {
		t.Errorf("LogLevel = %v, want %v", got.LogLevel, want.LogLevel)
	}
	if got.NoUI != want.NoUI {
		t.Errorf("NoUI = %v, want %v", got.NoUI, want.NoUI)
	}
}

// BenchmarkSetDefaultDestination measures the setDefaultDestination operation.
func BenchmarkSetDefaultDestination(b *testing.B) {
	tempDir := b.TempDir()

	for b.Loop() {
		flags := &Flags{
			SourceDir: tempDir,
			Format:    "markdown",
			LogLevel:  "warn",
		}
		_ = flags.setDefaultDestination()
	}
}

// BenchmarkSetDefaultDestinationAllFormats measures setDefaultDestination across all formats.
func BenchmarkSetDefaultDestinationAllFormats(b *testing.B) {
	tempDir := b.TempDir()
	formats := []string{"markdown", "json", "yaml"}

	for b.Loop() {
		for _, format := range formats {
			flags := &Flags{
				SourceDir: tempDir,
				Format:    format,
				LogLevel:  "warn",
			}
			_ = flags.setDefaultDestination()
		}
	}
}

// BenchmarkFlagsValidate measures the validate operation.
func BenchmarkFlagsValidate(b *testing.B) {
	tempDir := b.TempDir()
	flags := &Flags{
		SourceDir:   tempDir,
		Destination: "output.md",
		Format:      "markdown",
		LogLevel:    "warn",
	}

	for b.Loop() {
		_ = flags.validate()
	}
}

// BenchmarkFlagsValidateAllFormats measures validate across all formats.
func BenchmarkFlagsValidateAllFormats(b *testing.B) {
	tempDir := b.TempDir()
	formats := []string{"markdown", "json", "yaml"}

	for b.Loop() {
		for _, format := range formats {
			flags := &Flags{
				SourceDir:   tempDir,
				Destination: "output." + format,
				Format:      format,
				LogLevel:    "warn",
			}
			_ = flags.validate()
		}
	}
}
