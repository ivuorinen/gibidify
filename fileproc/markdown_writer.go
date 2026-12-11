// Package fileproc handles file processing, collection, and output formatting.
package fileproc

import (
	"fmt"
	"io"
	"strings"
)

// MarkdownWriter handles Markdown format output.
type MarkdownWriter struct {
	outFile io.Writer
	suffix  string
}

// NewMarkdownWriter creates a new markdown writer.
func NewMarkdownWriter(outFile io.Writer) *MarkdownWriter {
	return &MarkdownWriter{outFile: outFile}
}

// Start writes the markdown header and stores the suffix for Close, which
// writes it after the last file.
func (w *MarkdownWriter) Start(prefix, suffix string) error {
	w.suffix = suffix

	if prefix == "" {
		return nil
	}
	_, err := fmt.Fprintf(w.outFile, "# %s\n\n", prefix)

	return err
}

// WriteFile writes a file entry in Markdown format.
func (w *MarkdownWriter) WriteFile(req WriteRequest) error {
	fence := codeFence(req.Content)
	_, err := fmt.Fprintf(
		w.outFile, "## File: `%s`\n%s%s\n%s\n%s\n\n", req.Path, fence, detectLanguage(req.Path), req.Content, fence,
	)

	return err
}

// Close writes the markdown footer using the suffix stored in Start.
func (w *MarkdownWriter) Close() error {
	if w.suffix == "" {
		return nil
	}
	_, err := fmt.Fprintf(w.outFile, "\n# %s\n", w.suffix)

	return err
}

// codeFence returns a backtick fence long enough that content cannot close it
// early. It uses one more backtick than the longest backtick run in content,
// with a minimum of three (the standard Markdown fence).
func codeFence(content string) string {
	longest, run := 0, 0
	for _, r := range content {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
			continue
		}
		run = 0
	}

	n := max(longest+1, 3)

	return strings.Repeat("`", n)
}
