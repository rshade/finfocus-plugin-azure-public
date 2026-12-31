package bicepparse

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
)

const (
	extBicep      = ".bicep"
	extBicepParam = ".bicepparam"
	extJSON       = ".json"
)

func readRootEntries(
	ctx context.Context,
	rootPath string,
	format string,
	maxBytes int64,
) ([]fileEntry, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, errInvalid("root_path: %w", err)
	}

	collector := &rootCollector{ctx: ctx, root: root, format: format, remaining: maxBytes}
	walkErr := fs.WalkDir(root.FS(), ".", collector.visit)

	if closeErr := root.Close(); closeErr != nil && walkErr == nil {
		return nil, errInvalid("root_path: %w", closeErr)
	}
	if walkErr != nil {
		return nil, walkErr
	}

	files := collector.entries()
	sort.Slice(files, func(i, j int) bool {
		return files[i].path < files[j].path
	})
	return files, nil
}

// rootCollector reads the candidate files of one format under a root.
type rootCollector struct {
	ctx       context.Context
	root      *os.Root
	format    string
	remaining int64
	files     []collectedFile
}

type collectedFile struct {
	fileEntry

	info    fs.FileInfo
	symlink bool
}

func (c *rootCollector) visit(name string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return errInvalid("%s: %w", name, walkErr)
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if entry.IsDir() {
		if name != "." && isIgnoredWalkDir(entry.Name()) {
			return fs.SkipDir
		}
		return nil
	}
	symlink := entry.Type()&fs.ModeSymlink != 0
	candidate := isCandidateExtForFormat(name, c.format)
	if !candidate && !symlink {
		return nil
	}
	info, err := c.root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) && !candidate {
		return nil
	}
	if err != nil {
		return errInvalid("%s: %w", name, err)
	}
	if !candidate || symlink && info.IsDir() {
		return nil
	}
	file := collectedFile{info: info, symlink: symlink}
	if same := c.sameFile(file); same != nil {
		file.content = same.content
	} else {
		if file.content, err = readRegularRootFile(c.root, name, c.remaining); err != nil {
			return err
		}
		c.remaining -= int64(len(file.content))
	}
	file.path = name
	c.files = append(c.files, file)
	return nil
}

// sameFile returns the collected file that f links to, or that links to f. The
// real file is preferred over another symlink to it.
func (c *rootCollector) sameFile(f collectedFile) *collectedFile {
	var link *collectedFile
	for i := range c.files {
		other := &c.files[i]
		if !f.symlink && !other.symlink || f.path == other.path || !os.SameFile(f.info, other.info) {
			continue
		}
		if !other.symlink {
			return other
		}
		if link == nil {
			link = other
		}
	}
	return link
}

// entries returns the files read. Every symlink names the one file it stands
// for: the real file, or the first link when the real file is not in the input.
func (c *rootCollector) entries() []fileEntry {
	out := make([]fileEntry, len(c.files))
	for i, f := range c.files {
		out[i] = f.fileEntry
		if !f.symlink {
			continue
		}
		if same := c.sameFile(f); same != nil && (!same.symlink || same.path < f.path) {
			out[i].aliasOf = same.path
		}
	}
	return out
}

func isIgnoredWalkDir(baseName string) bool {
	return baseName == ".git" || baseName == "node_modules"
}

func isCandidateExtForFormat(name, format string) bool {
	ext := strings.ToLower(path.Ext(name))
	if format == FormatBicep {
		return ext == extBicep || ext == extBicepParam
	}
	return ext == extJSON
}

func readRegularRootFile(root *os.Root, name string, remaining int64) ([]byte, error) {
	file, err := openRootFileReadOnly(root, name)
	if err != nil {
		return nil, errInvalid("%s: %w", name, err)
	}
	content, readErr := readOpenedRootFile(file, name, remaining)
	if joined := errors.Join(readErr, file.Close()); joined != nil {
		return nil, joined
	}
	return content, nil
}

func readOpenedRootFile(file *os.File, name string, remaining int64) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, errInvalid("%s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, errInvalid("%s: expected regular file", name)
	}
	if info.Size() > remaining {
		return nil, errLimit("consumed input exceeds parse_max_input_bytes %d", DefaultMaxInputBytes)
	}
	content, err := io.ReadAll(io.LimitReader(file, remaining+1))
	if err != nil {
		return nil, errInvalid("%s: %w", name, err)
	}
	if int64(len(content)) > remaining {
		return nil, errLimit("consumed input exceeds parse_max_input_bytes %d", DefaultMaxInputBytes)
	}
	return content, nil
}
