// Package fileproc handles file processing, collection, and output formatting.
package fileproc

// IsImage checks if the file extension indicates an image file.
func (r *FileTypeRegistry) IsImage(filename string) bool {
	return r.imageExts[normalizeExtension(filename)]
}

// IsBinary checks if the file extension indicates a binary file, including
// extensionless names listed as binary (such as .DS_Store's lowercase form).
func (r *FileTypeRegistry) IsBinary(filename string) bool {
	return r.binaryExts[normalizeExtension(filename)] || isSpecialFile(filename, r.binaryExts)
}

// Language returns the language identifier for the given filename based on its
// extension; a name without one maps to no language.
func (r *FileTypeRegistry) Language(filename string) string {
	return r.languageMap[normalizeExtension(filename)]
}
