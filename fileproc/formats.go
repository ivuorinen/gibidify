// Package fileproc handles file processing, collection, and output formatting.
package fileproc

// FileData represents a single file's path and content.
type FileData struct {
	Path     string `json:"path"     yaml:"path"`
	Content  string `json:"content"  yaml:"content"`
	Language string `json:"language" yaml:"language"`
}

// FormatWriter defines the interface for format-specific writers.
type FormatWriter interface {
	Start(prefix, suffix string) error
	WriteFile(req WriteRequest) error
	Close() error
}

// detectLanguage tries to infer the code block language from the file extension.
func detectLanguage(filePath string) string {
	registry := DefaultRegistry()

	return registry.Language(filePath)
}
