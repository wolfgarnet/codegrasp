# codegrasp

The command is `grasp`. Desktop tool for reviewing git diffs. Shows changed files whole, folds the
rest, and lets the reviewer check changes off. Go, ebiten, and a fork of
ebitenui.

## Commands

```bash
GOWORK=off go build -o grasp ./cmd/grasp
GOWORK=off go test ./...
GOWORK=off go vet ./...
./grasp -C <repo> [git diff arguments]
```

Use `GOWORK=off`: a local `go.work` may point at a sibling `../ebitenui`.

## Layout

```
cmd/grasp/  the app: window, file list, panels, wiring
codeview/      the review over pixframe's code view: checks, groups, notes and
               threads, header, footer, keys, context menu
diff/          runs git diff; pixframe's diff reads it and has its types
review/        changes, checks and notes per file
scope/         what stays visible around a change: file types and settings over
               pixframe's syntax/units
session/       loads a review; commit ranges
migrate/       moves what the old name, goreview, kept to the new places
store/         checks and notes in .git/grasp/
config/        YAML settings, user and repository
export/        notes as Markdown
navigate/      Go definitions and references (go/packages)
ask/           AI agent profiles, runner and prompts
groups/        changes grouped by what they do: prompt, answer, folders
activity/      what a team did: commits per person and period, for charts
github/        pull requests through gh: read, fetch, worktree
browse/        a repository's files at a revision, to read; pixframe's
               code/browser shows them as a tree
requests/      change requests: Markdown for an agent, targets by text hash
themes/        grasp's colours on top of pixframe/look; the built-in themes
sample.go      embeds grasp.sample.yaml for the settings' comments
docs/          living specs
```

## Dependencies

- The window framework is pixframe (`github.com/wolfgarnet/pixframe`), a
  repository of its own, checked out beside this one. Its `GUIDE.md` and
  `CLAUDE.md` say how to build on it and change it; framework specs live
  there.
- To bump pixframe: push it, then
  `GOWORK=off go get github.com/wolfgarnet/pixframe@<commit>`. To try a
  change before it is pushed, point a local `go.work` at `../pixframe`;
  never commit it. Commands here keep `GOWORK=off`, so what is committed
  builds against what is pinned.
- ebitenui is a fork, pinned by commit with a `replace` in `go.mod`. It
  must match pixframe's `replace`.
- To bump it: push the fork, run
  `GOWORK=off go mod download -json github.com/wolfgarnet/ebitenui@<commit>`,
  and put its `Version` in the `replace` line.

## Viewing and browsing code

- pixframe's code component (`code`, `syntax`, `syntax/units`) is the
  authority on viewing and browsing code. What both reading and reviewing
  need belongs there, never here: drawing code, scrolling, selection, search,
  folds, diff colours, side by side, names under the mouse, margins, the
  file tree.
- Only what is about reviewing is written here, on top of it: checks, groups,
  range notes, threads, the header and footer, the review's keys.
- Something missing in the component is added in pixframe, not worked around
  here.
- `codeview.CodeView` is that layer: it has a `code.View` and gives it what
  to show. A line there is told by its side and number, here by its place in
  the diff: `sideOf` and `indexOf` go between them.

## Conventions

- Standard Go naming. Short lowercase file names.
- Use real words for names. No single letters.
- Receiver names are one word, not one letter.
- Repeat the type on every parameter: `f(a string, b string)`.
- Wrap errors with `fmt.Errorf("context: %w", err)`. Never format an error
  with `%v` or `%s`.
- Comments say why, briefly.
- The project stands alone. Do not name other projects in code or docs.

## Settings

- `grasp.sample.yaml` lists every setting with its default and a short
  comment. Update it whenever a setting is added, removed, renamed or its
  default changes. `config/sample_test.go` fails when it falls behind.

## Testing

- Use testify: `assert`, and `require` when a test cannot go on.
- Prefer table-driven tests with `t.Run`.
- Git tests use a throwaway repository in `t.TempDir()`.
- Never call a real AI agent in a test. Use a fake shell agent.

## UI

- Never launch the window or touch the clipboard. The user checks visuals.
- ebitenui gotchas:
  - A hidden widget still takes space in a grid. Add and remove rows instead.
  - A `List` asks for the height of every entry. Wrap it in
    `widgets.FixedHeight`.
  - A typed character arrives a tick after its key press. Open text inputs
    on key release, or the key's letter lands in the input.
  - Ebiten keys are physical positions. Match characters like `/` and `<`
    with `typed`, so other keyboard layouts work.

## Git

- The main branch is `master`.
- Commit only when the user asks. Push only when asked.
- One-line summary, short body.

## Living specs

- Large work gets a spec in `docs/<topic>/spec.md`: goal, non-goals, phases,
  design notes, open questions, revision history.
- Small work gets no spec and one commit.
- Confirm each phase before starting it.
- After a phase: update the spec, report, and wait for the user to confirm.
  Then commit. One phase is one commit.
- Reports use short labelled bullets: what changed, what differed from the
  plan, what to verify.
