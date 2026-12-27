package navigate

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// names are the functions' names, in order.
func names(functions []Function) []string {
	var found []string
	for _, function := range functions {
		found = append(found, function.Name)
	}
	return found
}

// linkNames are a call graph's links as "from>to", by name.
func linkNames(graph CallGraph) []string {
	byKey := map[string]string{}
	for _, function := range graph.Functions {
		byKey[function.Key] = function.Name
	}
	var found []string
	for _, link := range graph.Links {
		found = append(found, byKey[link.From]+">"+byKey[link.To])
	}
	slices.Sort(found)
	return found
}

func TestCallGraphAround(t *testing.T) {
	index := loadCalls(t)
	calls, err := index.Calls(context.Background())
	require.NoError(t, err)
	line, _ := callsAt(t, "shape/shape.go", "sum += each")
	total, ok := calls.FunctionAround("shape/shape.go", line)
	require.True(t, ok)
	assert.Equal(t, "Total", total.Name)

	tests := []struct {
		name      string
		depth     int
		most      int
		functions []string
		links     []string
		cut       map[string]int
	}{
		{"a step", 1, 50, []string{"Total", "main", "Circle.Area", "Square.Area"},
			[]string{"Total>Circle.Area", "Total>Square.Area", "main>Total"}, map[string]int{}},
		{"too many", 1, 2, []string{"Total", "main"}, []string{"main>Total"}, map[string]int{"Total": 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := calls.Around(total, test.depth, test.most)
			assert.Equal(t, total.Key, graph.Centre)
			assert.Equal(t, test.functions, names(graph.Functions))
			assert.Equal(t, test.links, linkNames(graph))
			cut := map[string]int{}
			for from, count := range graph.Cut {
				function, _ := calls.Function(from)
				cut[function.Name] = count
			}
			assert.Equal(t, test.cut, cut)
		})
	}

	line, _ = callsAt(t, "main.go", "func main")
	main, ok := calls.FunctionAround("main.go", line)
	require.True(t, ok)
	deep := calls.Around(main, 2, 50)
	assert.Contains(t, names(deep.Functions), "Square.Area", "two steps reach the areas")
	assert.Contains(t, linkNames(deep), "apply>helper", "a function value called")
	for _, link := range deep.Links {
		from, _ := calls.Function(link.From)
		to, _ := calls.Function(link.To)
		if from.Name == "Total" {
			assert.True(t, link.Interface, "through Shape: %s", to.Name)
		}
	}
	_, ok = calls.FunctionAround("shape/shape.go", 3)
	assert.False(t, ok, "not in a function")
	line, _ = callsAt(t, "shape/shape.go", "func (square Square)")
	area, ok := calls.FunctionAround("shape/shape.go", line)
	require.True(t, ok)
	assert.Equal(t, "Square.Area", area.Name)
	alone := calls.Around(Function{Key: "nowhere", Name: "lonely"}, 2, 50)
	assert.Equal(t, []string{"lonely"}, names(alone.Functions), "a function on its own")
}

func TestImportsAndTypes(t *testing.T) {
	index := loadCalls(t)
	imports := index.Imports()
	var paths []string
	for _, pkg := range imports.Packages {
		paths = append(paths, pkg.Path+" "+pkg.Folder)
	}
	assert.Equal(t, []string{"example.com/c .", "example.com/c/shape shape"}, paths)
	assert.Equal(t, []Import{{From: "example.com/c", To: "example.com/c/shape"}}, imports.Imports)

	types, ok := index.TypeGraph("shape/shape.go")
	require.True(t, ok)
	byKey := map[string]TypeNode{}
	var shown []string
	for _, node := range types.Types {
		byKey[node.Key] = node
		shown = append(shown, node.Name+" "+node.Kind)
	}
	assert.ElementsMatch(t, []string{"Shape interface", "Square struct", "Circle struct", "Unused struct"}, shown)
	var links []string
	for _, link := range types.Links {
		links = append(links, byKey[link.From].Name+">"+byKey[link.To].Name)
	}
	assert.ElementsMatch(t, []string{"Square>Shape", "Circle>Shape"}, links, "Circle by its pointer")
	_, ok = index.TypeGraph("nowhere.go")
	assert.False(t, ok)
}

func TestTypesEmbedded(t *testing.T) {
	root := writeModule(t, map[string]string{
		"go.mod":         "module example.com/e\n\ngo 1.22\n",
		"base/base.go":   "package base\n\ntype Base struct{}\n\nfunc (base *Base) Name() string { return \"\" }\n",
		"thing/thing.go": "package thing\n\nimport \"example.com/e/base\"\n\ntype Named interface{ Name() string }\n\ntype Thing struct {\n\t*base.Base\n}\n\ntype Both interface {\n\tNamed\n\tSize() int\n}\n",
	})
	index, err := Load(context.Background(), root, root, nil)
	require.NoError(t, err)
	types, ok := index.TypeGraph("thing/thing.go")
	require.True(t, ok)
	byKey := map[string]TypeNode{}
	for _, node := range types.Types {
		byKey[node.Key] = node
	}
	var links []string
	for _, link := range types.Links {
		kind := ">"
		if link.Embeds {
			kind = " embeds "
		}
		links = append(links, byKey[link.From].Name+kind+byKey[link.To].Name)
	}
	assert.ElementsMatch(t, []string{"Thing embeds Base", "Both embeds Named", "Thing>Named", "Base>Named"}, links)
	for _, node := range types.Types {
		assert.Equal(t, node.Name == "Base", node.Outside, node.Name)
	}
}
