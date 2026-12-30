# Text zoom

Status: **done**: all four phases built.

## Goal
Text gets larger or smaller while grasp runs, pane by pane: the pane
under the mouse zooms, the others stay. Today the size is
`display.fontSize`, read once at start.

## Non-goals
- Changing `display.fontSize` from the window: it stays the size each
  pane starts from, and Ctrl+0 goes back to.
- Zooming diagrams and graphs' text: their Ctrl+wheel camera zoom stays
  as it is.
- A whole-window zoom. Possible later: the window would need its faces
  from one kit everywhere, a phase of its own.

## Phases

### Phase 1: pixframe
- pixframe's `docs/text-zoom/spec.md` phase 1: a part's own zoom
  (`widgets.Zoom`), and Markdown documents that follow it. Pinned here
  after.

### Phase 2: the code view
- Keys and mouse, over the code view:
  - Ctrl+wheel zooms the text; each notch a step of 10%.
  - Ctrl+= (and Ctrl+numpad +) larger, Ctrl+− smaller, Ctrl+0 back to
    `display.fontSize`. Matched by the typed character, so other
    keyboard layouts work.
  - A notice says the size: "Code 120%".
- `codeview.SetFace(face)`: measures again (character width, line
  height, the styled faces it keeps), and keeps the line at the top
  where it was, and the marked line in view.
- Both sides of the split view zoom together: they are one pane.
- Tests: the line height and character width following; the top line
  kept; the keys and Ctrl+wheel; Ctrl+0; the bounds.
- **Built:**
  - Phase 1 is pixframe's `7932c32`, pinned with `f693cf9`. pixframe had
    gained a theme colour, `tag`, since the last pin: grasp's follows
    `accent`, and copying a theme skips a colour left unset instead of
    failing on it.
  - The code's zoom is a `widgets.Zoom` over a kit whose face is the
    code's, so the steps, the bounds, the keys and the wheel are
    pixframe's; each change gives the view the zoom's face.
  - `codeview.SetFace` measures again and makes the styled faces again.
    The scroll counts rows, so the top line stays with nothing done;
    the marked line, when it would fall off the bottom, is scrolled
    back into view at once.
  - The code view leaves Ctrl+wheel to the app, as pixframe's scrolls
    do: before, it scrolled.
  - The keys are matched by place, as Control stops typed characters;
    on a layout with + elsewhere the number pad's + − work, and
    Ctrl+wheel.
  - Nothing zooms under something floating over the window (a menu, a
    tooltip), nor when a Markdown file is rendered in the code's place:
    phase 3 zooms that.
  - Tests: `SetFace`'s measures, styles, top line, marked line and
    bounds; the app's zoom, its notice and Ctrl+0; the code not on
    show. The keys and the wheel themselves need input a test can't
    give; they are pixframe's and seen in its example.

### Phase 3: the other panes
- The pane under the mouse zooms; with the mouse outside the window,
  the one with the keyboard focus. Each has its own zoom:
  - the left pane: the file list, the packages, the browse tree;
  - the panel below: references, answers, the discussion, the pull
    request's;
  - rendered Markdown (`m`) and answers, as documents: over a diagram,
    Ctrl+wheel still zooms the diagram, elsewhere the text.
- A zoom is per kind of pane, not per file or answer: zoomed once, the
  code stays zoomed from file to file.
- The help and the README say the keys.
- Tests: each pane zooming alone; the pane under the mouse chosen; the
  focus when the mouse is out; over a diagram the diagram zooms.
- **Built:**
  - Three more `widgets.Zoom`s over the app's kit, made with it: the
    left pane's ("List"), the panel below's ("Panel"), and rendered
    Markdown's ("Markdown"). Each pane's lists, texts, buttons and
    documents are built with its zoom's kit and face, and its
    container is laid out again at a change.
  - The left pane: the file list, the commit picker, the files/groups
    toggle, and in browse the tree, the history, the outline, the
    marks and the requests. The list's character width is measured
    again, so its boxes and fitting follow.
  - The panel below: the AI panel and its answers, the references,
    the discussion, the pull request list and description, a change
    request. Text areas are set again at a change, as after a theme.
  - Rendered Markdown in the code's place zooms on its own; over a
    flowchart or sequence diagram, in it or in an answer, Ctrl+wheel
    is the diagram's.
  - Differs: with the mouse out of the window the keys zoom the code
    (or the Markdown in its place), not the pane with the focus:
    grasp's keys all go to the code view, so that is the focus.
  - Differs: paddings and the left pane's width stay as built; the
    text and the rows grow.
  - Not zoomed: what sits above or beside the code (the pull
    request's banner, the group header, the note and reply editors)
    and the full pages (settings, theme editor, activity, graphs).
  - Tests: each pane alone and its notice; the list measured again;
    the pane at a point, out of the window, and nothing there; over
    a diagram its own zoom, elsewhere the text (checked to fail
    without the diagram check).
  - Found in use: a panel dragged small and zoomed in drew its
    document up over the code. Its title and buttons outgrew it, and
    the grid gave the stretched document a negative height, which a
    rectangle turns into one reaching up. The ebitenui fork now gives
    a stretched cell no room instead (`7994d54`), through pixframe's
    `f2d5e89`. Such a panel now shows no document, its buttons past
    its bottom edge, until dragged taller.

### Phase 4: remembered (if wanted)
- Each kind of pane's zoom kept for the user, in every repository, in
  `~/.config/grasp/zoom.json`: state, not a setting, so the settings
  files stay as written. Used at the next start.
- Tests: kept and read again; a file that can't be read starts at 100%
  and says so.
- **Built:**
  - `store.Zooms` (`store/zoom.go`): the factors by kind, "code",
    "list", "panel", "markdown", read and written whole; the folder
    made when missing.
  - At the start the zooms are put back quietly, with no notice, before
    the panes are built. A factor out of bounds is kept within them;
    a kind not in the file stays at 100%.
  - Every change writes the file, the factors rounded to hundredths.
    A failure to write is said once, as a problem; the zoom still
    works.
  - A file that can't be read is a warning at the start, "every text
    size starts at 100%"; it is written over at the next change.
  - No user folder (os.UserConfigDir fails): nothing kept.
  - Tests: the store's read, write, missing and unreadable file; the
    app putting the zooms back quietly, within bounds, and keeping
    each change; a file that can't be read; no folder.

## Design notes
- Each pane is built with its own `widgets.Zoom`'s kit, so its lists'
  faces, rows and padding follow with no code of their own. The code
  view draws by hand and measures its face once, so it gets `SetFace`.
- grasp's faces today are made once in `main` and handed out; the
  panes that zoom take theirs from their zoom's kit instead.
- The keys are free: nothing uses Ctrl+=, Ctrl+− or Ctrl+0 now, and
  Ctrl+wheel over code does nothing.

## Open questions
- Remember the zoom across starts (phase 4), or start each time at
  `display.fontSize`? Decided: remember, as state of the user's, not a
  setting.
- A whole-window zoom too, say Ctrl+Shift+=? Proposed: not now; see
  Non-goals.
- Rows and the code's line height grow with the text? Proposed: yes,
  as the zoom scales the pane's sizes with its text.

## Revision history
- v1 (2026-12-28): spec written: the pane under the mouse zooms, the
  framework part in pixframe's own spec.
- v2 (2026-12-28): phase 2 built; the pin brought a tag colour, which
  follows accent.
- v3 (2026-12-28): phase 3 built; with the mouse out, the keys zoom
  the code; a grid's stretched row no longer reaches up over others.
- v4 (2026-12-28): phase 4 built: each pane's zoom kept in
  `~/.config/grasp/zoom.json`. All phases done.
