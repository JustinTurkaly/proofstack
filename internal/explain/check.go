package explain

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

// Dispatched reads the commands a CLI's dispatch switch handles from its
// source file: every string in a case of the switch on cmd in the
// function named fn. Tests use it so the listing can't miss a command.
func Dispatched(file, fn string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn {
			continue
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			if id, ok := sw.Tag.(*ast.Ident); !ok || id.Name != "cmd" {
				return true
			}
			for _, s := range sw.Body.List {
				for _, e := range s.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						v, _ := strconv.Unquote(lit.Value)
						out = append(out, v)
					}
				}
			}
			return false
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no switch on cmd in %s", file, fn)
	}
	return out, nil
}

// Flags are the flags a usage line names, without dashes: "--to" in
// "[--to hurl|curl]", "-o", and "replay" in "--replay SERVICE=...".
func Flags(usage string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?:^|[\s\[|])--?([a-z][a-z0-9-]*)`).FindAllStringSubmatch(usage, -1) {
		out = append(out, m[1])
	}
	return out
}

// Words are the command words a usage line starts with after the tool's
// name, such as [spec read] in "proofstack spec read FILE".
func Words(usage string) []string {
	f := strings.Fields(usage)
	var out []string
	for _, w := range f[1:] {
		if !regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(w) || len(out) == 2 {
			break
		}
		out = append(out, w)
	}
	return out
}
