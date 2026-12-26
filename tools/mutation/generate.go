package main

// The faults that follow from a list in the code are generated from it, so a new
// field, operator or month is covered without anyone adding a line here.

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
)

// operatorMutants drops each allowed operator from each field and adds each
// disallowed one, as read from the operators map of the validator.
func operatorMutants() ([]mutant, error) {
	all, err := operatorNames()
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(validateFile)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, validateFile, src, 0)
	if err != nil {
		return nil, err
	}
	// The package level variables, to resolve a list shared by several fields.
	vars := map[string]ast.Expr{}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Names) == len(spec.Values) {
			for i, name := range spec.Names {
				vars[name.Name] = spec.Values[i]
			}
		}
		return true
	})
	table, ok := vars["operators"].(*ast.CompositeLit)
	if !ok {
		return nil, errors.New("no operators map in " + validateFile)
	}

	text := func(n ast.Node) string {
		return string(src[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset])
	}
	var list []mutant
	for _, element := range table.Elts {
		entry := element.(*ast.KeyValueExpr)
		value := entry.Value
		if name, ok := value.(*ast.Ident); ok {
			value = vars[name.Name]
		}
		allowed, ok := value.(*ast.CompositeLit)
		if !ok {
			return nil, errors.New("cannot read the operators of " + text(entry.Key))
		}
		var have []string
		for _, op := range allowed.Elts {
			have = append(have, text(op))
		}
		field := text(entry.Key)
		for _, op := range all {
			verb, ops := "allow ", append(slices.Clone(have), op)
			if i := slices.Index(have, op); i >= 0 {
				verb, ops = "drop ", slices.Delete(slices.Clone(have), i, i+1)
			}
			list = append(list, mutant{
				name: verb + field + " " + op, file: validateFile,
				old: text(entry), new: field + ": {" + strings.Join(ops, ", ") + "}",
			})
		}
	}
	return list, nil
}

// operatorNames returns the constants of type Operator.
func operatorNames() ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), ruleFile, nil, 0)
	if err != nil {
		return nil, err
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			if kind, ok := spec.Type.(*ast.Ident); ok && kind.Name == "Operator" {
				names = append(names, spec.Names[0].Name)
			}
		}
		return true
	})
	if len(names) == 0 {
		return nil, errors.New("no operators in " + ruleFile)
	}
	return names, nil
}

// monthMutants writes each month with the name of the next one.
func monthMutants() []mutant {
	months := strings.Fields("Ocak Şubat Mart Nisan Mayıs Haziran Temmuz Ağustos Eylül Ekim Kasım Aralık")
	var list []mutant
	for i, month := range months {
		list = append(list, mutant{"month " + month + " misnamed", describeFile,
			`"` + month + `"`, `"` + months[(i+1)%len(months)] + `"`})
	}
	return list
}
