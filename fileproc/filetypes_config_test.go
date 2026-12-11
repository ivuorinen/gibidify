package fileproc

import (
	"testing"

	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

// registryWant lists file names and what the configured registry must report
// for each. languages maps a file name to its language, "" meaning none.
type registryWant struct {
	images, notImages     []string
	binaries, notBinaries []string
	languages             map[string]string
}

// configureFromSettingsCases pairs fileTypes settings with the registry they
// must produce. The custom extensions are not built in, so each check fails if
// the setting is ignored.
var configureFromSettingsCases = []struct {
	name     string
	settings map[string]any
	want     registryWant
}{
	{
		name: "custom types are added",
		settings: map[string]any{
			shared.ConfigKeyFileTypesCustomImageExtensions:  []string{".avif"},
			shared.ConfigKeyFileTypesCustomBinaryExtensions: []string{testutil.TestExtensionCustom},
			shared.ConfigKeyFileTypesCustomLanguages:        map[string]string{".zig": "zig"},
		},
		want: registryWant{
			images:    []string{"a.avif", testutil.TestFilePNG},
			binaries:  []string{"a.custom", testutil.TestFileEXE},
			languages: map[string]string{"main.zig": "zig", testutil.TestFileGo: "go"},
		},
	},
	{
		name: "disabled defaults are removed",
		settings: map[string]any{
			shared.ConfigKeyFileTypesDisabledImageExtensions:  []string{".gif"},
			shared.ConfigKeyFileTypesDisabledBinaryExtensions: []string{".exe"},
			shared.ConfigKeyFileTypesDisabledLanguageExts:     []string{".rb"},
		},
		want: registryWant{
			images:      []string{testutil.TestFilePNG},
			notImages:   []string{"a.gif"},
			binaries:    []string{testutil.TestFileDLL},
			notBinaries: []string{testutil.TestFileEXE},
			languages:   map[string]string{"a.rb": "", testutil.TestFileGo: "go"},
		},
	},
	{
		// Validation accepts " .foo" after trimming, and lookups lowercase the
		// file's extension, so entries are stored trimmed and lowercased.
		name: "entries are trimmed and lowercased",
		settings: map[string]any{
			shared.ConfigKeyFileTypesCustomImageExtensions:    []string{" .AVIF "},
			shared.ConfigKeyFileTypesCustomBinaryExtensions:   []string{".Foo "},
			shared.ConfigKeyFileTypesCustomLanguages:          map[string]string{" .ZIG ": " zig "},
			shared.ConfigKeyFileTypesDisabledImageExtensions:  []string{" .PNG"},
			shared.ConfigKeyFileTypesDisabledBinaryExtensions: []string{".EXE "},
			shared.ConfigKeyFileTypesDisabledLanguageExts:     []string{" .GO"},
		},
		want: registryWant{
			images:      []string{"a.avif", "a.AVIF"},
			notImages:   []string{testutil.TestFilePNG},
			binaries:    []string{"data.foo"},
			notBinaries: []string{testutil.TestFileEXE},
			languages:   map[string]string{"main.zig": "zig", "main.ZIG": "zig", testutil.TestFileGo: ""},
		},
	},
	{
		name: "disabled wins over custom",
		settings: map[string]any{
			shared.ConfigKeyFileTypesCustomImageExtensions:   []string{".avif"},
			shared.ConfigKeyFileTypesDisabledImageExtensions: []string{".avif"},
		},
		want: registryWant{notImages: []string{"a.avif"}},
	},
	{
		name: "nothing applies with file types disabled",
		settings: map[string]any{
			shared.ConfigKeyFileTypesEnabled:                 false,
			shared.ConfigKeyFileTypesCustomImageExtensions:   []string{".avif"},
			shared.ConfigKeyFileTypesDisabledImageExtensions: []string{".png"},
		},
		want: registryWant{images: []string{testutil.TestFilePNG}, notImages: []string{"a.avif"}},
	},
}

// TestConfigureFromSettings checks what each fileTypes setting does to the
// process-wide registry.
func TestConfigureFromSettings(t *testing.T) {
	for _, tt := range configureFromSettingsCases {
		t.Run(tt.name, func(t *testing.T) {
			ResetRegistryForTesting()
			t.Cleanup(ResetRegistryForTesting)
			testutil.SetConfigKeys(t, tt.settings)

			ConfigureFromSettings()

			checkRegistry(t, DefaultRegistry(), tt.want)
		})
	}
}

// checkRegistry reports every file name in want that r classifies otherwise.
func checkRegistry(t *testing.T, r *FileTypeRegistry, want registryWant) {
	t.Helper()
	classifications := []struct {
		method string
		is     func(string) bool
		names  []string
		want   bool
	}{
		{"IsImage", r.IsImage, want.images, true},
		{"IsImage", r.IsImage, want.notImages, false},
		{"IsBinary", r.IsBinary, want.binaries, true},
		{"IsBinary", r.IsBinary, want.notBinaries, false},
	}
	for _, c := range classifications {
		for _, name := range c.names {
			if got := c.is(name); got != c.want {
				t.Errorf("%s(%q) = %v, want %v", c.method, name, got, c.want)
			}
		}
	}
	for name, lang := range want.languages {
		if got := r.Language(name); got != lang {
			t.Errorf("Language(%q) = %q, want %q", name, got, lang)
		}
	}
}
