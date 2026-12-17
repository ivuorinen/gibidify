package cli

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

// TestParseFlagsFormatFromDestination verifies the destination's extension
// picks the format when -format is not given, and that an extension naming no
// format leaves the json default, or the given -format, in place. The
// destination itself is always used as given.
func TestParseFlagsFormatFromDestination(t *testing.T) {
	tests := []struct {
		name   string
		dest   string
		format []string // -format and its value, when the case gives one
		want   string
	}{
		{"md", "out.md", nil, shared.FormatMarkdown},
		{"markdown", "out.markdown", nil, shared.FormatMarkdown},
		{"yaml", "out.yaml", nil, shared.FormatYAML},
		{"yml", "out.yml", nil, shared.FormatYAML},
		{"json", "out.json", nil, shared.FormatJSON},
		{"extension case is ignored", "OUT.MD", nil, shared.FormatMarkdown},
		{"unknown extension keeps the default", "out.txt", nil, shared.FormatJSON},
		{"no extension keeps the default", "out", nil, shared.FormatJSON},
		{
			"unknown extension keeps -format", "out.txt",
			[]string{testutil.TestCLIFlagFormat, shared.FormatYAML}, shared.FormatYAML,
		},
		{
			"matching -format is normalized first", "out.yml",
			[]string{testutil.TestCLIFlagFormat, " YAML "}, shared.FormatYAML,
		},
	}

	src := t.TempDir()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), tt.dest)
			args := append(
				[]string{testutil.TestCLIFlagSource, src, testutil.TestCLIFlagDestination, dest}, tt.format...,
			)

			got, err := parseArgs(t, args...)
			testutil.MustSucceed(t, err, "ParseFlags")

			if got.Format != tt.want {
				t.Errorf("Format = %q, want %q", got.Format, tt.want)
			}
			if got.Destination != dest {
				t.Errorf("Destination = %q, want %q unchanged", got.Destination, dest)
			}
		})
	}
}

// TestParseFlagsFormatFromUncleanDestination verifies the extension is read
// from the path that is written: -destination out.md/ writes out.md, so it
// picks markdown, and an explicit -format json is a mismatch. The raw string's
// extension is empty, which kept the json default and skipped the check.
func TestParseFlagsFormatFromUncleanDestination(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(t.TempDir(), "out.md") + string(filepath.Separator)

	t.Run("picks the format", func(t *testing.T) {
		got, err := parseArgs(t, testutil.TestCLIFlagSource, src, testutil.TestCLIFlagDestination, dest)
		testutil.MustSucceed(t, err, "ParseFlags")
		if got.Format != shared.FormatMarkdown {
			t.Errorf("Format = %q, want %q", got.Format, shared.FormatMarkdown)
		}
	})

	t.Run("rejects another -format", func(t *testing.T) {
		_, err := parseArgs(
			t, testutil.TestCLIFlagSource, src, testutil.TestCLIFlagDestination, dest,
			testutil.TestCLIFlagFormat, shared.FormatJSON,
		)
		se, ok := errors.AsType[*shared.StructuredError](err)
		if !ok || se.Code != shared.CodeValidationFormatMismatch {
			t.Errorf("ParseFlags() error = %v, want code %s", err, shared.CodeValidationFormatMismatch)
		}
	})
}

// TestParseFlagsRejectsFormatDestinationMismatch verifies an explicit -format
// that disagrees with the destination's extension fails as a validation error
// naming both, instead of writing one format under another's extension.
func TestParseFlagsRejectsFormatDestinationMismatch(t *testing.T) {
	tests := []struct{ format, dest, ext string }{
		{shared.FormatMarkdown, "out.json", ".json"},
		{shared.FormatJSON, "out.md", ".md"},
		{shared.FormatYAML, "out.markdown", ".markdown"},
		{shared.FormatMarkdown, "OUT.YML", ".YML"},
	}

	src := t.TempDir()
	for _, tt := range tests {
		t.Run(tt.format+" into "+tt.dest, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), tt.dest)

			got, err := parseArgs(
				t, testutil.TestCLIFlagSource, src, testutil.TestCLIFlagDestination, dest,
				testutil.TestCLIFlagFormat, tt.format,
			)

			if got != nil {
				t.Errorf("ParseFlags() = %+v, want nil after an error", got)
			}
			se, ok := errors.AsType[*shared.StructuredError](err)
			if !ok || se.Type != shared.ErrorTypeValidation || se.Code != shared.CodeValidationFormatMismatch {
				t.Fatalf("ParseFlags() error = %v, want a validation StructuredError with code %s",
					err, shared.CodeValidationFormatMismatch)
			}
			want := "-format " + tt.format + " does not match the " + tt.ext + " extension of " + dest
			testutil.AssertErrorContains(t, err, want, "ParseFlags")
		})
	}
}
