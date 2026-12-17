// Package config handles application configuration management.
package config

import (
	"fmt"
	"math"
	"strings"

	"github.com/ivuorinen/gibidify/shared"
)

// valueKind is a YAML shape a configuration value can be required to have.
// name carries its article so it reads correctly in "<key> must be <name>".
type valueKind struct {
	name    string
	matches func(v any) bool
}

// The value kinds knownKeys uses.
var (
	kindInteger = valueKind{"an integer", isInteger}
	kindBoolean = valueKind{"a boolean", isBoolean}
	kindList    = valueKind{"a list", isList}
	kindMap     = valueKind{"a map", isMap}
)

// ValidateConfig validates the loaded configuration. A failure is a
// *shared.StructuredError naming the config file in use, if any.
func ValidateConfig() error {
	// Type errors first: the range checks below would otherwise report a
	// mistyped value as its zero value ("fileSizeLimit (0) must be at least 1024").
	validationErrors := validateTypes()
	validationErrors = append(validationErrors, validateRanges()...)
	validationErrors = append(validationErrors, validateList(shared.ConfigKeyIgnoreDirectories, rejectPathSeparator)...)
	validationErrors = append(validationErrors, validateFileTypeSettings()...)

	if len(validationErrors) > 0 {
		return shared.NewStructuredError(
			shared.ErrorTypeConfiguration,
			shared.CodeConfigValidation,
			"configuration validation failed: "+strings.Join(validationErrors, "; "),
			FileUsed(),
			map[string]any{"validation_errors": validationErrors},
		)
	}

	return nil
}

// validateTypes reports explicitly set keys whose value has the wrong YAML shape.
func validateTypes() []string {
	var validationErrors []string

	for _, key := range knownKeys {
		v, ok := getNested(cfg.values, key.name)
		if !ok {
			continue
		}
		if !key.kind.matches(v) {
			validationErrors = append(validationErrors,
				fmt.Sprintf("%s must be %s (got %T)", key.name, key.kind.name, v))
		}
	}

	return validationErrors
}

// isInteger reports whether v is an integer or a whole float. Whole floats
// count because YAML decodes forms like 1e9 as float64.
func isInteger(v any) bool {
	switch n := v.(type) {
	case int, int64:
		return true
	case float64:
		return n == math.Trunc(n)
	default:
		return false
	}
}

// isBoolean reports whether v is a bool.
func isBoolean(v any) bool {
	_, ok := v.(bool)

	return ok
}

// isList reports whether v is a list, as decoded from YAML or set in code.
func isList(v any) bool {
	switch v.(type) {
	case []any, []string:
		return true
	default:
		return false
	}
}

// isMap reports whether v is a map, as decoded from YAML or set in code.
func isMap(v any) bool {
	switch v.(type) {
	case map[string]any, map[string]string:
		return true
	default:
		return false
	}
}

// intRange is the inclusive range an integer setting must fall in.
type intRange struct {
	key      string
	min, max int64
}

// intRanges bounds every integer setting.
var intRanges = []intRange{
	{shared.ConfigKeyFileSizeLimit, shared.ConfigFileSizeLimitMin, shared.ConfigFileSizeLimitMax},
	{shared.ConfigKeyMaxConcurrency, 1, 100},
	{shared.ConfigKeyResourceLimitsMaxFiles, shared.ConfigMaxFilesMin, shared.ConfigMaxFilesMax},
	{shared.ConfigKeyResourceLimitsMaxTotalSize, shared.ConfigMaxTotalSizeMin, shared.ConfigMaxTotalSizeMax},
}

// validateRanges reports explicitly set integer settings outside their range.
// Unset keys are skipped: every default lies inside its range, and
// maxConcurrency has no default.
func validateRanges() []string {
	var validationErrors []string

	for _, r := range intRanges {
		if !IsSet(r.key) {
			continue
		}
		v := GetInt64(r.key)
		if v < r.min {
			validationErrors = append(validationErrors, fmt.Sprintf("%s (%d) must be at least %d", r.key, v, r.min))
		}
		if v > r.max {
			validationErrors = append(validationErrors, fmt.Sprintf("%s (%d) exceeds maximum (%d)", r.key, v, r.max))
		}
	}

	return validationErrors
}

// validateList reports each element of the list at key that is empty after
// trimming, or that reject gives a reason against. An unset key yields its
// default, which passes, so no IsSet check is needed; a value that is not a
// list reads as empty here and is reported by validateTypes.
func validateList(key string, reject func(elem string) string) []string {
	var validationErrors []string

	for i, elem := range GetStringSlice(key) {
		elem = strings.TrimSpace(elem)
		if elem == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s[%d] is empty", key, i))

			continue
		}
		if reason := reject(elem); reason != "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s[%d] (%s) %s", key, i, elem, reason))
		}
	}

	return validationErrors
}

// rejectPathSeparator rejects an ignoreDirectories entry holding a "/": entries
// are matched against single directory names, so a path never matches.
func rejectPathSeparator(dir string) string {
	if strings.Contains(dir, "/") {
		return "contains path separator - only directory names are allowed"
	}

	return ""
}

// rejectMissingDot rejects an extension without a leading dot: registry keys
// are filepath.Ext results such as ".svg", so "svg" would match nothing.
func rejectMissingDot(ext string) string {
	if !strings.HasPrefix(ext, ".") {
		return "must start with a dot"
	}

	return ""
}

// validateFileTypeSettings validates file type configuration settings. The
// disabled lists are checked like the custom ones: a dot-less "svg" matched no
// registry key (keys are filepath.Ext results such as ".svg") and silently did
// nothing.
func validateFileTypeSettings() []string {
	var validationErrors []string

	for _, key := range []string{
		shared.ConfigKeyFileTypesCustomImageExtensions,
		shared.ConfigKeyFileTypesCustomBinaryExtensions,
		shared.ConfigKeyFileTypesDisabledImageExtensions,
		shared.ConfigKeyFileTypesDisabledBinaryExtensions,
		shared.ConfigKeyFileTypesDisabledLanguageExts,
	} {
		validationErrors = append(validationErrors, validateList(key, rejectMissingDot)...)
	}

	return append(validationErrors, validateCustomLanguages()...)
}

// validateCustomLanguages reports custom language mappings with an empty or
// dot-less extension key or an empty language. An unset key yields an empty
// default map, which passes.
func validateCustomLanguages() []string {
	var validationErrors []string

	key := shared.ConfigKeyFileTypesCustomLanguages
	for ext, lang := range GetStringMapString(key) {
		ext = strings.TrimSpace(ext)
		if ext == "" {
			validationErrors = append(validationErrors, key+" contains empty extension key")

			continue
		}
		if rejectMissingDot(ext) != "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s extension (%s) must start with a dot", key,
				ext))
		}
		if strings.TrimSpace(lang) == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s[%s] has empty language value", key, ext))
		}
	}

	return validationErrors
}

// ValidateOutputFormat checks that format names a writer exactly. The match is
// exact because StartWriter switches on the same value: the case-insensitive
// check it replaced accepted "JSON", which then failed as an unsupported format
// after the whole tree had been collected. ParseFlags normalizes the flag.
func ValidateOutputFormat(format string) error {
	switch format {
	case shared.FormatJSON, shared.FormatYAML, shared.FormatMarkdown:
		return nil
	default:
		return shared.NewStructuredError(
			shared.ErrorTypeValidation,
			shared.CodeValidationFormat,
			fmt.Sprintf("unsupported output format: %s (supported: json, yaml, markdown)", format),
			"",
			map[string]any{"format": format},
		)
	}
}

// ValidateConcurrency checks if a concurrency level is valid.
func ValidateConcurrency(concurrency int) error {
	if concurrency < 1 {
		return shared.NewStructuredError(
			shared.ErrorTypeValidation,
			shared.CodeValidationConcurrency,
			fmt.Sprintf("concurrency (%d) must be at least 1", concurrency),
			"",
			map[string]any{"concurrency": concurrency},
		)
	}

	if IsSet(shared.ConfigKeyMaxConcurrency) {
		maxConcurrency := MaxConcurrency()
		if concurrency > maxConcurrency {
			return shared.NewStructuredError(
				shared.ErrorTypeValidation,
				shared.CodeValidationConcurrency,
				fmt.Sprintf("concurrency (%d) exceeds maximum (%d)", concurrency, maxConcurrency),
				"",
				map[string]any{"concurrency": concurrency, "max_concurrency": maxConcurrency},
			)
		}
	}

	return nil
}
