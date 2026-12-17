# Basic Usage Examples

This directory contains practical examples of how to use gibidify for various
use cases.

## Simple Code Aggregation

The most basic use case - aggregate all code files from a project into a single
output:

```bash
# Aggregate all files from current directory to markdown
gibidify -source . -format markdown -destination output.md

# Aggregate specific directory to JSON
gibidify -source ./src -format json -destination code-dump.json

# Aggregate with custom worker count
gibidify -source ./project -format yaml -destination project.yaml -concurrency 8

# Without -format, the destination's extension picks it (markdown here)
gibidify -source . -destination output.md
```

## With Configuration File

For repeatable processing with custom settings:

1. Copy the configuration example:

```bash
cp config.example.yaml ~/.config/gibidify/config.yaml
```

1. Edit the configuration file to your needs, then run:

```bash
gibidify -source ./my-project
```

## Output Formats

### JSON Output

Best for programmatic processing and data analysis:

```bash
gibidify -source ./src -format json -destination api-code.json
```

Example JSON structure (paths are relative to `-source`):

```json
{
  "prefix": "",
  "suffix": "",
  "files": [
    {
      "path": "main.go",
      "content": "package main...",
      "language": "go"
    }
  ]
}
```

### Markdown Output  

Great for documentation and code reviews:

```bash
gibidify -source ./src -format markdown -destination code-review.md
```

### YAML Output

Structured and human-readable:

```bash
gibidify -source ./config -format yaml -destination config-dump.yaml
```

## Advanced Usage Examples

### Large Codebase Processing

For processing large projects with performance optimizations:

```bash
gibidify -source ./large-project \
        -format json \
        -destination large-output.json \
        -concurrency 16 \
        --verbose
```

### Memory-Conscious Processing

For systems with limited memory:

```bash
gibidify -source ./project \
        -format markdown \
        -destination output.md \
        -concurrency 4
```

### Filtered Processing

There is no include-pattern setting. Exclude what you do not want with
`.gitignore` / `.ignore` files in the source tree, `ignoreDirectories`, or the
`fileTypes` extension lists in `config.yaml` (see
[configuration-examples.md](configuration-examples.md)).

### CI/CD Integration

For automated documentation generation:

```bash
# In your CI pipeline
gibidify -source . \
        -format markdown \
        -destination docs/codebase.md \
        --no-colors \
        --no-progress \
        -concurrency 2
```

## Error Handling

### Graceful Failure Handling

The tool handles common issues gracefully:

```bash
# Exits 1 with a suggestion if the source doesn't exist
gibidify -source ./nonexistent -destination out.json

# Unreadable files are reported and skipped; the output is still written,
# but the exit status is non-zero so scripts notice the missing files
gibidify -source ./restricted-dir -destination out.md --verbose
```

A failed write (for example a full disk) or an interrupted run (Ctrl-C, exit
130) exits non-zero and leaves an existing output file untouched: the output is
renamed into place only after a successful run.

### Resource Limits

Configure the safety caps in your config file:

```yaml
resourceLimits:
  maxFiles: 5000
  maxTotalSize: 1073741824  # 1GB
```

## Performance Tips

1. **Adjust Concurrency**: The default is one worker per CPU core;
    `maxConcurrency` in config.yaml caps it
2. **Configure File Limits**: Set `fileSizeLimit` and `resourceLimits` for your
    use case
3. **Check Counts**: `--verbose` (shorthand for `--log-level info`) logs how
    many files were processed, skipped and failed; `--log-level debug` also
    logs why each skipped file was left out
4. **Use Progress Indicators**: Progress bars show on interactive terminals;
    disable with `--no-progress`

## Integration Examples

### With Git Hooks

Create a pre-commit hook to generate code documentation. The destination may sit
inside the source tree; gibidify never includes its own output file:

```bash
#!/bin/sh
# .git/hooks/pre-commit
gibidify -source . -format markdown -destination docs/current-code.md
git add docs/current-code.md
```

### With Make

Add to your Makefile. `.RECIPEPREFIX` (GNU make 3.82+) makes `>` start a
recipe line, so the snippet works when pasted; with the default prefix the
recipe lines must start with a tab:

```makefile
.RECIPEPREFIX = >

.PHONY: code-dump
code-dump:
> mkdir -p dist
> gibidify -source ./src -format json -destination dist/codebase.json

.PHONY: docs
docs:
> gibidify -source . -format markdown -destination docs/codebase.md
```

### Docker Usage

```dockerfile
FROM golang:1.26-alpine
RUN go install github.com/ivuorinen/gibidify@latest
WORKDIR /workspace
COPY . .
RUN mkdir -p /output && \
    gibidify -source . -format json -destination /output/codebase.json
```

## Common Use Cases

### 1. Code Review Preparation

```bash
gibidify -source ./feature-branch -format markdown -destination review.md
```

### 2. AI Code Analysis

```bash
gibidify -source ./src -format json -destination ai-input.json
```

### 3. Documentation Generation

```bash
gibidify -source ./lib -format markdown -destination api-docs.md
```

### 4. Backup Creation  

```bash
gibidify -source ./project -format yaml -destination backup-$(date +%Y%m%d).yaml
```

### 5. Code Migration Prep

```bash
gibidify -source ./legacy-code -format json -destination migration-analysis.json
```
