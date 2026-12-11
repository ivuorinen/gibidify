// Package fileproc provides a writer for the output of the file processor.
package fileproc

import (
	"bufio"
	"os"

	"github.com/ivuorinen/gibidify/shared"
)

// outputBufferSize is the write buffer between the format writers and the
// output file. Unbuffered, the YAML writer issued one write(2) per content line
// (900k syscalls for a 22 MB tree).
const outputBufferSize = 64 << 10

// StartWriter writes every request from writeCh to outFile in the given format
// and returns once writeCh is closed. It returns the first error from Start,
// WriteFile, Close or the final flush, unwrapped: the caller adds the
// destination path and the one "failed to write output" message.
//
// writeCh is always drained, even after an error or for an unsupported format:
// producers block on sends to writeCh, so returning early would deadlock every
// worker (a full disk at Start hung the process indefinitely).
func StartWriter(outFile *os.File, writeCh <-chan WriteRequest, format, prefix, suffix string) error {
	buffered := bufio.NewWriterSize(outFile, outputBufferSize)

	var writer FormatWriter
	switch format {
	case shared.FormatMarkdown:
		writer = NewMarkdownWriter(buffered)
	case shared.FormatJSON:
		writer = NewJSONWriter(buffered)
	case shared.FormatYAML:
		writer = NewYAMLWriter(buffered)
	default:
		for range writeCh {
			// Discard: the requests are drained only so producers never block.
		}

		return shared.NewStructuredError(
			shared.ErrorTypeValidation,
			shared.CodeValidationFormat,
			"unsupported format: "+format,
			"",
			map[string]any{"format": format},
		)
	}

	err := writer.Start(prefix, suffix)
	for req := range writeCh {
		if err == nil {
			err = writer.WriteFile(req)
		}
	}
	if err == nil {
		err = writer.Close()
	}
	if err == nil {
		err = buffered.Flush()
	}

	return err
}
