package navigate

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var callsModule = map[string]string{
	"go.mod": "module example.com/c\n\ngo 1.22\n",
	"shape/shape.go": `package shape

type Shape interface {
	Area() int
}

type Square struct{ Side int }

func (square Square) Area() int { return square.Side * square.Side }

type Circle struct{ Radius int }

func (circle *Circle) Area() int { return 3 * circle.Radius * circle.Radius }

type Unused struct{}

func Total(shapes []Shape) int {
	sum := 0
	for _, each := range shapes {
		sum += each.Area()
	}
	return sum
}
`,
	"main.go": `package main

import "example.com/c/shape"

func helper() int { return 1 }

func apply(function func() int) int {
	return function()
}

func main() {
	println(shape.Total([]shape.Shape{shape.Square{Side: 2}, &shape.Circle{Radius: 1}}))
	println(apply(helper))
	func() {
		println(helper())
	}()
}
`,
}

// callsAt is the line and column of marker in a file of callsModule.
func callsAt(t *testing.T, path string, marker string) (int, int) {
	t.Helper()
	for index, line := range strings.Split(callsModule[path], "\n") {
		if column := strings.Index(line, marker); column >= 0 {
			return index + 1, column
		}
	}
	t.Fatalf("%q not in %s", marker, path)
	return 0, 0
}

func loadCalls(t *testing.T) *Index {
	t.Helper()
	root := writeModule(t, callsModule)
	index, err := Load(context.Background(), root, root, nil)
	require.NoError(t, err)
	return index
}

// callLines are calls as "function path:line".
func callLines(calls []Call) []string {
	var lines []string
	for _, call := range calls {
		lines = append(lines, call.Function+" "+call.Path+":"+itoa(call.Line))
	}
	return lines
}

func itoa(number int) string { return strconv.Itoa(number) }

func TestCalls(t *testing.T) {
	index := loadCalls(t)
	calls, err := index.Calls(context.Background())
	require.NoError(t, err)
	totalLine, _ := callsAt(t, "shape/shape.go", "each.Area()")
	applyLine, _ := callsAt(t, "main.go", "return function()")
	mainApply, _ := callsAt(t, "main.go", "apply(helper)")
	closure, _ := callsAt(t, "main.go", "println(helper())")

	tests := []struct {
		name    string
		path    string
		marker  string
		shift   int
		callees bool
		want    []string
	}{
		{name: "a method through an interface", path: "shape/shape.go", marker: "Area() int { return square", want: []string{"Total shape/shape.go:" + itoa(totalLine)}},
		{name: "a pointer method through an interface", path: "shape/shape.go", marker: "Area() int { return 3", want: []string{"Total shape/shape.go:" + itoa(totalLine)}},
		{name: "an interface's method", path: "shape/shape.go", marker: "Area() int\n", want: []string{"Total shape/shape.go:" + itoa(totalLine)}},
		{
			name: "direct, as a value, and in a closure", path: "main.go", marker: "helper() int",
			want: []string{"apply main.go:" + itoa(applyLine), "main main.go:" + itoa(closure)},
		},
		{name: "from a call site", path: "main.go", marker: "apply(helper)", want: []string{"main main.go:" + itoa(mainApply)}},
		{
			name: "callees, in order, a closure's included", path: "main.go", marker: "main()", callees: true,
			want: []string{"helper main.go:5", "apply main.go:7", "shape.Total shape/shape.go:17"},
		},
		{
			name: "callees through an interface", path: "shape/shape.go", marker: "Total(", callees: true,
			want: []string{"Square.Area shape/shape.go:9", "Circle.Area shape/shape.go:13"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			line, column := callsAt(t, test.path, strings.TrimSuffix(test.marker, "\n"))
			if test.marker == "Area() int\n" {
				line, column = 4, 1 // the interface's method
			}
			var found []Call
			var ok bool
			if test.callees {
				found, _, ok = calls.Callees(test.path, line, column+test.shift)
			} else {
				found, _, ok = calls.Callers(test.path, line, column+test.shift)
			}
			require.True(t, ok)
			assert.Equal(t, test.want, callLines(found))
		})
	}
	t.Run("not a function", func(t *testing.T) {
		line, column := callsAt(t, "shape/shape.go", "Side int")
		_, _, ok := calls.Callers("shape/shape.go", line, column)
		assert.False(t, ok)
	})
}

func TestCallsStopWhenCancelled(t *testing.T) {
	index := loadCalls(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := index.Calls(ctx)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestImplementations(t *testing.T) {
	index := loadCalls(t)
	tests := []struct {
		name   string
		marker string
		line   int
		column int
		want   []string
	}{
		{name: "an interface: its types", marker: "Shape interface", want: []string{"shape/shape.go:7", "shape/shape.go:11"}},
		{name: "a type: its interfaces", marker: "Square struct", want: []string{"shape/shape.go:3"}},
		{name: "a pointer receiver's type", marker: "Circle struct", want: []string{"shape/shape.go:3"}},
		{name: "a type of no interface", marker: "Unused struct", want: nil},
		{name: "an interface's method: theirs", line: 4, column: 1, want: []string{"shape/shape.go:9", "shape/shape.go:13"}},
		{name: "a method: the interfaces'", marker: "Area() int { return square", want: []string{"shape/shape.go:4"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			line, column := test.line, test.column
			if test.marker != "" {
				line, column = callsAt(t, "shape/shape.go", test.marker)
			}
			found, _, ok := index.Implementations("shape/shape.go", line, column)
			require.True(t, ok)
			var lines []string
			for _, reference := range found {
				lines = append(lines, reference.Path+":"+itoa(reference.Line))
			}
			assert.Equal(t, test.want, lines)
		})
	}
	t.Run("not a type", func(t *testing.T) {
		line, column := callsAt(t, "shape/shape.go", "sum := 0")
		_, _, ok := index.Implementations("shape/shape.go", line, column)
		assert.False(t, ok)
	})
}

func TestKind(t *testing.T) {
	index := loadCalls(t)
	tests := []struct {
		path   string
		marker string
		want   string
	}{
		{path: "shape/shape.go", marker: "Shape interface", want: "type"},
		{path: "shape/shape.go", marker: "Area() int { return square", want: "method"},
		{path: "shape/shape.go", marker: "Total(", want: "func"},
		{path: "main.go", marker: "helper())", want: "func"},
		{path: "shape/shape.go", marker: "sum := 0", want: ""},
	}
	for _, test := range tests {
		t.Run(test.marker, func(t *testing.T) {
			line, column := callsAt(t, test.path, test.marker)
			assert.Equal(t, test.want, index.Kind(test.path, line, column))
		})
	}
}
