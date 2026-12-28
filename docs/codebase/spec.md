# Codebase — Living Spec

Status: **all phases done**.

## Goal
goreview becomes a tool for reading a repository first and reviewing a
change second. Its code can be browsed, searched and asked about. Logic
can be found by package, type, function or a mark the reader put on it.
The tool shows how functions connect, where code is used, and why it is
there, from its history and from an agent. A section can be asked to
improve, and the answer becomes a change request in Markdown that an
agent can carry out. Graphs show structure: calls, imports, types.
Mermaid diagrams render in Markdown files and in answers.

Go first: structure (outline, calls, usage, types) is for Go modules.
Other languages get the tree, text search, history, highlighting and
questions, as they do now.

## Non-goals
- Editing code or applying a change request. goreview writes the
  request; an agent or a person carries it out.
- Structure for languages other than Go. A later spec may add language
  servers.
- All of Mermaid. Flowcharts first; see open questions.
- A semantic or embedding index. Questions go to the agent, with the
  context goreview picks.
- Indexing past revisions. Structure is for the working tree, as
  navigation is now. At another revision it is off and says so.
- Sharing notes, marks or answers with a team. They stay in
  `.git/goreview/`. Change requests are files, so they can be shared.
- Removing review. Review stays as it is, as one mode of the app.

## Assumptions & constraints
- Builds on browse (`docs/browse/spec.md`): the tree, any file whole,
  history, blame, and `B` between review and browse.
- `navigate/` already loads the module with `go/packages`, and has
  definitions, references and package-level symbols. Phase 2 extends
  that index: it does not load a second one.
- Range notes (`review.RangeNote`) already keep the lines' text and are
  found again or marked lost. Repository notes and marks reuse that and
  add the symbol they sit in.
- `ask/` runs agents and builds prompts from a code unit and nearby
  docs. Phase 3 widens what goes into the prompt and keeps the answers.
- The graph widget and block Markdown are framework work. They go in
  pixframe with a spec of their own there, confirmed with that repo's
  phases, before goreview's phases 5 and 6 use them.
- Large modules: the call graph is built in the background on first
  need, and the view says "reading…" until it is ready. It is never
  built when goreview starts.
- No network beyond the agent and `gh`, as now.

## Affected areas
- `cmd/goreview/`: browse as the home, the left pane's new views
  (outline, marks, requests), the answer panel, the graph view.
- `navigate/`: outline per package and file, implementations, call
  graph, callers and callees.
- `review/`, `store/`: notes and marks on the repository, answers,
  change requests.
- `ask/`: context for questions about code, kinds of question, the
  change request prompt.
- `export/`: change requests as Markdown.
- pixframe's `graph/mermaid`: a flowchart subset parsed into a graph
  (moved there in v12: its document draws diagram blocks itself).
- pixframe: a `graph` widget (layout, pan, zoom, hover, click) and
  Markdown with blocks (a diagram between paragraphs).

## Phases

### Phase 1: the repository first, with notes and marks
- `goreview browse` keeps its current behaviour. A setting,
  `start: browse | review` (default `review`), says what plain
  `goreview` opens with no diff arguments. See open questions.
- Notes on any file browsed, not only in a review. They are written as
  range notes are (select lines, note) and kept in the store, found
  again by their text and their symbol after the code moves, or listed
  as lost.
- Marks: a short tag (`auth`, `hot path`, `todo`) on a range or on a
  symbol. A mark is a note with tags and an optional body.
- `M` (marks) puts the marks in the left pane in place of the tree,
  grouped by tag. A click goes to the code. A mark's lines show a
  coloured bar in the margin.
- The tree can be filtered to files holding a mark.
- Tests: a note written while browsing is stored and found again after
  lines are added above it; after its symbol moves to another file; a
  lost note; marks grouped by tag; the tree filter.

### Phase 2: outline, usage and calls
- `O` (outline) puts the module in the left pane: packages, then types
  with their methods, then functions, constants and variables. A click
  goes to the declaration. The outline of the file on show is one key
  away (`o`).
- For the symbol under the cursor, the context menu and keys give:
  - references (as now)
  - implementations: for an interface, the types that implement it;
    for a type, the interfaces it implements, within the module
  - callers and callees: from the call graph, interface and function
    value calls included
- Each opens as a list in the left pane, the same way history does.
  Escape returns to what was there.
- The command line's symbol search gains kinds (`type:`, `func:`,
  `pkg:`) and searches the outline.
- Tests: the outline of a sample module; implementations both ways;
  callers and callees through a direct call, a method, an interface
  and a function value; kinds in the search.

### Phase 3: asking about code, with answers kept
- Kinds of question on a symbol, a selection or a mark: explain, why is
  this here, how is it used, improve. A free question stays.
- The context sent grows: the unit, its callers and callees (signatures
  and a few lines each), the commits that last touched it (blame),
  their pull requests when `gh` finds them, nearby docs (as now), and
  the notes and marks on it.
- Answers are kept in the store, keyed by the unit's symbol and the
  hash of its text. When the code changes, the answer shows as stale
  and can be asked again. A symbol with a kept answer shows a dot in
  the outline.
- An answer can be saved as a note on the code it explains.
- The prompt asks for Mermaid flowcharts where a picture helps. Until
  phase 6 they show as code.
- Tests: the context built for each kind (fake agent); answers kept and
  reloaded; stale after an edit; saved as a note.

### Phase 4: change requests
- From a selection, symbol, mark or an "improve" answer, `R` drafts a
  change request: the intent typed by the reader, or drafted by the
  agent from the answer and edited by the reader.
- A request is a Markdown file in `.git/goreview/requests/` in the
  format under design notes. The setting `requests.directory` can point
  it into the repository instead, where an agent picks it up.
- `R` with nothing picked lists the requests in the left pane: open,
  done or dropped. A click shows one; its targets go to the code. A
  target whose text no longer matches is marked changed.
- A request can be copied whole or sent to an agent profile with
  `ask/`'s runner (the agent edits files; goreview does not).
- Tests: the Markdown written for one and several targets; reading it
  back; targets marked changed; sending to a fake shell agent.

### Phase 5: graphs
- Needs pixframe's `graph` widget, specified in pixframe's
  `docs/graph/spec.md` (layout, then the widget): nodes with labels,
  directed edges, layered layout left to right or top to bottom, pan,
  zoom, hover, click, and a node marked as the centre.
- `G` on a function opens its call graph: callers and callees to a
  depth (2 by default, `+` and `-` change it), the function at the
  centre. A click on a node goes to its code; a double click recentres.
- From the outline: the import graph of the module's packages, and the
  type graph of a package (embedding, implements).
- Large graphs are cut at a node count, with the cut nodes counted on
  the edge ("+12").
- Tests: graphs built from a sample module, cut at depth and size; the
  click to code. Layout is tested in pixframe.

### Phase 6: Markdown and Mermaid
- Needs pixframe's Markdown with blocks and its Mermaid parser,
  specified in pixframe's `docs/markdown/spec.md` (flowcharts in the
  graph, then Markdown as blocks).
- Markdown files in browse show rendered, with `m` switching between
  rendered and source. Links to other files of the repository open
  them.
- A `mermaid` code block in a flowchart subset (`graph` / `flowchart`,
  `TD` `LR` `BT` `RL`, node shapes, labelled edges, subgraphs as boxes)
  is parsed into the graph widget and drawn in place. A block it can't
  read shows as code, with the reason.
- Answers (phase 3) render the same way.
- Tests: the parser on each construct and on errors; a Markdown file
  with a diagram laid out as blocks.

## Built (phase 1)
- `display.start: review | browse` (default `review`): what plain
  `goreview` opens with no arguments. In the sample and the settings
  page's choices.
- `review.RangeNote` gains `Symbol` (the Go declaration the lines were
  in: `Name` or `Type.Method`) and `Revision` (the commit browsed, ""
  for the working tree). `Locate` looks for the lines' text near where
  they were, then anywhere in the file when they hold at least 12
  characters, spaces aside. `PlaceRangeNotesBy` then puts a note whose
  text is gone on its declaration, found by a `SymbolFinder`, marked
  `BySymbol`; the view says "(its lines changed; on Check)".
- `scope.GoSymbol` and `scope.FindGoSymbol`: the declaration around a
  line, and a declaration's lines by name, in the names navigation's
  symbols use.
- Marks are `#tags` in a note's text (`review.Tags`): a word starting
  `#` and a letter, so `#123` and `# Heading` are none; lowercase, each
  once. A note of tags alone (`MarkOnly`) is the reader's: left out of
  the Markdown export and of a review sent (`review.WithoutMarks`).
- While browsing, a file (not a commit's change) takes notes: `c` on a
  selection, the context menu's "Write note on selection…", and "Mark
  <declaration>…" on the unit right-clicked. They are kept in the
  repository's store (`app.notes`), not through the review, so a
  commit's change on show or a review without a store doesn't lose
  them; the review left for browsing places them again. A note written
  while browsing is never tied to a pull request.
- Files browsed and opened by navigation place the notes with the
  symbol finder, and again after any note changes.
- `M` (`cmd/goreview/marks.go`) puts the marks list in the left pane:
  each tag with its count, then its notes as `path:line  gist`, tags by
  name, the untagged notes last under "Notes". The gist is the note's
  first line without tags, else its declaration, else its first line of
  code; a lost note says so. A click on a note shows its file at the
  line; on a tag, the tree of the files holding it, every folder open,
  "Files marked #tag · Escape: all files" above it. `M` again or Escape
  goes back; the history and the marks take each other's place.
- Opening the list follows notes whose declaration moved to another
  file: by navigation's index, the one file holding the name, or the one
  in the note's folder when several do. The note's path and lines are
  saved there.
- Help, README.
- Tests: tags, mark-only, notes placed (where they were, moved far, by
  symbol, lost, short text not looked for anywhere); `GoSymbol`,
  `FindGoSymbol`; `Tree.OpenAll`; the view's text for a note on its
  declaration; marks out of the export; in the app: a note written while
  browsing, with its symbol; following lines added above, an edited
  body, a declaration gone; the marks list, a click to a note, a tag's
  files and back, M and the history; a lost note; a declaration moved to
  another file; marks out of the review.
- Differed from the plan:
  - Marks are `#tags` written in the note, not a field of their own:
    the note editor stays as it is, and a note can be marks and words.
  - The margin bar is the one notes already draw; marks have no colour
    of their own.
  - "Mark <declaration>…" is offered only while browsing a file, not in
    a review, where marks matter less and the menu stays as it was.
  - The tree filter lists the files that held the tag when the tree was
    read; a file made since shows after browsing again (as the tree
    does).

## Built (phase 2)
- `navigate.Index.Calls`: the module's call graph. SSA of the module's
  packages, as navigation loaded them (tests included), their imports
  created from type information; VTA over every function. Callers and
  callees are keyed by a function's declaration, so a package and its
  test variant are one; a closure's calls are its function's; a call
  through an interface is also a call of the interface's method.
  `Callers` gives call sites, `Callees` the declarations called, by
  name. Cancelled by context; a panic in SSA is an error, not a crash.
  On goreview itself: 1–1.7 s after the 2–5 s load. CHA was not needed.
- `navigate.Index.Implementations`: for an interface, the module's
  types implementing it (by value or pointer); for another type, the
  module's non-empty interfaces it implements; for a method, those
  types' or interfaces' method of its name. Generic types left out.
  `Index.Kind` says whether a name is a type, func or method.
- The context menu on a Go name adds "Find implementations" (type,
  method), "Find callers" and "Find callees" (func, method). They list
  in the references panel, titled "3 callers of X", "X calls 5
  functions". Calls are built in the background on first ask, once per
  index ("Working out the module's calls — they show when ready"); the
  question waits and is answered when they are.
- `O` puts the module's outline in the left pane: a heading per package
  folder with its name and count, folded (open when there is one);
  under it types, each followed by its methods, then functions,
  constants, variables, by name. A method of a type declared in another
  file of the package sits under it too; one whose type isn't found
  comes with the functions. `o` outlines the Go file on show, in line
  order. Tests and files outside the module are left out. A click goes
  to the declaration and the outline stays. `O`/`o` again or Escape
  returns to the tree; the outline, marks and history take each other's
  place. Off at another revision and before the index is ready.
- The command line: `type:`, `func:` (methods too), `method:`, `const:`,
  `var:` before a name list that kind alone (every one with no name, by
  name); `pkg:` lists packages by folder, and picking one opens the
  outline at it while browsing, else its first file.
- Help, README.
- Tests: calls (through an interface, a pointer method, an interface's
  method, direct, as a value, in a closure, from a call site, callees
  through an interface and of a closure, not a function, cancelled);
  implementations both ways and for methods; kinds; in the app: callers
  waiting for the graph, callees, nothing there, none implemented, no
  index yet; the module's outline folded and unfolded, a click to code,
  a file's outline, refusals; kinds in the command line.
- Differed from the plan:
  - Implementations, callers and callees list in the references panel,
    as references do, not in the left pane: they then work in a review
    as well as while browsing, and Escape and clicks work as they
    already do.
  - They are on the context menu only, no keys: the code view has no
    cursor to name a symbol by key.
  - `pkg:` lists packages rather than filtering symbols by package.

## Revised after use (phase 2)
- A click on a caller tints its call line: a jump with no name to mark
  (a call site, a note) tints the whole line in the jump colour at half
  strength, until the next click, as a name's mark is.
- The references panel (references, implementations, callers, callees,
  notes in other files) lists a heading per file, its path and count,
  and under it each place: line number, the caller or callee in the
  function colour, then the line's code highlighted by its language,
  the name asked about in the accent colour. A heading goes to the
  file's first place. Callees are in file and line order, so they group
  by file too.
- The panels open in a strip along the bottom of the window, under the
  file list and the code both, so the file list is as tall as the code.
  The note editor, search bar and reply row stay under the code, as they
  belong to it.
- The mouse shows the hand over a place in the references panel.

## Built (phase 3)
- Browsing a source file, the menu offers, on the unit at the line:
  Explain, Why is it here?, How is it used?, Improve, and Ask about it…;
  on a selection: Explain the selection, Ask about the selection…, and
  the mechanics as before. A note or mark's own menu adds Explain the
  code it is on and Ask about it…. The review's questions are not
  offered while browsing.
- The why, usage and improve questions are settings beside the other
  Explain questions (`ai.explain.why`, `usage`, `improve`).
- The prompt for code read (`ask.Context.Reading`) says the code is
  read, not reviewed, and asks for one small Mermaid flowchart where a
  picture helps. Its context: the unit's code, its callers (site and
  line of code, at most 15) and callees (name and declaration, at most
  20) from the call graph, built first when needed; the commits that
  last changed its lines (blame, at most 5, newest first, messages cut
  to 10 lines); the pull requests of the two newest, through
  `gh api repos/{owner}/{repo}/commits/<hash>/pulls`; documents as
  before; and notes on its lines.
- The history is read in the background as the question goes, so
  asking never waits on git or gh; it is kept for follow-ups.
- Answers are kept in `.git/goreview/answers.json` (`store.Answers`),
  keyed by path, symbol (Go `Name` or `Type.Method`, else the unit's
  name), kind and question; a question asked again replaces its answer.
  The text hash is of the unit's lines.
- Asking a kind again shows the kept answer at once, as the start of
  the conversation, so a follow-up goes on from it. A notice says who
  answered and when, or that the code has changed since and the answer
  may be stale. **Ask again** asks the first question anew and keeps
  the new answer.
- **Save answer as note** on code read saves a note on the unit's or
  selection's lines, anchored to its symbol as notes are.
- The outline shows a dot after a symbol with a kept answer.

Differed from the plan:
- Kinds are offered on the unit at the line, a selection, or a note's
  menu. Not yet from the outline or the marks list; their entries
  only go to the code, where the menu asks.
- Only the first answer of a conversation is kept; follow-ups are not.
- Callers and callees are sent as their sites and names, not with
  their signatures and lines; the agent reads the files.

## Revised after use (phase 3)
- The code line under the mouse is tinted, in review and browse, with a
  faint wash of the text colour over its background. Folds, notes and
  annotations are not.

## Built (phase 4)
- `requests/` writes a request as the format below and reads it back,
  edits by hand included; finds each target again (same, moved: the
  same lines elsewhere, or changed); lists a folder of them, newest
  first, reporting files that aren't requests; sets a status in place.
- The note editor writes a request: the first line is the title, lines
  starting `Keep:` and `Done when:` are the constraints and acceptance,
  the rest the intent. Saved as `<day>-<title words>.md`, never over
  another. The author is git's `user.name`; the revision the short hash
  browsed.
- Written from: `R` on a selection; the menu's *Change request on …* on
  a unit, a selection, or a note or mark; and the ask panel's **Draft
  change request**, which asks the agent, in the conversation, for a
  draft in that form, then opens it in the editor with the answer it
  came from in the context. The context also holds the callers, when
  the call graph is built, and the notes on the lines.
- `R` with no selection lists the requests in the left pane, by status,
  each request with its targets under it, moved or changed marked. A
  click on a request shows it in a panel along the bottom, as its file
  reads, with Copy, Send to agent, Done, Drop and Reopen; a click on a
  target goes to its code.
- Settings: `requests.directory` (from the repository's top, inside it;
  "" is `.git/goreview/requests`) and `requests.command`.

Differed from the plan:
- Sending: goreview's agent profiles are read-only by design (they may
  run on a stranger's code), so a request is not sent to them. **Send
  to agent** runs `requests.command`, the reader's own command, with
  the request on standard input in the repository's top folder, and
  shows what it says. None is set by default, and the repository's
  shared settings file can't set it, as with `ai.command`.
- Callers go in the context as their call sites, not with signatures.

## Revised after use (phase 4)
- The editor says what a change request holds while it is empty, not
  "Write a note": it has a second input with its own placeholder,
  swapped in for a request, since pixframe's editor sets its
  placeholder once.
- A click on a line marks it, with a stronger tint than the mouse's and
  a bar in the accent colour; it stays until another click, another
  file, or Escape. Shift+click selects the whole lines from the marked
  line to the one clicked, and the mark stays, so the next Shift+click
  selects from it again. In review and browse alike.

## Built (phase 5)
- pixframe's graph widget, phases 1 and 2 of its spec, committed there
  and pinned here.
- `navigate/graphs.go`:
  - The call graph keeps the module's functions and the links between
    them as it is built. `FunctionAround(path, line)` is the function
    declared around a line. `Around(function, depth, most)` takes a
    step each way in turn to the depth, at most `most` functions; what
    is left out is counted on the function it hangs from. A link
    through an interface or a function value says so.
  - `Imports()`: the module's packages and which import which, tests
    left out.
  - `TypeGraph(path)`: the types of a file's package; what embeds
    what (struct fields and interfaces), and what implements which of
    the module's interfaces, either way, with the other packages'
    types that take part. Empty interfaces and generic types left out.
- `codeview`: `G`, `I`, `T` while browsing call `OnGraph`.
  `FocusLine()` is the line a key is about: under the mouse, else the
  line last gone to, else the marked line, else the top line.
- `cmd/goreview/graphs.go`: the graph page, over the window like the
  activity.
  - `G`: the calls of the function at the focus line, depth 2, at most
    60 functions, coloured by package; other packages' functions say
    their package. Waits for the call graph as the callers list does.
  - `I`: the module's packages, the one on show at the centre.
  - `T`: the types of the package of the file on show, coloured by
    struct, interface and other; "embeds" solid, "implements" dashed.
  - Keys: `+` `-` depth (1 to 6), Backspace the centre before, `f`
    fit, `G` `I` `T` switch or close, Enter the picked node's code
    (Ctrl+click goes there at once, as it goes to a definition),
    Escape closes. The widget's own: drag, wheel, Ctrl+wheel, arrows.
- A right-click menu (pixframe's pop-up). On a node: go to the code,
  centre on it or a package's types, find callers and callees or
  implementations (in the references panel), the reading questions,
  ask about it, a change request on it, copy its place. The AI items
  and the request go to the code first, so they show beside it. On
  empty space: fit, zoom, depth, back, the other graphs.
- Help, the browse heading and the README say the keys.
- Tests: the graphs of a sample module, cut at depth and at a count;
  the function around a line; imports; embedding and implements; the
  focus line; the page: calls, recentring, depth, going to code,
  imports to types, waiting for the index.

Differed from the plan:
- A click picks a node and says where it is; Enter or Ctrl+click goes
  to its code. A
  click that went to the code would close the graph before a double
  click could centre it.
- The import and type graphs have keys of their own, `I` and `T`, as
  `G` does, rather than living in the outline: the outline is a list
  in the left pane, with no keys of its own. A double click on a
  package in the import graph shows its types.
- Cut nodes are counted on the node they hang from ("+12" in its
  corner), not on an edge.

## Revised after use (phase 5)
- The token under the mouse is tinted a shade more than its line: a
  name or number, a run of operator characters (":=", "//"), or any
  other character alone. In review and browse alike; Ctrl's link mark
  draws over it.

## Built (phase 6)
- pixframe's Markdown spec, both phases: flowcharts in the graph (shapes,
  directions, subgraphs as boxes), the Mermaid parser in
  `graph/mermaid`, and `markdown/document`, Markdown as blocks with
  diagrams drawn and links clickable.
- Browse: a Markdown file (`.md`, `.markdown`) shows as a document in
  the code view's place. `m` switches to its source and back, for every
  Markdown file until switched again. While the document shows, j/k,
  the arrows, Page Up/Down, Home and End scroll it, and the browse keys
  (back, panes, graphs, `m`) still work.
- Links: relative to the file they are in, `/` from the repository's
  top; `:42` and `#L42` name a line. One out of the repository, to the
  web or to a section of the page is said, not followed. A file opened
  by a link is in the history, so Backspace returns.
- Answers: the conversation is one Markdown document: questions strong
  and escaped, notices quoted, answers as written. Scrolled to its end,
  it follows the answer arriving; else the scroll stays. Links open from
  the repository's top.
- Tests: link targets; a Markdown file browsed, rendered, as source,
  its link followed and back; the conversation as Markdown; the answer
  tests on the document.

- Review: a Markdown file shows its diff; `m` shows the file after the
  change rendered, for every Markdown file until switched again. The
  review keys work while it shows. The notes export moves from `m` to
  `E`.

Differed from the plan:
- Rendered in a review too, at the user's wish; the plan had browse
  only.
- pixframe gained `Document.Style`, so the documents use goreview's
  colours, and a Mermaid fence not yet closed shows as code, so a
  diagram arriving doesn't show as broken (pixframe `1a1a829`).
- Links to the web aren't opened: goreview opens no browser.

## Design notes

### Home and modes
Browse becomes the main view, and review becomes what it is now: a
diff over it, reached with `B`. The window, code view, themes, search
and navigation stay shared. The left pane switches between tree,
history, marks, outline, usage lists and requests. Escape always goes
back to the tree.

### Anchors
A note, mark, answer or request target is stored with:
- the path and lines when written, and the revision
- the lines' text
- the enclosing symbol (`pkg.Type.Method`) when in Go, from `scope/`

It is found again by the text near the old lines first, then by the
text anywhere in the file, then by the symbol, wherever it now is. If
none of these match, it is lost and listed as such, never dropped.

### Call graph
Built from `navigate`'s packages through SSA, with the
`golang.org/x/tools/go/callgraph` VTA algorithm for interface and
function value calls (CHA as a fallback if VTA is too slow on large
modules; measured in phase 2). It is built once in the background and
rebuilt when a Go file on disk changes, as navigation reloads now.

### Answers
Stored per answer: kind, question, symbol, text hash, agent profile,
time, answer. They live in a store file beside the checks, not in the
checks document, so a large cache doesn't slow review.

### Change request format
~~~markdown
# Change request: <title>

Status: open
Written: 2026-12-27 by <git user>
Repository: <top-level folder name> @ <short hash>

## Intent
<what should change and why, in the reader's words>

## Targets
### `review/ranges.go` lines 25–40, `review.RangeNote`
Text hash: `<sha256 of the lines>`
```go
<the lines as they read>
```

## Constraints
- <what must not change: API, behaviour, files>

## Acceptance
- <how to tell it is done: tests, behaviour>

## Context
- Callers: `store.SetRangeNote`, …
- Notes and marks on the targets
- The answer it came from, if any
~~~
The text hash lets an agent check that the target is still as the
reader saw it.

### Graph layout
Layered: break cycles by reversing back edges, assign layers by longest
path, order nodes within layers by the barycentre of their neighbours
(a few sweeps), then place coordinates. Good enough for call graphs of
tens of nodes and for hand-written flowcharts. The widget takes nodes
and edges; goreview and the Mermaid parser only build them.

## Open questions
- Mermaid beyond flowcharts: `pie` / `xychart` drawn with pixframe's
  charts, later if asked for. Sequence diagrams are drawn (pixframe's
  `docs/sequence/spec.md`).
- Do change requests go in `.git/goreview/` by default, or in the
  repository where agents see them? Built: `.git/goreview/requests/`,
  with `requests.directory` to put them in the repository.
- Should answers ever leave `.git/goreview/`, for example committed as
  docs?

## Revision history
- v1 (2026-12-27): spec written. Go first.
- v2 (2026-12-27): phase 1 built.
- v3 (2026-12-27): phase 2 built.
- v4 (2026-12-27): on trying it: the call line tinted, the references
  list coloured and grouped by file, panels across the bottom, the hand
  over its places.
- v5 (2026-12-27): phase 3 built.
- v6 (2026-12-27): the line under the mouse tinted.
- v7 (2026-12-27): phase 4 built; sending runs the reader's own
  command, as goreview's agents only read.
- v8 (2026-12-27): the request's own placeholder; a click marks a line,
  Shift+click selects lines from it.
- v9 (2026-12-27): phase 4 committed; the graph widget's spec written in
  pixframe, for phase 5.
- v10 (2026-12-27): phase 5 built: call, import and type graphs.
- v11 (2026-12-27): Ctrl+click on a node goes to its code; a
  right-click menu on the graph; the token under the mouse tinted.
- v12 (2026-12-27): phase 6 points at pixframe's Markdown spec; the
  Mermaid parser goes there.
- v13 (2026-12-27): phase 6 built: Markdown rendered in browse and in
  answers, flowcharts drawn, links followed.
- v14 (2026-12-27): all phases confirmed.
- v15 (2026-12-27): `display.start` defaults to `browse`, settling the
  first open question; `goreview HEAD` reviews the uncommitted changes.
- v16 (2026-12-28): pixframe pinned with sequence diagrams, Shift+wheel
  sideways, and a zoomed diagram moving the text.
- v17 (2026-12-28): the keys question dropped: every phase is built,
  `m`'s clash with the notes export settled by moving the export to
  `E`.
