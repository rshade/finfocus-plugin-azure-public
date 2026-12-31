package bicepparse

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Sentinel errors returned by ParseFiles and ParseDir. Callers can classify
// failures using errors.Is.
var (
	// ErrUnsupportedFormat indicates a format other than FormatBicep or FormatARM.
	ErrUnsupportedFormat = errors.New("unsupported template format")

	// ErrInvalidInput indicates malformed syntax, invalid options, unsafe paths,
	// module cycles, exceeded loop/depth caps, or missing required location.
	ErrInvalidInput = errors.New("invalid template input")

	// ErrLimitExceeded indicates input bytes or evaluation budgets exceeded limits.
	ErrLimitExceeded = errors.New("template limit exceeded")
)

// WarningSeverity classifies structured diagnostics emitted during parsing.
type WarningSeverity string

const (
	// SeverityInfo reports informational notices such as an empty template.
	SeverityInfo WarningSeverity = "info"

	// SeverityWarning reports skipped resources, unresolved conditions, or
	// external modules/deployments not fetched offline.
	SeverityWarning WarningSeverity = "warning"
)

// Options configures parameter overrides and ambient scope location for
// ParseFiles and ParseDir.
type Options struct {
	// Location supplies resourceGroup().location and deployment().location.
	Location string

	// Parameters overrides parameter values from parameter files and defaults.
	// Values must be scalar strings, numbers, or booleans.
	Parameters map[string]any
}

// fileEntry is a named template or parameter file in memory. aliasOf is the path
// of the file a symlink duplicates, when that file is also in the input.
type fileEntry struct {
	path    string
	content []byte
	aliasOf string
}

// Resource is a parsed Azure resource preserving both the original ARM/Bicep
// type metadata and the mapped FinFocus Pulumi token when supported.
type Resource struct {
	SourceID          string
	Type              string // Canonical/raw ARM type without @apiVersion.
	APIVersion        string // Original @apiVersion or ARM apiVersion if present.
	PulumiType        string // Mapped azure-native:/Function App token.
	SKU               string
	Region            string
	Tags              map[string]string
	Attributes        map[string]any
	UnknownProperties []string
	File              string
	Line              int
}

// Warning is a structured non-fatal diagnostic produced during parsing.
type Warning struct {
	Severity WarningSeverity
	Code     string
	Message  string
	SourceID string
	File     string
	Line     int
}

// Result holds the normalized resources and sorted warnings from parsing.
type Result struct {
	Resources []Resource
	Warnings  []Warning
}

// ParseFiles parses in-memory Bicep or ARM files using pure Go types with no
// gRPC or protobuf dependencies in the returned Result.
func ParseFiles(
	ctx context.Context,
	format string,
	files map[string][]byte,
	opts Options,
) (*Result, error) {
	if err := validateFormat(format); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errInvalid("at least one file is required")
	}

	entries := make([]fileEntry, 0, len(files))
	var totalBytes int64
	for fp, body := range files {
		if err := validateRelativePath(fp); err != nil {
			return nil, err
		}
		totalBytes += int64(len(body))
		if totalBytes > DefaultMaxInputBytes {
			return nil, errLimit("consumed input exceeds parse_max_input_bytes %d", DefaultMaxInputBytes)
		}
		entries = append(entries, fileEntry{path: fp, content: body})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].path < entries[j].path
	})
	return parseEntries(ctx, format, entries, opts)
}

// ParseDir parses a local directory rooted at rootPath under os.OpenRoot
// confinement using pure Go types.
func ParseDir(
	ctx context.Context,
	format string,
	rootPath string,
	opts Options,
) (*Result, error) {
	if err := validateFormat(format); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rootPath) == "" {
		return nil, errInvalid("root path must be non-empty")
	}
	entries, err := readRootEntries(ctx, rootPath, format, DefaultMaxInputBytes)
	if err != nil {
		return nil, err
	}
	return parseEntries(ctx, format, entries, opts)
}

func validateFormat(format string) error {
	switch format {
	case FormatBicep, FormatARM:
		return nil
	default:
		return errFormat("unsupported format %q (expected %q or %q)", format, FormatBicep, FormatARM)
	}
}

func validateRelativePath(fp string) error {
	if fp == "" || strings.HasPrefix(fp, "/") || strings.HasPrefix(fp, `\`) || strings.ContainsRune(fp, 0) {
		return errInvalid("invalid file path %q", fp)
	}
	if strings.Contains(fp, ":") {
		return errInvalid("invalid file path %q", fp)
	}
	for _, seg := range strings.Split(fp, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errInvalid("invalid file path %q", fp)
		}
	}
	return nil
}

func errFormat(format string, args ...any) error {
	return wrapSentinel(ErrUnsupportedFormat, format, args...)
}

func errInvalid(format string, args ...any) error {
	return wrapSentinel(ErrInvalidInput, format, args...)
}

func errLimit(format string, args ...any) error {
	return wrapSentinel(ErrLimitExceeded, format, args...)
}

func wrapSentinel(sentinel error, format string, args ...any) error {
	return &parseError{sentinel: sentinel, err: fmt.Errorf(format, args...)}
}

// parseError classifies err by sentinel and keeps any cause it wraps.
type parseError struct {
	sentinel error
	err      error
}

func (e *parseError) Error() string   { return e.err.Error() }
func (e *parseError) Unwrap() []error { return []error{e.sentinel, e.err} }

func splitTypeAndVersion(rawType string) (string, string) {
	trimmed := strings.TrimSpace(rawType)
	if idx := strings.IndexByte(trimmed, '@'); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:]
	}
	return trimmed, ""
}

func sortPureWarnings(warnings []Warning) {
	sort.Slice(warnings, func(i, j int) bool {
		if warnings[i].SourceID != warnings[j].SourceID {
			return warnings[i].SourceID < warnings[j].SourceID
		}
		if warnings[i].Code != warnings[j].Code {
			return warnings[i].Code < warnings[j].Code
		}
		return warnings[i].Message < warnings[j].Message
	})
}
