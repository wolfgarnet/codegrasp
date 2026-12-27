package navigate

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// Function is a function of the module, as a node of its call graph.
type Function struct {
	// Key tells functions apart: where it is declared.
	Key string
	// Name is "Name" or "Type.Method"; Package its package's name.
	Name    string
	Package string
	// Location is its declaration.
	Location
}

// CallLink is a call from one function to another, by their keys.
// Interface says it is made through an interface or a function value, so
// it may go to others too.
type CallLink struct {
	From      string
	To        string
	Interface bool
}

// CallGraph is the call graph around a function: what calls it, what
// those call it from, and so on to a depth, and the same for what it
// calls.
type CallGraph struct {
	Centre    string
	Functions []Function
	Links     []CallLink
	// Cut counts, by function, its callers or callees left out: past
	// the depth, or past the most functions shown.
	Cut map[string]int
}

// graphLink is a call as kept for the graph: the other end, and how.
type graphLink struct {
	other   string
	dynamic bool
}

// link records that caller calls callee, for the graph, when both are
// the module's.
func (calls *Calls) link(caller *ssa.Function, callee *ssa.Function, viaInterface bool) {
	from, to := calls.function(caller), calls.function(callee)
	if from == "" || to == "" {
		return
	}
	for _, kept := range calls.out[from] {
		if kept.other == to {
			return
		}
	}
	calls.out[from] = append(calls.out[from], graphLink{to, viaInterface})
	calls.in[to] = append(calls.in[to], graphLink{from, viaInterface})
}

// function keeps a function as a node, and gives its key; "" for one
// outside the module.
func (calls *Calls) function(function *ssa.Function) string {
	object := function.Object()
	key := calls.index.key(object)
	if key == "" {
		return ""
	}
	if _, ok := calls.functions[key]; ok {
		return key
	}
	location := calls.index.location(object.Pos(), len(object.Name()))
	if !calls.index.inModule(location.Path) {
		return ""
	}
	pkg := ""
	if object.Pkg() != nil {
		pkg = object.Pkg().Name()
	}
	calls.functions[key] = Function{Key: key, Name: functionName(function, function), Package: pkg, Location: location}
	return key
}

// FunctionAround is the function declared around a line of a file, its
// body or its declaration's line.
func (calls *Calls) FunctionAround(path string, line int) (Function, bool) {
	index := calls.index
	file, ok := index.files[filepath.Join(index.root, filepath.FromSlash(path))]
	if !ok || file.pkg.TypesInfo == nil {
		return Function{}, false
	}
	for _, declaration := range file.syntax.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction {
			continue
		}
		start, end := index.fileSet.Position(function.Pos()).Line, index.fileSet.Position(function.End()).Line
		if line < start || line > end {
			continue
		}
		object, isFunc := file.pkg.TypesInfo.Defs[function.Name].(*types.Func)
		if !isFunc {
			return Function{}, false
		}
		key := index.key(object)
		if known, ok := calls.functions[key]; ok {
			return known, true
		}
		// One that calls nothing of the module and that nothing calls is
		// still a graph: of one.
		name := function.Name.Name
		if signature, ok := object.Type().(*types.Signature); ok && signature.Recv() != nil {
			name = receiverTypeName(signature.Recv().Type()) + "." + name
		}
		return Function{Key: key, Name: name, Package: file.pkg.Name, Location: index.location(function.Name.Pos(), len(function.Name.Name))}, true
	}
	return Function{}, false
}

// Function is a function by its key.
func (calls *Calls) Function(key string) (Function, bool) {
	function, ok := calls.functions[key]
	return function, ok
}

// Around is the call graph around a function: its callers and callees,
// a step at a time each way to depth, at most most functions in all.
// What is left out is counted on the function it would hang from.
func (calls *Calls) Around(centre Function, depth int, most int) CallGraph {
	key := centre.Key
	graph := CallGraph{Centre: key, Cut: map[string]int{}}
	included := map[string]bool{key: true}
	graph.Functions = append(graph.Functions, centre)
	byName := func(links []graphLink) []graphLink {
		sorted := slices.Clone(links)
		slices.SortStableFunc(sorted, func(one graphLink, other graphLink) int {
			return strings.Compare(calls.functions[one.other].Name, calls.functions[other.other].Name)
		})
		return sorted
	}
	// The two sides take a step in turn, so both get a share of most.
	sides := []struct {
		links    map[string][]graphLink
		frontier []string
	}{{calls.in, []string{key}}, {calls.out, []string{key}}}
	for range depth {
		for side := range sides {
			var next []string
			for _, from := range sides[side].frontier {
				for _, link := range byName(sides[side].links[from]) {
					if included[link.other] {
						continue
					}
					if len(graph.Functions) >= most {
						graph.Cut[from]++
						continue
					}
					included[link.other] = true
					graph.Functions = append(graph.Functions, calls.functions[link.other])
					next = append(next, link.other)
				}
			}
			sides[side].frontier = next
		}
	}
	for _, side := range sides {
		for _, from := range side.frontier {
			for _, link := range side.links[from] {
				if !included[link.other] {
					graph.Cut[from]++
				}
			}
		}
	}
	for _, function := range graph.Functions {
		for _, link := range calls.out[function.Key] {
			if included[link.other] {
				graph.Links = append(graph.Links, CallLink{From: function.Key, To: link.other, Interface: link.dynamic})
			}
		}
	}
	return graph
}

// Package is a package of the module, as a node of its import graph.
type Package struct {
	Path string
	Name string
	// Folder is where it is, from the repository's top; Files how many
	// Go files it has, tests left out.
	Folder string
	Files  int
	// File is its first Go file, to go to.
	File string
}

// Import is a package importing another, by their paths.
type Import struct {
	From string
	To   string
}

// ImportGraph is the module's packages and which import which, the
// module's alone.
type ImportGraph struct {
	Packages []Package
	Imports  []Import
}

// Imports are the module's packages and their imports of each other, by
// path; tests left out.
func (index *Index) Imports() ImportGraph {
	var graph ImportGraph
	known := map[string]bool{}
	for _, pkg := range index.packages {
		if testVariant(pkg.ID, pkg.PkgPath) || known[pkg.PkgPath] || len(pkg.GoFiles) == 0 {
			continue
		}
		folder := index.relative(filepath.Dir(pkg.GoFiles[0]))
		if !index.inModule(folder) {
			continue
		}
		known[pkg.PkgPath] = true
		graph.Packages = append(graph.Packages, Package{Path: pkg.PkgPath, Name: pkg.Name, Folder: filepath.ToSlash(folder), Files: len(pkg.GoFiles), File: filepath.ToSlash(index.relative(pkg.GoFiles[0]))})
	}
	slices.SortFunc(graph.Packages, func(one Package, other Package) int { return strings.Compare(one.Path, other.Path) })
	seen := map[Import]bool{}
	for _, pkg := range index.packages {
		if testVariant(pkg.ID, pkg.PkgPath) || !known[pkg.PkgPath] || pkg.Types == nil {
			continue
		}
		for _, imported := range pkg.Types.Imports() {
			link := Import{From: pkg.PkgPath, To: imported.Path()}
			if known[imported.Path()] && !seen[link] {
				seen[link] = true
				graph.Imports = append(graph.Imports, link)
			}
		}
	}
	slices.SortFunc(graph.Imports, func(one Import, other Import) int {
		if compared := strings.Compare(one.From, other.From); compared != 0 {
			return compared
		}
		return strings.Compare(one.To, other.To)
	})
	return graph
}

// testVariant says a loaded package is a test build of one, or a
// package of tests.
func testVariant(id string, path string) bool {
	return strings.Contains(id, " [") || strings.HasSuffix(id, ".test") || strings.HasSuffix(path, "_test")
}

// TypeNode is a type, as a node of a package's type graph.
type TypeNode struct {
	Key  string
	Name string
	// Kind is struct, interface or type.
	Kind    string
	Package string
	// Outside says it is another package's, shown for its link to one of
	// the package's types.
	Outside bool
	Location
}

// TypeLink is one type embedding another, or implementing an interface,
// by their keys.
type TypeLink struct {
	From   string
	To     string
	Embeds bool
}

// TypeGraph is a package's types: which embed which, and which implement
// which interfaces, with the module's types in other packages that take
// part.
type TypeGraph struct {
	Package string
	Types   []TypeNode
	Links   []TypeLink
}

// TypeGraph is the type graph of the package a file is in; false for a
// file not in the index.
func (index *Index) TypeGraph(path string) (TypeGraph, bool) {
	file, ok := index.files[filepath.Join(index.root, filepath.FromSlash(path))]
	if !ok || file.pkg.Types == nil {
		return TypeGraph{}, false
	}
	own := file.pkg.Types
	graph := TypeGraph{Package: own.Name()}
	nodes := map[string]int{}
	add := func(object *types.TypeName) string {
		key := index.key(object)
		if key == "" {
			return ""
		}
		if _, ok := nodes[key]; ok {
			return key
		}
		kind := "type"
		switch object.Type().Underlying().(type) {
		case *types.Struct:
			kind = "struct"
		case *types.Interface:
			kind = "interface"
		}
		pkg := ""
		if object.Pkg() != nil {
			pkg = object.Pkg().Name()
		}
		nodes[key] = len(graph.Types)
		graph.Types = append(graph.Types, TypeNode{
			Key: key, Name: object.Name(), Kind: kind, Package: pkg,
			Outside:  object.Pkg() == nil || object.Pkg().Path() != own.Path(),
			Location: index.location(object.Pos(), len(object.Name())),
		})
		return key
	}
	linked := map[TypeLink]bool{}
	link := func(from string, to string, embeds bool) {
		edge := TypeLink{From: from, To: to, Embeds: embeds}
		if from != "" && to != "" && from != to && !linked[edge] {
			linked[edge] = true
			graph.Links = append(graph.Links, edge)
		}
	}
	scope := own.Scope()
	var mine []*types.TypeName
	for _, name := range scope.Names() {
		if object, ok := scope.Lookup(name).(*types.TypeName); ok && !object.IsAlias() {
			mine = append(mine, object)
			add(object)
		}
	}
	for _, object := range mine {
		from := index.key(object)
		switch underlying := object.Type().Underlying().(type) {
		case *types.Struct:
			for field := range underlying.Fields() {
				if embedded := namedOf(field.Type()); field.Embedded() && embedded != nil {
					link(from, add(embedded), true)
				}
			}
		case *types.Interface:
			for embedded := range underlying.EmbeddedTypes() {
				if named := namedOf(embedded); named != nil {
					link(from, add(named), true)
				}
			}
		}
	}
	// Implements: the package's types and the module's interfaces, and
	// the module's types and the package's interfaces. Empty interfaces
	// say nothing.
	module := index.namedTypes()
	interfaceOf := func(object *types.TypeName) *types.Interface {
		face, ok := object.Type().Underlying().(*types.Interface)
		if !ok || face.NumMethods() == 0 {
			return nil
		}
		return face
	}
	implements := func(object *types.TypeName, face *types.Interface) bool {
		if _, isInterface := object.Type().Underlying().(*types.Interface); isInterface {
			return false
		}
		return types.Implements(object.Type(), face) || types.Implements(types.NewPointer(object.Type()), face)
	}
	for _, object := range mine {
		if named, ok := object.Type().(*types.Named); !ok || named.TypeParams().Len() > 0 {
			continue // a generic type implements nothing until instanced
		}
		for _, other := range module {
			if face := interfaceOf(other.object); face != nil && implements(object, face) {
				link(index.key(object), add(other.object), false)
			}
			if face := interfaceOf(object); face != nil && implements(other.object, face) {
				link(add(other.object), index.key(object), false)
			}
		}
	}
	return graph, true
}

// namedOf is the named type a type is, or points to; nil for others.
func namedOf(typ types.Type) *types.TypeName {
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = pointer.Elem()
	}
	if named, ok := typ.(*types.Named); ok {
		return named.Obj()
	}
	return nil
}
