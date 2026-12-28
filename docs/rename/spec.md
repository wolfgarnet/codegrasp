# Rename: codegrasp, run as grasp

Status: **phase 2 done**. Both phases done; what is left is yours (see After). Phases wait for
confirmation.

## Goal
The tool is no longer mainly a review tool: it opens on browse, renders
docs and diagrams, asks agents, groups changes, charts a team's
activity and reads pull requests. "goreview" says review, and Go; the
new name says understanding code, in any repository.

- **Project, repository and module:** codegrasp,
  `github.com/wolfgarnet/codegrasp`. Unique, so it can be found.
- **Command:** `grasp`. Short to type, and a verb: `grasp -C repo`,
  `grasp browse`, `grasp pr 42`.
- Checks, notes, answers, requests and settings made under the old name
  carry over without a step from the user.

## Non-goals
- New features, or changing what any key, setting or command does.
- Rewriting history: commits, and the specs' revision histories, keep
  the old name where it was true.
- A `goreview` command kept as an alias. One name to keep straight.

## Phases

### Phase 1: the name in code and docs
- Module path `github.com/wolfgarnet/codegrasp`, every import with it.
- `cmd/goreview` becomes `cmd/grasp`; the binary `grasp`, in the
  Makefile, `.gitignore` and the build commands in CLAUDE.md.
- The root package `goreview` (sample.go) becomes `codegrasp`;
  `goreview.sample.yaml` becomes `grasp.sample.yaml`.
- What the user sees: window titles ("grasp browse …"), "Quit grasp",
  notices and errors naming a command ("run grasp browse", "grasp pr"),
  the help and the command line's usage.
- Comments naming the tool.
- README, CLAUDE.md, and the living specs' current text: the tool is
  codegrasp, the command grasp. Revision histories stay as written.
- Data and settings stay where they are in this phase, and the text
  still names them there (`.git/goreview/`), since it is still true.
- Tests: all pass under the new module path; a test that the help and
  the usage name `grasp` and not `goreview`; `config/sample_test.go`
  on the renamed sample.
- Builds from the old checkout path: the module path, not the folder,
  is what Go reads. The checkout can move later (see After).
- **Built:**
  - Done by a script that renamed the word everywhere except the data
    places: `.git/goreview/`, `.goreview.yaml`, `~/.config/goreview/`,
    the folder names in `filepath.Join`, and the pull requests' refs
    `refs/goreview/pr/<n>/`.
  - The refs weren't in the plan's list: they are data too, kept with
    a review, so they move in phase 2.
  - README, CLAUDE.md and the Makefile name the project codegrasp and
    the command grasp; the clone URL is the new repository's.
  - The usage is a constant, so a test reads it. `name_test.go` checks
    that the usage and the help say grasp, and that the help names
    goreview only in data places.
  - The specs' text is renamed, revision histories and this spec left
    as written.
  - The README's opening still calls the tool one for reviewing code
    changes. Saying what it is now is a change of wording, not of
    name, so it is left for a separate edit.

### Phase 2: data and settings move
- New places:
  - `.git/grasp/`: checks, notes, answers, requests, recent, the
    private settings, the locks and the pull requests' worktrees.
  - `~/.config/grasp/`: the user's settings.
  - `.grasp.yaml` / `.grasp.yml`: the repository's.
  - `refs/grasp/pr/<n>/`: the pull requests' refs.
- `migrate.Run(directory, userConfig)` runs first thing at start,
  before the settings are read, and moves:
  - the refs under `refs/goreview/`, in one `git update-ref --stdin`
    transaction, all or none. Moved, not fetched again:
    `refs/goreview/pr/<n>/seen` holds what was seen of a pull request,
    which fetching can't bring back.
  - `.git/goreview/` with no `.git/grasp/`, by one rename in the same
    folder: all or nothing.
  - `~/.config/goreview/` with no `~/.config/grasp/`, the same way.
- The pull requests' worktrees are repaired on every start, not only
  the one that moved: each worktree git still lists under the old
  folder is repaired at its place under the new, one at a time. One
  that can't be is said, and the start goes on, as the checks moved
  fine. A start stopped before the repair is repaired by the next.
- What it did goes to stderr and to the window's notice. Both an old
  and a new place there: the new is used, and the notice says to
  delete the old, every start until it is gone.
- A failed move stops the start, saying nothing was lost: opening with
  the checks not where they are read would look like they were gone.
  Outside a repository there is nothing to move, and nothing is said.
- No lock: the locks are files inside the folder that moves. Each step
  is safe to run twice instead: a window that loses the race to rename
  finds the new folder there and the old gone, and a ref transaction
  that fails because the refs have gone is taken as done.
- A repository's `.goreview.yaml` is committed, so it isn't moved: it
  is read while there is no `.grasp.yaml`, and the settings page adds
  "· rename it .grasp.yml" to its line (`Layer.Renamed`). An old
  `.yaml` and `.yml` together are an error, as under the new name.
- The README, the sample's header, CLAUDE.md and the specs' current
  text name the new places, and say the old ones are carried over.
- Not done: a goreview window still open while grasp moves the folder
  writes a new `.git/goreview/` at its next save. The old binary can't
  be changed, and the notice then says the old folder is left alone.
- Tests, in throwaway repositories and folders: each place moved with
  its files and refs, the worktree working after; old and new
  together; a move that fails; two runs at once; a folder under `pr/`
  that isn't a worktree, and one that can't be repaired; a repair on a
  later start; no repository; the repository's old file, alone, with
  the new, and as two that clash.

## After the phases (yours, not code)
1. Rename the repository on GitHub: Settings → General → Repository
   name → `codegrasp`. GitHub redirects the old URLs.
2. `git remote set-url origin git@github.com:wolfgarnet/codegrasp.git`.
3. Move the checkout to `../codegrasp`, and the `go.work` used for
   trying pixframe changes, if any.
4. Copy this project's Claude memory to the new folder's place, so it
   carries over. (Done: the memory is there.)
5. Install the new binary; remove the old `goreview` from the PATH.

## Design notes
- Folders follow the command, not the project: `grasp` is what is typed
  and what the user sees in titles, so `.git/grasp/` and
  `~/.config/grasp/` match it, and are shorter.
- Moving rather than copying: a copy leaves two sets of checks that
  drift apart. A rename in one folder is atomic; across devices it
  can't happen there, since both sit in the same `.git` or `.config`.
- The old places are read only to move them: after phase 2 nothing
  writes there.
- pixframe's GUIDE.md names goreview in its migration notes, against
  its own rule. Out of this spec; worth a line there separately.

## Open questions
None.

## Settled questions
- Folders are named for the command: `.git/grasp/`, `~/.config/grasp/`.
- The carry-over stays: it costs a few stats and a git call at start.
- The window title says "grasp", as on the command line.

## Revision history
- v1 (2026-12-28): spec written. Name chosen: codegrasp, the command
  grasp.
- v2 (2026-12-28): phase 1 built. The pull requests' refs added to
  phase 2.
- v3 (2026-12-28): phase 2 built. The refs moved, not fetched again;
  the worktrees repaired; no lock, each step safe to run twice.
- v4 (2026-12-28): after review: worktrees repaired one at a time on
  every start, warned about rather than stopping it; two old
  repository files an error; the "left alone" notice says what to
  delete; nothing said outside a repository. Phase 2 rewritten as
  built; the questions settled.
