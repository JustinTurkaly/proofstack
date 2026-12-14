# Read a replay and a response at a glance

The evidence page's Replay viewer and response panes read like an editor: Go code and JSON are highlighted, a file and line open in the reader's editor, and the values panel is a tidy table. This plan checks that in Chromium on the replay demo's evidence page (see `examples/replay`). Tickets: HONEY-232, HONEY-233, HONEY-234 and HONEY-235.

## Requirements

- **REQ-1** When the Replay view shows Go source, the evidence page shall render it with Go syntax highlighting, keeping the current-line highlight on top. (HONEY-232)
- **REQ-2** When a response body is JSON, the evidence page shall show it indented, with keys, strings, numbers, booleans and null in distinct colors, and objects and arrays that can be folded; a body that is not JSON shows as plain text. (HONEY-233)
- **REQ-3** When the Replay view shows a file and line, the evidence page shall link it to that line in the reader's editor, VS Code by default, let the reader pick another editor, and link the file on GitHub at the run's commit when the repository is known. (HONEY-234)
- **REQ-4** The Replay view shall show each value's name, type and value in aligned columns, structs, maps and slices as trees that open and close, and a value that changed since the last step marked with what it was. (HONEY-235)

## Scenarios

### SC-7 Read the polished replay

Covers: REQ-1, REQ-2, REQ-3, REQ-4

- When I open the evidence page
- Then the order's response is highlighted JSON
- When I open the order step and press Replay
- Then the code is highlighted, its file links to VS Code and GitHub, and the values are in columns
- When I step into the validate call
- Then the order shows as a tree I can close
- When I pick Cursor as my editor
- Then the file links to Cursor
