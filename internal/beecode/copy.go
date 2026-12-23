package beecode

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// copyPackage copies the Go files of a Bee package without its tests, its
// mock and its protobuf messages. The copy uses the messages of the candidate:
// the wire format is the same. copies has the packages that are copied for the
// version, see importInCopy. It returns the paths of the new files, relative to dst.
func copyPackage(src, dst, srcPkg string, copies map[string]string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(src, func(srcPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, srcPath)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if isNotCopied(rel) {
				return filepath.SkipDir
			}
			// a subpackage with its own entry in bee-packages has its own copy
			if rel != "." && srcPkg != "" {
				if _, separate := copies[path.Join(srcPkg, filepath.ToSlash(rel))]; separate {
					return filepath.SkipDir
				}
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(srcPath)
		if err != nil {
			return err
		}
		b, err = rewriteImports(srcPath, b, copies)
		if err != nil {
			return err
		}
		files = append(files, rel)
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	return files, err
}

// isNotCopied reports whether a folder, directly below a Bee package, is left
// out of the copy of the package.
func isNotCopied(folder string) bool {
	return folder == "mock" || folder == "pb"
}

// rewriteImports changes the import paths of a Go file as importInCopy says.
// Every other byte of the file stays as it is. name is for messages.
func rewriteImports(name string, src []byte, copies map[string]string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var out []byte
	done := 0 // the bytes of src that are in out
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		newPath := importInCopy(importPath, copies)
		if newPath == importPath {
			continue
		}
		start := fset.PositionFor(spec.Path.Pos(), false).Offset
		out = append(out, src[done:start]...)
		out = strconv.AppendQuote(out, newPath)
		done = start + len(spec.Path.Value)
	}
	return append(out, src[done:]...), nil
}

// importInCopy returns the import path that a copied file uses in place of
// importPath. copies maps the import path of every copied package of the
// version to the import path of its copy. An import of a copied package, or of
// a folder below it, goes to the copy. An import of a folder that is not
// copied, or of any other package, stays as it is.
func importInCopy(importPath string, copies map[string]string) string {
	// from the import path up, so the closest copied package is found first
	for pkg := importPath; pkg != "." && pkg != "/"; pkg = path.Dir(pkg) {
		copyPath, ok := copies[pkg]
		if !ok {
			continue
		}
		below := strings.TrimPrefix(strings.TrimPrefix(importPath, pkg), "/")
		if folder, _, _ := strings.Cut(below, "/"); isNotCopied(folder) {
			return importPath
		}
		return path.Join(copyPath, below)
	}
	return importPath
}
