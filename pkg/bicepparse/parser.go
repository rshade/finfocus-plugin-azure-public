package bicepparse

import (
	"bytes"
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

func parseEntries(
	ctx context.Context,
	format string,
	entries []fileEntry,
	opts Options,
) (*Result, error) {
	docs, sortedPaths, err := parseInputDocuments(format, entries)
	if err != nil {
		return nil, err
	}

	w := newWalker(ctx, docs, opts)
	var roots []rootTemplate
	if format == FormatBicep {
		roots = w.selectBicepRoots(sortedPaths)
	} else {
		roots = w.selectARMRoots(sortedPaths)
	}
	err = w.walkRoots(roots)
	if w.budget.err != nil {
		return nil, w.budget.err
	}
	if err != nil {
		return nil, err
	}
	if w.missingRegion != "" {
		return nil, errInvalid(
			"options.%s is required: the location of %q is not set or could not be evaluated",
			optionLocationKey,
			w.missingRegion,
		)
	}

	out := w.out
	if len(out.Resources) == 0 && len(out.Warnings) == 0 {
		out.Warnings = append(out.Warnings, Warning{
			Severity: SeverityInfo,
			Code:     WarningEmptyTemplate,
			Message:  "no supported Azure resources found in input",
		})
	}
	sortPureWarnings(out.Warnings)
	return out, nil
}

// parseInputDocuments maps every input path to its document. A symlink shares
// the document of its target, whose Path is the real file, and is not in the
// sorted paths.
func parseInputDocuments(format string, rawFiles []fileEntry) (map[string]*templateDocument, []string, error) {
	docs := make(map[string]*templateDocument, len(rawFiles))
	var sortedPaths []string
	for _, f := range rawFiles {
		if f.aliasOf != "" {
			continue
		}
		doc, err := loadDocument(format, f)
		if errors.Is(err, errUnrelatedJSON) && len(rawFiles) > 1 {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if doc == nil {
			continue
		}
		docs[f.path] = doc
		sortedPaths = append(sortedPaths, f.path)
	}
	for _, f := range rawFiles {
		if doc, ok := docs[f.aliasOf]; ok {
			docs[f.path] = doc
		}
	}
	sort.Strings(sortedPaths)
	return docs, sortedPaths, nil
}

// loadDocument parses one file, or returns nil for a file that is not a
// template or parameter file of the format.
func loadDocument(format string, f fileEntry) (*templateDocument, error) {
	ext := strings.ToLower(path.Ext(f.path))
	isBicep := ext == extBicep || ext == extBicepParam
	if format == FormatBicep && !isBicep || format == FormatARM && ext != extJSON {
		return nil, nil //nolint:nilnil // No document for an unrelated file.
	}
	content := bytes.TrimPrefix(f.content, []byte("\ufeff"))
	if !utf8.Valid(content) {
		return nil, errInvalid("%s: file is not valid UTF-8", f.path)
	}
	if isBicep {
		return loadBicepDocument(f.path, content, ext == extBicepParam)
	}
	return loadARMDocument(f.path, content)
}

// rootTemplate is an entrypoint template with the parameter file bound to it.
type rootTemplate struct {
	doc    *templateDocument
	params *templateDocument
}

func (w *walker) walkRoots(roots []rootTemplate) error {
	declared := make(map[string]bool, len(w.opts.Parameters))
	for _, root := range roots {
		overrides, err := w.rootOverrides(root, declared)
		if err != nil {
			return err
		}
		sc := scope{
			env:   newEvalEnv(root.doc, w.budget, w.opts.Location, overrides),
			stack: map[string]bool{root.doc.Path: true},
		}
		if len(roots) > 1 {
			sc.prefix = root.doc.Path + ":"
		}
		if err = w.visitDocument(sc); err != nil {
			return err
		}
	}
	for _, name := range sortedMapKeys(w.opts.Parameters) {
		if !declared[name] {
			key := "options." + optionParametersKey + "." + name
			w.warnf(WarningParametersSkipped, source{id: key}, "%s is not a parameter of any template", key)
		}
	}
	return nil
}

// rootOverrides merges parameter file values and options.parameters, which take
// precedence. A parameter file value that cannot be evaluated stays unresolved
// instead of falling back to the template default.
func (w *walker) rootOverrides(root rootTemplate, declared map[string]bool) (map[string]any, error) {
	out := make(map[string]any)
	if root.params != nil {
		env := newEvalEnv(root.params, w.budget, w.opts.Location, nil)
		for _, name := range sortedMapKeys(root.params.Params) {
			if decl, ok := lookupKey(w.budget, root.doc.Params, name); ok {
				out[decl.Name] = env.evalParam(name, 0).embed()
			}
		}
	}
	for _, name := range sortedMapKeys(w.opts.Parameters) {
		decl, ok := lookupKey(w.budget, root.doc.Params, name)
		if !ok {
			continue
		}
		declared[name] = true
		val, err := coerceOption(decl, w.opts.Parameters[name])
		if err != nil {
			return nil, err
		}
		out[decl.Name] = val
	}
	return out, nil
}

// selectARMRoots pairs each template with <name>.parameters.json. A single
// template also accepts a parameter file with another name.
func (w *walker) selectARMRoots(sortedPaths []string) []rootTemplate {
	var roots []rootTemplate
	for _, p := range sortedPaths {
		if doc := w.docs[p]; !doc.IsParams {
			roots = append(roots, rootTemplate{doc: doc})
		}
	}
	paramFiles := make(map[string]*templateDocument)
	for _, p := range sortedMapKeys(w.docs) {
		if doc := w.docs[p]; doc.IsParams {
			paramFiles[trimSuffixFold(p, armParamsFileSuffix)] = doc
		}
	}
	applied := make(map[*templateDocument]bool)
	for i, root := range roots {
		if params, ok := lookupKey(w.budget, paramFiles, trimSuffixFold(root.doc.Path, extJSON)); ok {
			roots[i].params = params
			applied[params] = true
		}
	}
	for _, base := range sortedMapKeys(paramFiles) {
		params := paramFiles[base]
		if applied[params] {
			continue
		}
		applied[params] = true
		if len(roots) == 1 && roots[0].params == nil {
			roots[0].params = params
			continue
		}
		w.warnUnusedParams(params, "no template to apply it to")
	}
	return roots
}

func (w *walker) warnUnusedParams(params *templateDocument, reason string) {
	w.warnf(WarningParametersSkipped, source{id: params.Path, file: params.Path},
		"parameter file %s not applied: %s", params.Path, reason)
}

func trimSuffixFold(s, suffix string) string {
	if cut := len(s) - len(suffix); cut >= 0 && strings.EqualFold(s[cut:], suffix) {
		return s[:cut]
	}
	return s
}
