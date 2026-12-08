package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

// parseArgs runs ParseFlags on args, restoring os.Args when the test ends.
func parseArgs(t *testing.T, args ...string) (*Flags, error) {
	t.Helper()
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })
	setupCommandLineArgs(args)

	return ParseFlags()
}

// removedWorkingDir makes the test's working directory a directory that no
// longer exists, so resolving a relative path fails. It skips the test where
// getcwd still resolves a removed directory (macOS).
func removedWorkingDir(t *testing.T) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "gone")
	testutil.MustSucceed(t, os.Mkdir(dir, 0o750), "creating working directory")
	t.Chdir(dir)
	testutil.MustSucceed(t, os.Remove(dir), "removing working directory")
	if _, err := os.Getwd(); err == nil {
		t.Skip("getcwd still succeeds for a removed directory on this system")
	}
}

// TestParseFlagsRejectsInvalidInput verifies ParseFlags fails, and stays
// unparsed, for input the flag package, the source check, the format check or
// the destination check rejects.
func TestParseFlagsRejectsInvalidInput(t *testing.T) {
	src := t.TempDir()
	file := testutil.CreateTestFile(t, src, "file.txt", []byte("x"))

	tests := []struct {
		name        string
		args        []string
		errContains string
	}{
		{"unknown flag", []string{"-bogus"}, "flag provided but not defined"},
		{"non-numeric concurrency", []string{testutil.TestCLIFlagConcurrency, "many"}, "invalid value"},
		{
			"missing source",
			[]string{testutil.TestCLIFlagSource, filepath.Join(src, "missing")},
			"validating source path",
		},
		{"source is a file", []string{testutil.TestCLIFlagSource, file}, "validating source path"},
		{
			"destination is a directory",
			[]string{testutil.TestCLIFlagSource, src, testutil.TestCLIFlagDestination, t.TempDir()},
			"validating destination path",
		},
		{
			// An unsupported format is named as such, not as a mismatch with
			// the extension, so the user is not sent to fix the destination.
			"unsupported format with a format extension",
			[]string{
				testutil.TestCLIFlagSource, src, testutil.TestCLIFlagFormat, "xml",
				testutil.TestCLIFlagDestination, filepath.Join(t.TempDir(), "out.json"),
			},
			"unsupported output format: xml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			redirectStderrToPipe(t)
			got, err := parseArgs(t, tt.args...)
			testutil.AssertErrorContains(t, err, tt.errContains, "ParseFlags")
			if got != nil {
				t.Errorf("ParseFlags() = %+v, want nil after an error", got)
			}
		})
	}
}

// TestParseFlagsVersionSkipsValidation verifies -version parses without a
// source and leaves the destination unset.
func TestParseFlagsVersionSkipsValidation(t *testing.T) {
	got, err := parseArgs(t, "-version")
	testutil.AssertNoError(t, err, "ParseFlags")
	if got == nil || !got.ShowVersion {
		t.Fatalf("ParseFlags() = %+v, want ShowVersion", got)
	}
	if got.SourceDir != "" || got.Destination != "" {
		t.Errorf("SourceDir = %q, Destination = %q; want both empty", got.SourceDir, got.Destination)
	}
}

// TestFlagsValidateRejectsBadSource verifies validate reports the source path
// check before checking any other flag.
func TestFlagsValidateRejectsBadSource(t *testing.T) {
	file := testutil.CreateTestFile(t, t.TempDir(), "file.txt", []byte("x"))

	for name, src := range map[string]string{"missing": filepath.Join(t.TempDir(), "missing"), "file": file} {
		t.Run(name, func(t *testing.T) {
			flags := &Flags{SourceDir: src, Format: "invalid", Concurrency: 0, LogLevel: "invalid"}
			testutil.AssertErrorContains(t, flags.validate(), "validating source path", "validate")
		})
	}
}

// TestFlagsSetDefaultDestinationErrors verifies setDefaultDestination fails
// when the source cannot be resolved or the destination is a directory.
func TestFlagsSetDefaultDestinationErrors(t *testing.T) {
	t.Run("relative source without working directory", func(t *testing.T) {
		removedWorkingDir(t)
		flags := &Flags{SourceDir: "src", Format: shared.FormatJSON}
		err := flags.setDefaultDestination()
		testutil.AssertErrorContains(t, err, "cannot resolve source path", "setDefaultDestination")
		if flags.Destination != "" {
			t.Errorf("Destination = %q, want it left unset", flags.Destination)
		}
	})

	t.Run("destination is a directory", func(t *testing.T) {
		flags := &Flags{SourceDir: t.TempDir(), Format: shared.FormatJSON, Destination: t.TempDir()}
		err := flags.setDefaultDestination()
		testutil.AssertErrorContains(t, err, "validating destination path", "setDefaultDestination")
	})
}
