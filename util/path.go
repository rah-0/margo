package util

import (
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rah-0/margo/errs"
)

func EnsureDir(path string) error {
	// MkdirAll does nothing if the path already exists as a dir
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf(errs.FmtCreateDirectory, path, err)
	}
	return nil
}

func WriteGoFile(path string, content string) error {
	formatted, err := format.Source([]byte(content))
	if err != nil {
		return fmt.Errorf(errs.FmtFormatGoFile, path, err)
	}
	err = os.WriteFile(path, formatted, 0644)
	if err != nil {
		return fmt.Errorf(errs.FmtWriteGoFile, path, err)
	}
	return nil
}

// GetGoModuleImportPath returns the Go import path of the directory
// outputPath: the module path of the nearest go.mod at or above it, joined
// with outputPath relative to that go.mod. A relative outputPath is resolved
// against the current directory first, so the search continues above it.
func GetGoModuleImportPath(outputPath string) (string, error) {
	abs, err := filepath.Abs(outputPath)
	if err != nil {
		return "", fmt.Errorf(errs.FmtWrapQuotedCause, errs.ErrOutputPathInvalid, outputPath, err)
	}
	curr := abs

	for {
		goModPath := filepath.Join(curr, "go.mod")
		if _, err := os.Stat(goModPath); err == nil {
			// Read go.mod and extract module path
			data, err := os.ReadFile(goModPath)
			if err != nil {
				return "", fmt.Errorf(errs.FmtReadFile, goModPath, err)
			}
			modulePath := ModulePath(data)
			if modulePath == "" {
				return "", fmt.Errorf(errs.FmtWrapQuoted, errs.ErrModuleDirectiveNotFound, goModPath)
			}
			relPath, err := filepath.Rel(curr, abs)
			if err != nil {
				return "", fmt.Errorf(errs.FmtResolveOutputPathRelative, outputPath, curr, err)
			}
			importPath := path.Join(modulePath, filepath.ToSlash(relPath))
			return importPath, nil
		}

		parent := filepath.Dir(curr)
		if parent == curr {
			break // reached filesystem root
		}
		curr = parent
	}

	return "", fmt.Errorf(errs.FmtGoModuleNotFound, errs.ErrGoModuleNotFound, outputPath)
}

// ModulePath returns the module path that the first module directive of goMod
// declares, without a trailing // comment and unquoted when written as a "…"
// or `…` string. It returns "" when goMod has no module directive, the
// directive has no path, or its quoted path is malformed.
func ModulePath(goMod []byte) string {
	for line := range strings.SplitSeq(string(goMod), "\n") {
		v, ok := strings.CutPrefix(strings.TrimSpace(line), "module ")
		if !ok {
			continue
		}
		v, _, _ = strings.Cut(v, "//")
		v = strings.TrimSpace(v)
		if v != "" && (v[0] == '"' || v[0] == '`') {
			unquoted, err := strconv.Unquote(v)
			if err != nil {
				return ""
			}
			return unquoted
		}
		return v
	}
	return ""
}
