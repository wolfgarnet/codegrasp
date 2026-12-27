package navigate

import (
	"context"
	"fmt"
	"go/types"
	"sort"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// Call is one call: a caller's call site, or a callee's definition.
type Call struct {
	// Function names the caller or the callee: "Name", "Type.Method",
	// "pkg.Name" outside the caller's package.
	Function string
	// Location is where to go: the call site for a caller, the callee's
	// declaration for a callee.
	Location
	// Text is the line at Location.
	Text string
}

// Calls is the module's call graph: who calls each function and what it
// calls, interface and function-value calls resolved by the types that
// can flow to them (VTA). Building it takes seconds on a large module:
// Index.Calls runs in the background.
type Calls struct {
	index *Index
	// callers and callees are by the function's key, its declaration's
	// place, so a package and its test variant are one function.
	callers map[string][]Call
	callees map[string][]Call
	// functions, out and in are the graph between the module's
	// functions, by key, for drawing.
	functions map[string]Function
	out       map[string][]graphLink
	in        map[string][]graphLink
}

// Calls builds the call graph of the module's functions. It reads the
// index and never changes it, so it may run beside queries.
func (index *Index) Calls(ctx context.Context) (calls *Calls, err error) {
	defer func() {
		// SSA asserts what type checking should have ruled out; a module
		// it trips on has no calls rather than no goreview.
		if recovered := recover(); recovered != nil {
			calls, err = nil, fmt.Errorf("building the call graph: %v", recovered) //nolint:errorlint // a panic, not an error
		}
	}()
	program := ssa.NewProgram(index.fileSet, ssa.InstantiateGenerics)
	created := map[*types.Package]bool{}
	var create func(pkg *types.Package)
	create = func(pkg *types.Package) {
		if created[pkg] {
			return
		}
		created[pkg] = true
		for _, imported := range pkg.Imports() {
			create(imported)
		}
		program.CreatePackage(pkg, nil, nil, true)
	}
	var built []*ssa.Package
	for _, pkg := range index.packages {
		if pkg.Types == nil || pkg.IllTyped || pkg.TypesInfo == nil || created[pkg.Types] {
			continue
		}
		for _, imported := range pkg.Types.Imports() {
			create(imported)
		}
		created[pkg.Types] = true
		built = append(built, program.CreatePackage(pkg.Types, pkg.Syntax, pkg.TypesInfo, true))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, pkg := range built {
		pkg.Build()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	functions := ssautil.AllFunctions(program)
	graph := vta.CallGraph(functions, nil)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	calls = &Calls{
		index: index, callers: map[string][]Call{}, callees: map[string][]Call{},
		functions: map[string]Function{}, out: map[string][]graphLink{}, in: map[string][]graphLink{},
	}
	seen := map[string]bool{}
	_ = callgraph.GraphVisitEdges(graph, func(edge *callgraph.Edge) error {
		if edge.Site == nil || !edge.Site.Pos().IsValid() {
			return nil
		}
		if edge.Callee.Func.Object() == nil && edge.Callee.Func.Parent() != nil {
			return nil // a closure called: its calls are its function's
		}
		caller := named(edge.Caller.Func)
		callee := named(edge.Callee.Func)
		if caller == nil || callee == nil || caller.Object() == nil || callee.Object() == nil {
			return nil
		}
		site := index.location(edge.Site.Pos(), 0)
		if !index.inModule(site.Path) {
			return nil
		}
		calleeKey := index.key(callee.Object())
		calls.add(seen, calls.callers, calleeKey, Call{Function: functionName(caller, callee), Location: site, Text: index.lineText(edge.Site.Pos())})
		calls.addCallee(seen, index.key(caller.Object()), callee, caller)
		common := edge.Site.Common()
		calls.link(caller, callee, common.IsInvoke() || common.StaticCallee() == nil)
		// A call through an interface is also a call of its method.
		if common.IsInvoke() && common.Method != nil {
			calls.add(seen, calls.callers, index.key(common.Method), Call{Function: functionName(caller, callee), Location: site, Text: index.lineText(edge.Site.Pos())})
		}
		return nil
	})
	for _, list := range []map[string][]Call{calls.callers, calls.callees} {
		for key := range list {
			sortCalls(list[key])
		}
	}
	return calls, nil
}

// addCallee records that caller calls callee, at the callee's
// declaration.
func (calls *Calls) addCallee(seen map[string]bool, callerKey string, callee *ssa.Function, caller *ssa.Function) {
	object := callee.Object()
	location := calls.index.location(object.Pos(), len(object.Name()))
	calls.add(seen, calls.callees, callerKey, Call{Function: functionName(callee, caller), Location: location, Text: calls.index.lineText(object.Pos())})
}

func (calls *Calls) add(seen map[string]bool, into map[string][]Call, key string, call Call) {
	unique := fmt.Sprintf("%p|%s|%s|%d|%d|%s", into, key, call.Path, call.Line, call.Column, call.Function)
	if key == "" || seen[unique] {
		return
	}
	seen[unique] = true
	into[key] = append(into[key], call)
}

// named is the declared function a function belongs to: itself, the one
// a closure is inside, or the generic one an instance is of.
func named(function *ssa.Function) *ssa.Function {
	for function != nil {
		if origin := function.Origin(); origin != nil {
			function = origin
		}
		if function.Object() != nil {
			return function
		}
		function = function.Parent()
	}
	return nil
}

// functionName names a function as read from beside: "Name" or
// "Type.Method", with its package's name when not beside's.
func functionName(function *ssa.Function, beside *ssa.Function) string {
	object, ok := function.Object().(*types.Func)
	if !ok {
		return function.Name()
	}
	name := object.Name()
	signature, _ := object.Type().(*types.Signature)
	if signature != nil && signature.Recv() != nil {
		name = receiverTypeName(signature.Recv().Type()) + "." + name
	}
	if object.Pkg() != nil && (beside.Object() == nil || beside.Object().Pkg() == nil || beside.Object().Pkg().Path() != object.Pkg().Path()) {
		name = object.Pkg().Name() + "." + name
	}
	return name
}

// receiverTypeName is a receiver's type without pointer or type
// arguments.
func receiverTypeName(receiver types.Type) string {
	if pointer, ok := receiver.(*types.Pointer); ok {
		receiver = pointer.Elem()
	}
	if named, ok := receiver.(*types.Named); ok {
		return named.Obj().Name()
	}
	return types.TypeString(receiver, func(*types.Package) string { return "" })
}

// key names a declared object by where it is declared, the same in a
// package and its test variant; "" for an object with no place.
func (index *Index) key(object types.Object) string {
	if object == nil || !object.Pos().IsValid() {
		return ""
	}
	position := index.fileSet.Position(object.Pos())
	return fmt.Sprintf("%s:%d:%d", position.Filename, position.Line, position.Column)
}

// inModule says a path is inside the repository: relative.
func (index *Index) inModule(path string) bool {
	return path != "" && path[0] != '/' && !(len(path) > 1 && path[1] == ':')
}

// Callers are the call sites of the function at a place, in path and
// line order; name is the function's name. ok is false when no function
// is named there.
func (calls *Calls) Callers(path string, line int, column int) ([]Call, string, bool) {
	return calls.lookup(calls.callers, path, line, column)
}

// Callees are the functions the function at a place calls, its closures'
// calls included, in path and line order of their declarations.
func (calls *Calls) Callees(path string, line int, column int) ([]Call, string, bool) {
	return calls.lookup(calls.callees, path, line, column)
}

func (calls *Calls) lookup(from map[string][]Call, path string, line int, column int) ([]Call, string, bool) {
	object, _, ok := calls.index.objectAt(path, line, column)
	if !ok {
		return nil, "", false
	}
	function, isFunction := object.(*types.Func)
	if !isFunction {
		return nil, "", false
	}
	if origin := function.Origin(); origin != nil {
		function = origin
	}
	return from[calls.index.key(function)], function.Name(), true
}

func sortCalls(list []Call) {
	sort.SliceStable(list, func(first int, second int) bool {
		a, b := list[first].Location, list[second].Location
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
}
