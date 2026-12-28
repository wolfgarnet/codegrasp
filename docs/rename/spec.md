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
    private settings and the lock.
  - `~/.config/grasp/`: the user's settings.
  - `.grasp.yaml` / `.grasp.yml`: the repository's.
- Carried over on start:
  - `.git/goreview/` with no `.git/grasp/` is renamed to it: one
    rename in the same folder, so all or nothing, under the lock. A
    notice says so once.
  - `~/.config/goreview/` with no `~/.config/grasp/` is renamed too.
  - `.goreview.yaml` is committed in other repositories, so it isn't
    moved: it is read when there is no `.grasp.yaml`, and the settings
    page says to rename it.
  - Both old and new there: the new is used, and a notice says the old
    is left alone.
- Every text naming the old places names the new.
- The refs `refs/goreview/pr/<n>/` become `refs/grasp/pr/<n>/`: a
  pull request fetched before is fetched again under the new refs, and
  `pr -prune` removes the old ones too.
- **Built:**
  - `migrate.Run(directory, userConfig)` runs first thing at start,
    before the settings are read. Its notices go to stderr and, once,
    to the window. An error stops the start, saying nothing was lost:
    reading an empty set where the checks failed to move would look
    like they were gone.
  - The refs are moved, not fetched again: `refs/goreview/pr/<n>/seen`
    holds what was seen of a pull request, which fetching can't bring
    back. One `git update-ref --stdin` transaction moves them all or
    none.
  - The pull requests' worktrees in `.git/grasp/pr/<n>` are repaired
    with `git worktree repair` after the move: git keeps each
    worktree's path, and loses a moved one until told.
  - No lock: the locks are files inside the folder that moves. Each
    step is safe to run twice instead: a window that loses the race to
    rename finds the new folder there and the old gone, and a ref
    transaction that fails because the refs have gone is taken as
    done. A test runs two at once.
  - `Layer.Renamed` marks a repository file read under its old name;
    the settings page adds "· rename it .grasp.yml" to its line.
  - The README, the sample's header and CLAUDE.md say the new places,
    and that the old ones are carried over.
- `grasp.sample.yaml`'s header and the README's settings section say
  the new places and that the old ones are carried over.
- Tests, in throwaway repositories and folders:
  - each old place moved, with its files intact;
  - an old and a new together, the new used and the old untouched;
  - a rename that fails (a file in the way) leaves both as they were
    and says why;
  - a repository's `.goreview.yaml` read, and `.grasp.yaml` winning
    over it;
  - a second window starting at once: the lock makes one move it, the
    other read what was moved.

## After the phases (yours, not code)
1. Rename the repository on GitHub: Settings → General → Repository
   name → `codegrasp`. GitHub redirects the old URLs.
2. `git remote set-url origin git@github.com:wolfgarnet/codegrasp.git`.
3. Move the checkout to `../codegrasp`, and the `go.work` used for
   trying pixframe changes, if any.
4. I copy this project's Claude memory to the new folder's place, so it
   carries over.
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
- Folders named for the command (`.git/grasp/`, proposed) or the
  project (`.git/codegrasp/`)? Proposed: the command, as above.
- Should phase 2's carry-over ever be removed, say after a few
  releases? Proposed: keep it; it costs a stat or two at start.
- The window title: "grasp" as typed, or "codegrasp"? Proposed:
  "grasp", matching the command line.

## Revision history
- v1 (2026-12-28): spec written. Name chosen: codegrasp, the command
  grasp.
- v2 (2026-12-28): phase 1 built. The pull requests' refs added to
  phase 2.
- v3 (2026-12-28): phase 2 built. The refs moved, not fetched again;
  the worktrees repaired; no lock, each step safe to run twice.
