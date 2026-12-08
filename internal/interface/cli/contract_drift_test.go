package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestContractDrift(t *testing.T) {
	codeConstants := sourceMachineErrorCodes(t)
	var readRows []readSchema
	if err := json.Unmarshal([]byte(documentedReadRows), &readRows); err != nil {
		t.Fatal(err)
	}
	contract := newVersionContract(versionJSON{})
	if err := validateContractDrift(codeConstants, contract.Errors, contract.ReadSchemas, newRootCmd(BuildInfo{})); err != nil {
		t.Fatal(err)
	}

	t.Run("new code without metadata", func(t *testing.T) {
		codes := []string{"new_code"}
		codes = append(codes, codeConstants...)
		assertDriftError(t, validateContractDrift(codes, contractErrorMetadata[:], readRows, newRootCmd(BuildInfo{})), "missing metadata for new_code")
	})
	t.Run("metadata for unknown code", func(t *testing.T) {
		errorRows := contractErrorMetadata
		errorRows[0].Code = "unknown_code"
		assertDriftError(t, validateContractDrift(codeConstants, errorRows[:], readRows, newRootCmd(BuildInfo{})), "unknown code unknown_code")
	})
	for _, tc := range []struct {
		command string
		missing string
	}{
		{"sync", "selector --inspect"},
		{"state", "selector --all"},
		{"status", "flag --refresh"},
		{"show", "flag --path"},
	} {
		t.Run(tc.command+" without "+tc.missing, func(t *testing.T) {
			root := newRootCmd(BuildInfo{})
			cmd := contractReadCommand(root, tc.command)
			cmd.ResetFlags()
			cmd.Flags().Bool("json", false, "Print JSON")
			if tc.command == "show" {
				cmd.Flags().Bool("refresh", false, "Refresh")
			}
			assertDriftError(t, validateContractDrift(codeConstants, contractErrorMetadata[:], readRows, root), "missing "+tc.missing)
		})
	}
}

func assertDriftError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("drift validation = %v, want %q", err, want)
	}
}

func sourceMachineErrorCodes(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "errors.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	known := make(map[string]bool)
	var values []string
	var mapper *ast.FuncDecl
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Name.Name == "machineErrorCode" {
				mapper = decl
			}
		case *ast.GenDecl:
			if decl.Tok != token.CONST {
				continue
			}
			for _, spec := range decl.Specs {
				spec := spec.(*ast.ValueSpec)
				for i, name := range spec.Names {
					if !strings.HasPrefix(name.Name, "code") {
						continue
					}
					if i >= len(spec.Values) {
						t.Fatalf("%s needs an explicit string value", name.Name)
					}
					literal, ok := spec.Values[i].(*ast.BasicLit)
					if !ok || literal.Kind != token.STRING {
						t.Fatalf("%s needs a string literal", name.Name)
					}
					value, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					known[name.Name] = true
					values = append(values, value)
				}
			}
		}
	}
	if mapper == nil {
		t.Fatal("errors.go is missing machineErrorCode")
	}
	ast.Inspect(mapper.Body, func(node ast.Node) bool {
		ret, ok := node.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(ret.Results) != 1 {
			t.Fatal("machineErrorCode must return one declared code")
		}
		name, ok := ret.Results[0].(*ast.Ident)
		if !ok || !known[name.Name] {
			t.Errorf("machineErrorCode returns an undeclared code at %d", ret.Pos())
		}
		return false
	})
	return values
}

func validateContractDrift(codeConstants []string, errorRows []errorMetadata, readRows []readSchema, root *cobra.Command) error {
	known := make(map[string]bool, len(codeConstants))
	for _, code := range codeConstants {
		if known[code] {
			return fmt.Errorf("duplicate code constant %s", code)
		}
		known[code] = true
	}
	listed := make(map[string]bool, len(errorRows))
	for _, row := range errorRows {
		if !known[row.Code] {
			return fmt.Errorf("metadata names unknown code %s", row.Code)
		}
		if listed[row.Code] {
			return fmt.Errorf("duplicate metadata for %s", row.Code)
		}
		listed[row.Code] = true
	}
	for _, code := range codeConstants {
		if !listed[code] {
			return fmt.Errorf("missing metadata for %s", code)
		}
	}
	for _, row := range readRows {
		if err := validateContractRead(root, row); err != nil {
			return fmt.Errorf("%s: %w", row.Command, err)
		}
	}
	return nil
}

func contractReadCommand(root *cobra.Command, name string) *cobra.Command {
	commands := root.Commands()
	i := slices.IndexFunc(commands, func(cmd *cobra.Command) bool { return cmd.Name() == name })
	if i == -1 {
		return nil
	}
	return commands[i]
}

func validateContractRead(root *cobra.Command, row readSchema) (err error) {
	name, selectors, _ := strings.Cut(row.Command, " ")
	cmd := contractReadCommand(root, name)
	if cmd == nil {
		return fmt.Errorf("unknown command %q", name)
	}
	if _, err := cmd.Flags().GetBool("json"); err != nil {
		return fmt.Errorf("missing boolean --json flag: %w", err)
	}
	for _, flags := range [][]string{row.NetworkFlags, row.LocalFlags} {
		for _, literal := range flags {
			flagName, ok := strings.CutPrefix(literal, "--")
			if !ok || cmd.Flags().Lookup(flagName) == nil {
				return fmt.Errorf("missing flag %s", literal)
			}
		}
	}
	for _, literal := range strings.Fields(selectors) {
		flagName, ok := strings.CutPrefix(literal, "--")
		flag := cmd.Flags().Lookup(flagName)
		if !ok || flag == nil || flag.Value.Type() != "bool" {
			return fmt.Errorf("missing selector %s", literal)
		}
		// Apply the fixed value and restore it before returning so probes can
		// reuse a tree without changing the defaults or any Changed bits.
		original := flag.Value.String()
		defer func() { err = errors.Join(err, flag.Value.Set(original)) }()
		if err := flag.Value.Set("true"); err != nil {
			return fmt.Errorf("apply selector %s: %w", literal, err)
		}
	}
	actualTarget := "none"
	if acceptsWorkspaceTarget(cmd) {
		actualTarget = "worktree"
	}
	if row.Target != actualTarget {
		return fmt.Errorf("target = %s, Cobra accepts %s", row.Target, actualTarget)
	}
	return nil
}
