package navigate

import (
	"go/types"
	"sort"
)

// namedType is a type declared at package level in the module.
type namedType struct {
	object *types.TypeName
	named  *types.Named
}

// namedTypes are the module's package-level types, each once though a
// package and its test variant both declare it; generic ones left out,
// since only their instances implement anything.
func (index *Index) namedTypes() []namedType {
	seen := map[string]bool{}
	var found []namedType
	for _, pkg := range index.packages {
		if pkg.Types == nil {
			continue
		}
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			object, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || object.IsAlias() {
				continue
			}
			named, ok := object.Type().(*types.Named)
			if !ok || named.TypeParams().Len() > 0 {
				continue
			}
			key := index.key(object)
			if key == "" || seen[key] || !index.inModule(index.location(object.Pos(), 0).Path) {
				continue
			}
			seen[key] = true
			found = append(found, namedType{object: object, named: named})
		}
	}
	return found
}

// Implementations are, for an interface at a place, the module's types
// that implement it; for any other type, the module's interfaces it
// implements; for a method, the methods those have of its name. name is
// what was asked about. ok is false when no type or method is named
// there.
func (index *Index) Implementations(path string, line int, column int) ([]Reference, string, bool) {
	object, _, ok := index.objectAt(path, line, column)
	if !ok {
		return nil, "", false
	}
	method := ""
	var asked types.Type
	switch typed := object.(type) {
	case *types.TypeName:
		asked = typed.Type()
	case *types.Func:
		signature, _ := typed.Type().(*types.Signature)
		if signature == nil || signature.Recv() == nil {
			return nil, "", false
		}
		method = typed.Name()
		asked = signature.Recv().Type()
		if pointer, isPointer := asked.(*types.Pointer); isPointer {
			asked = pointer.Elem()
		}
	default:
		return nil, "", false
	}
	if named, isNamed := asked.(*types.Named); isNamed && named.TypeParams().Len() > 0 {
		return nil, object.Name(), true
	}
	askedInterface, isInterface := asked.Underlying().(*types.Interface)
	if isInterface && askedInterface.Empty() {
		return nil, object.Name(), true // everything implements it
	}
	var references []Reference
	add := func(candidate namedType) {
		target := types.Object(candidate.object)
		if method != "" {
			var holder types.Type = types.NewPointer(candidate.named)
			if types.IsInterface(candidate.named) {
				holder = candidate.named
			}
			found, _, _ := types.LookupFieldOrMethod(holder, true, candidate.object.Pkg(), method)
			if found == nil {
				return
			}
			target = found
		}
		location := index.location(target.Pos(), len(target.Name()))
		references = append(references, Reference{Location: location, Text: index.lineText(target.Pos())})
	}
	for _, candidate := range index.namedTypes() {
		if index.key(candidate.object) == index.key(namedObject(asked)) {
			continue
		}
		candidateInterface, candidateIsInterface := candidate.named.Underlying().(*types.Interface)
		switch {
		case isInterface && !candidateIsInterface:
			if types.Implements(candidate.named, askedInterface) || types.Implements(types.NewPointer(candidate.named), askedInterface) {
				add(candidate)
			}
		case !isInterface && candidateIsInterface && !candidateInterface.Empty():
			if types.Implements(asked, candidateInterface) || types.Implements(types.NewPointer(asked), candidateInterface) {
				add(candidate)
			}
		}
	}
	sort.Slice(references, func(first int, second int) bool {
		a, b := references[first].Location, references[second].Location
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return references, object.Name(), true
}

// namedObject is a named type's declaration, nil for other types.
func namedObject(asked types.Type) types.Object {
	if named, ok := asked.(*types.Named); ok {
		return named.Obj()
	}
	return nil
}

// Kind says what the identifier at a place names, for what to offer on
// it: "func", "method", "type", or "" for anything else.
func (index *Index) Kind(path string, line int, column int) string {
	object, _, ok := index.objectAt(path, line, column)
	if !ok {
		return ""
	}
	switch typed := object.(type) {
	case *types.TypeName:
		return "type"
	case *types.Func:
		if signature, isSignature := typed.Type().(*types.Signature); isSignature && signature.Recv() != nil {
			return "method"
		}
		return "func"
	}
	return ""
}
