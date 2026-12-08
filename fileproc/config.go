// Package fileproc handles file processing, collection, and output formatting.
package fileproc

import (
	"strings"

	"github.com/ivuorinen/gibidify/config"
)

// ConfigureFromSettings applies the fileTypes settings to the process-wide
// registry. It runs before any worker starts, so the maps need no lock; with
// fileTypes.enabled false the built-in tables stay as they are. Custom entries
// are added before disabled ones are removed, so an extension listed in both
// ends up disabled. LoadConfig has already rejected blank entries, so none is
// skipped here.
func ConfigureFromSettings() {
	if !config.FileTypesEnabled() {
		return
	}

	r := DefaultRegistry()
	for _, ext := range config.CustomImageExtensions() {
		r.imageExts[normalizeConfiguredExtension(ext)] = true
	}
	for _, ext := range config.CustomBinaryExtensions() {
		r.binaryExts[normalizeConfiguredExtension(ext)] = true
	}
	for ext, lang := range config.CustomLanguages() {
		r.languageMap[normalizeConfiguredExtension(ext)] = strings.TrimSpace(lang)
	}
	for _, ext := range config.DisabledImageExtensions() {
		delete(r.imageExts, normalizeConfiguredExtension(ext))
	}
	for _, ext := range config.DisabledBinaryExtensions() {
		delete(r.binaryExts, normalizeConfiguredExtension(ext))
	}
	for _, ext := range config.DisabledLanguageExtensions() {
		delete(r.languageMap, normalizeConfiguredExtension(ext))
	}
}

// normalizeConfiguredExtension trims and lowercases an extension from the
// config file. Validation accepts " .foo" after trimming and lookups lowercase
// the file's extension, so storing it as written registered a key no file
// extension can equal.
func normalizeConfiguredExtension(ext string) string {
	return strings.ToLower(strings.TrimSpace(ext))
}
