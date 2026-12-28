# Text zoom

Status: **spec**, waiting for confirmation. Phases wait for
confirmation.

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

### Phase 4: remembered (if wanted)
- Each kind of pane's zoom kept for the user, in every repository, in
  `~/.config/grasp/zoom.json`: state, not a setting, so the settings
  files stay as written. Used at the next start.
- Tests: kept and read again; a file that can't be read starts at 100%
  and says so.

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
  `display.fontSize`? Proposed: remember, as state of the user's, not a
  setting.
- A whole-window zoom too, say Ctrl+Shift+=? Proposed: not now; see
  Non-goals.
- Rows and the code's line height grow with the text? Proposed: yes,
  as the zoom scales the pane's sizes with its text.

## Revision history
- v1 (2026-12-28): spec written: the pane under the mouse zooms, the
  framework part in pixframe's own spec.
