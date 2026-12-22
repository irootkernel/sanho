package architecture_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/irootkernel/sanho"

type listedPackage struct {
	ImportPath   string
	Imports      []string
	TestImports  []string
	XTestImports []string
}

func TestRepositoryArchitecture(t *testing.T) {
	packages := listInternalPackages(t)
	for _, pkg := range packages {
		imports := append([]string{}, pkg.Imports...)
		imports = append(imports, pkg.TestImports...)
		imports = append(imports, pkg.XTestImports...)
		for _, imported := range imports {
			if err := validateImport(pkg.ImportPath, imported); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestLayerRulesRejectOutwardDependencies(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		imported string
	}{
		{
			name:     "domain to infra",
			source:   modulePath + "/internal/domain/docs",
			imported: modulePath + "/internal/infra/git",
		},
		{
			name:     "usecase to config",
			source:   modulePath + "/internal/usecase/project",
			imported: modulePath + "/internal/config",
		},
		{
			name:     "usecase to infra",
			source:   modulePath + "/internal/usecase/hook",
			imported: modulePath + "/internal/infra/fs",
		},
		{
			name:     "infra to interface",
			source:   modulePath + "/internal/infra/httpclient",
			imported: modulePath + "/internal/interface/http",
		},
		{
			name:     "CLI to HTTP adapter",
			source:   modulePath + "/internal/interface/cli",
			imported: modulePath + "/internal/interface/http/dto",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateImport(test.source, test.imported); err == nil {
				t.Fatalf("validateImport(%q, %q) returned nil", test.source, test.imported)
			}
		})
	}
}

// baseWriteGuardFile is the one file allowed to call wsstate.SaveBase.
// It is `interface/cli`'s guarded writer; see its own doc comment for
// why the invariant needs an enforcement point rather than nine careful
// callers.
const baseWriteGuardFile = "internal/interface/cli/basewrite.go"

// wsstateImportPath is the package owning SaveBase.
const wsstateImportPath = modulePath + "/internal/infra/wsstate"

// guardedStateWriters are the wsstate functions that put a docs base on
// disk. Every one of them must be reached through the guard.
var guardedStateWriters = map[string]bool{
	"SaveBase": true,
}

// findDirectBaseWrites parses src and reports direct calls to guarded wsstate
// writers, resolving default, aliased, and dot imports while ignoring comments
// and string literals.
func findDirectBaseWrites(fset *token.FileSet, file string, src any) ([]string, error) {
	parsed, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil, err
	}

	aliases := map[string]bool{}
	dotImported := false
	for _, spec := range parsed.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || importPath != wsstateImportPath {
			continue
		}
		switch {
		case spec.Name == nil:
			aliases["wsstate"] = true
		case spec.Name.Name == "_":
			continue
		case spec.Name.Name == ".":
			dotImported = true
		default:
			aliases[spec.Name.Name] = true
		}
	}
	if len(aliases) == 0 && !dotImported {
		return nil, nil
	}

	var violations []string
	ast.Inspect(parsed, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.SelectorExpr:
			ident, ok := fun.X.(*ast.Ident)
			if ok && aliases[ident.Name] && guardedStateWriters[fun.Sel.Name] {
				pos := fset.Position(call.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d calls %s.%s", file, pos.Line, ident.Name, fun.Sel.Name))
			}
		case *ast.Ident:
			if dotImported && guardedStateWriters[fun.Name] {
				pos := fset.Position(call.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d calls %s", file, pos.Line, fun.Name))
			}
		}
		return true
	})
	return violations, nil
}

// TestBaseWritesGoThroughTheGuard is the meta-test the fourth review
// wave asked for.
//
// The failure class it protects has now been found four times, once per
// wave, and each time in a base write that looked locally correct. Three
// waves fixed three callers; what none of them could fix is that a new
// caller inherits none of the fixes. So "a recorded base may never be
// ahead of the docs the worktree carries" has a single enforcement point
// (interface/cli's writeBase), and this test fails the build the moment
// anything reaches around it.
//
// It parses Go ASTs rather than the package import graph on purpose: the
// thing being forbidden is a *call to a specific function*, and a
// package-level import rule cannot express it — interface/cli
// legitimately imports wsstate for the config, the note, and LoadBase.
//
// The scope is production code, the same boundary the depguard rule for
// os/exec draws. A test that writes a base file is CONSTRUCTING a
// workspace state to drive something else against; it is not a write
// path that a user's documents depend on, and forcing fixtures through
// the guard would mean fixtures could only build states the guard
// already believes in — which is the opposite of what a regression test
// for this failure class needs.
func TestBaseWritesGoThroughTheGuard(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()

	for _, file := range goSourceFiles(t, root) {
		relative := filepath.ToSlash(file)
		if relative == baseWriteGuardFile ||
			strings.HasSuffix(relative, "_test.go") ||
			strings.HasPrefix(relative, "internal/infra/wsstate/") {
			continue
		}
		violations, err := findDirectBaseWrites(fset, filepath.Join(root, file), nil)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, v := range violations {
			t.Errorf("%s directly.\n"+
				"Every docs-base write must go through the guard in %s, which proves the candidate "+
				"is not ahead of the docs the worktree carries before anything reaches disk. "+
				"Use the statePort's SaveBase/SaveSyncTargetBase instead.",
				v, baseWriteGuardFile)
		}
	}
}

func TestBaseWriteGuardAST(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantHits int
	}{
		{
			name: "aliased import call rejected",
			src: `package p
import ws "github.com/irootkernel/sanho/internal/infra/wsstate"
func f() { ws.SaveBase("", nil) }
`,
			wantHits: 1,
		},
		{
			name: "default import call rejected",
			src: `package p
import "github.com/irootkernel/sanho/internal/infra/wsstate"
func f() { wsstate.SaveBase("", nil) }
`,
			wantHits: 1,
		},
		{
			name: "dot import call rejected",
			src: `package p
import . "github.com/irootkernel/sanho/internal/infra/wsstate"
func f() { SaveBase("", nil) }
`,
			wantHits: 1,
		},
		{
			name: "comment mentioning wsstate.SaveBase ignored",
			src: `package p
import "github.com/irootkernel/sanho/internal/infra/wsstate"
// wsstate.SaveBase(dir, base) must go through writeBase.
func f() { _ = wsstate.LoadBase }
`,
			wantHits: 0,
		},
		{
			name: "string literal mentioning wsstate.SaveBase ignored",
			src: `package p
import "github.com/irootkernel/sanho/internal/infra/wsstate"
var s = "wsstate.SaveBase("
func f() { _ = wsstate.LoadBase }
`,
			wantHits: 0,
		},
		{
			name: "unrelated package SaveBase ignored",
			src: `package p
import other "example.com/other"
func f() { other.SaveBase("", nil) }
`,
			wantHits: 0,
		},
	}

	fset := token.NewFileSet()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hits, err := findDirectBaseWrites(fset, tc.name+".go", tc.src)
			if err != nil {
				t.Fatalf("findDirectBaseWrites: %v", err)
			}
			if len(hits) != tc.wantHits {
				t.Fatalf("got %d hits (%v), want %d", len(hits), hits, tc.wantHits)
			}
		})
	}
}

var forbiddenInterfaceFuncs = map[string]string{
	"Decide":      "publication case analysis belongs in domain/publish",
	"ShouldStamp": "the provenance stamping rule belongs in domain/provenance",
	"SelectBase":  "base selection belongs in domain/provenance",
}

var forbiddenInterfaceTypes = map[string]string{
	"Case":       "a case enumeration is a domain decision",
	"Status":     "a flow's outcome states belong to the use case that produces them",
	"Resolution": "the sync-resolution classification belongs to usecase/docsync",
}

func findInterfaceStateMachines(fset *token.FileSet, file string, src any) ([]string, error) {
	parsed, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil, err
	}

	var violations []string
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil {
				continue
			}
			if why, ok := forbiddenInterfaceFuncs[d.Name.Name]; ok {
				pos := fset.Position(d.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d declares func %s inside interface/: %s (AGENTS.md layering rules)", file, pos.Line, d.Name.Name, why))
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if why, ok := forbiddenInterfaceTypes[ts.Name.Name]; ok {
					pos := fset.Position(ts.Pos())
					violations = append(violations, fmt.Sprintf("%s:%d declares type %s inside interface/: %s (AGENTS.md layering rules)", file, pos.Line, ts.Name.Name, why))
				}
			}
		}
	}
	return violations, nil
}

// stateMachinePackages are the packages that decide *what happens next*
// — the case analysis, the sync/publication flows, and the provenance
// rules. The layering rules in AGENTS.md require them to live outside
// `interface/`, and this is that rule implemented.
//
// The reason is the one the guidance-closure suite rests on: a decision
// made inside the CLI can only be tested by driving the CLI, so it
// cannot be table-tested against the state space it actually covers.
// Every time a decision drifted into interface/ it stopped having unit
// tests — and the three reproductions this wave answers were all
// decisions, not renderings.
func TestStateMachinesLiveOutsideInterface(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()

	for _, file := range goSourceFiles(t, root) {
		relative := filepath.ToSlash(file)
		if !strings.HasPrefix(relative, "internal/interface/") || strings.HasSuffix(relative, "_test.go") {
			continue
		}
		violations, err := findInterfaceStateMachines(fset, filepath.Join(root, file), nil)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, v := range violations {
			t.Error(v)
		}
	}
}

func TestStateMachineGuardAST(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantHits int
	}{
		{
			name:     "top-level Decide rejected",
			src:      "package cli\nfunc Decide() {}\n",
			wantHits: 1,
		},
		{
			name:     "top-level Case type rejected",
			src:      "package cli\ntype Case int\n",
			wantHits: 1,
		},
		{
			name:     "method Decide allowed",
			src:      "package cli\ntype t struct{}\nfunc (t) Decide() {}\n",
			wantHits: 0,
		},
		{
			name:     "comment mentioning func Decide ignored",
			src:      "package cli\n// func Decide() and type Case live elsewhere.\nfunc ok() {}\n",
			wantHits: 0,
		},
	}

	fset := token.NewFileSet()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hits, err := findInterfaceStateMachines(fset, tc.name+".go", tc.src)
			if err != nil {
				t.Fatalf("findInterfaceStateMachines: %v", err)
			}
			if len(hits) != tc.wantHits {
				t.Fatalf("got %d hits (%v), want %d", len(hits), hits, tc.wantHits)
			}
		})
	}
}

// goSourceFiles lists every Go file in the module, module-relative and
// slash-separated.
func goSourceFiles(t *testing.T, root string) []string {
	t.Helper()

	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "bin", "data", "tmp":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}

func moduleRoot(t *testing.T) string {
	t.Helper()

	goModPath, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatalf("resolve go.mod: %v", err)
	}
	return filepath.Dir(strings.TrimSpace(string(goModPath)))
}

func listInternalPackages(t *testing.T) []listedPackage {
	t.Helper()

	root := moduleRoot(t)

	command := exec.Command("go", "list", "-json", "./internal/...")
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		t.Fatalf("list internal packages: %v", err)
	}

	decoder := json.NewDecoder(strings.NewReader(string(output)))
	var packages []listedPackage
	for decoder.More() {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err != nil {
			t.Fatalf("decode package graph: %v", err)
		}
		packages = append(packages, pkg)
	}
	return packages
}

func validateImport(source, imported string) error {
	if !strings.HasPrefix(source, modulePath+"/internal/") {
		return nil
	}
	if strings.HasPrefix(imported, modulePath+"/cmd/") {
		return forbiddenImport(source, imported)
	}

	switch {
	case inLayer(source, "config"):
		if isStandardLibrary(imported) {
			return nil
		}
		return forbiddenImport(source, imported)
	case inLayer(source, "domain"):
		if isStandardLibrary(imported) || inLayer(imported, "domain") {
			return nil
		}
		return forbiddenImport(source, imported)
	case inLayer(source, "usecase"):
		if isStandardLibrary(imported) || inLayer(imported, "domain") || inLayer(imported, "usecase") {
			return nil
		}
		return forbiddenImport(source, imported)
	case inLayer(source, "infra"):
		if !strings.HasPrefix(imported, modulePath+"/internal/") ||
			inLayer(imported, "config") ||
			inLayer(imported, "domain") ||
			inLayer(imported, "infra") {
			return nil
		}
		return forbiddenImport(source, imported)
	case strings.HasPrefix(source, modulePath+"/internal/interface/cli"):
		if strings.HasPrefix(imported, modulePath+"/internal/interface/http") {
			return forbiddenImport(source, imported)
		}
	case strings.HasPrefix(source, modulePath+"/internal/interface/http"):
		if strings.HasPrefix(imported, modulePath+"/internal/interface/cli") {
			return forbiddenImport(source, imported)
		}
	}
	return nil
}

func inLayer(importPath, layer string) bool {
	prefix := modulePath + "/internal/" + layer
	return importPath == prefix || strings.HasPrefix(importPath, prefix+"/")
}

func isStandardLibrary(importPath string) bool {
	if strings.HasPrefix(importPath, modulePath+"/") {
		return false
	}
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func forbiddenImport(source, imported string) error {
	return fmt.Errorf("forbidden architecture dependency: %s imports %s", source, imported)
}
