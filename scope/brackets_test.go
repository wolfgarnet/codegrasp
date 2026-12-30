package scope

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// component is a small TSX file; each line's index is in its comment.
var component = []string{
	" import { useState } from \"react\";", // 0
	" ",                                    // 1
	" /** Shows a count. */",               // 2
	" export function Counter({ start }: Props) {",  // 3
	"   const [count, setCount] = useState(start);", // 4
	" ",                                // 5
	"   const increase = () => {",      // 6
	"     setCount(count + 1);",        // 7
	"   };",                            // 8
	" ",                                // 9
	"   return (",                      // 10
	"     <button onClick={increase}>", // 11
	"       Don't stop: {count}",       // 12
	"     </button>",                   // 13
	"   );",                            // 14
	" }",                               // 15
	" ",                                // 16
	" export type Props = {",           // 17
	"   start: number;",                // 18
	" };",                              // 19
}

func TestBracketUnits(t *testing.T) {
	replace := func(index int, line string) []string {
		lines := append([]string{}, component...)
		lines[index] = line
		return lines
	}
	shown := func(lines ...int) string {
		var texts []string
		for _, line := range lines {
			texts = append(texts, strings.TrimSpace(component[line]))
		}
		return strings.Join(texts, "|")
	}
	tsx := map[string]Kind{"*.tsx": "typescript"}
	testCases := []struct {
		name     string
		lines    []string
		settings Settings
		want     string
	}{
		{
			name:     "the whole component when it fits",
			lines:    replace(7, "+    setCount(count + 2);"),
			settings: with(func(settings *Settings) { settings.FileTypes = tsx }),
			want:     shown(2, 3, 4, 5, 6) + "|setCount(count + 2);|" + shown(8, 9, 10, 11, 12, 13, 14, 15),
		},
		{
			name:  "the handler under the component's line when the component is too long",
			lines: replace(7, "+    setCount(count + 2);"),
			settings: with(func(settings *Settings) {
				settings.FileTypes = tsx
				settings.BracketsMaxLines = 5
			}),
			want: shown(3, 6) + "|setCount(count + 2);|" + shown(8),
		},
		{
			name:     "a type on its own",
			lines:    replace(18, "+  start: string;"),
			settings: with(func(settings *Settings) { settings.FileTypes = tsx }),
			want:     shown(17) + "|start: string;|" + shown(19),
		},
		{
			name:     "an import alone",
			lines:    replace(0, "+import { useState, useMemo } from \"react\";"),
			settings: with(func(settings *Settings) { settings.FileTypes = tsx }),
			want:     "import { useState, useMemo } from \"react\";",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, visible(t, fileOf("Counter.tsx", testCase.lines...), testCase.settings))
		})
	}
}

func TestBracketUnitsFallBack(t *testing.T) {
	// Brackets that don't balance: indentation finds the block instead.
	lines := []string{" function f() {", "   if (x) {", "+    y(;", "   }", " }"}
	settings := with(func(settings *Settings) { settings.FileTypes = map[string]Kind{"*.ts": "typescript"} })
	assert.Equal(t, "if (x) {|y(;|}", visible(t, fileOf("a.ts", lines...), settings))
}

// page is a component whose markup is longer than its statements.
var page = []string{
	" export function Page() {",          // 0
	"   const [open] = useState(false);", // 1
	"   return (",                        // 2
	"     <Layout>",                      // 3
	"       <Header title=\"x\" />",      // 4
	"       <section>",                   // 5
	"         <h1>Title</h1>",            // 6
	"         <p>Text</p>",               // 7
	"       </section>",                  // 8
	"       <Footer />",                  // 9
	"     </Layout>",                     // 10
	"   );",                              // 11
	" }",                                 // 12
}

func TestElementUnits(t *testing.T) {
	lines := append([]string{}, page...)
	lines[7] = "+        <p>More text</p>"
	settings := with(func(settings *Settings) {
		settings.FileTypes = map[string]Kind{"*.tsx": "typescript"}
		settings.BracketsMaxLines = 6
	})
	// The return and the layout are too long: the section shows whole,
	// under the lines of what holds it.
	assert.Equal(t, "export function Page() {|return (|<Layout>|<section>|<h1>Title</h1>|<p>More text</p>|</section>",
		visible(t, fileOf("Page.tsx", lines...), settings))
}
