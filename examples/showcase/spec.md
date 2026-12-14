# Film the evidence pages for the README

The README shows Proofstack's evidence pages in use. This plan films them: it clicks through the pages that real runs wrote, at a pace a reader can follow, with the recorded pointer, and every step still checks the page, so a clip can't show a broken page. CI runs it with `--record gif` in the Showcase workflow and saves one GIF per scenario in `docs/showcase`. Ticket: HONEY-237.

The pages come from two runs the workflow makes first: the replay demo (see `examples/replay`) at `/evidence.html` and the database checks (see `examples/sql-checks`) at `/sql.html`.

## Requirements

- **REQ-1** When a reader opens a step on the evidence page, the page shall show its checks and its response, with JSON highlighted.
- **REQ-2** When a reader presses Replay on a step, the evidence page shall step through the Go code the request ran, line by line, with the values at each line.
- **REQ-3** When a step queried the database, the evidence page shall show the query and its checks.
- **REQ-5** When a reader presses Run query, the evidence page shall show the query loading and then the rows it returned.
- **REQ-4** When the plan runs with `--record gif`, the runtime shall write one GIF for each scenario, showing the pointer moving to what it clicks.

## Scenarios

### SC-1 Open a step and read what came back

Covers: REQ-1, REQ-4

- When I open the evidence page
- Then every step passed
- When I open the order step
- Then its checks passed and the response is highlighted JSON
- When I open the step that reads the order back
- Then its response shows the tea order
- When I open the step that orders something the shop doesn't sell
- Then its response is the 422 error

### SC-2 Step through the Go code behind a request

Covers: REQ-2, REQ-4

- When I open the order step and press Replay
- Then the code it ran shows, highlighted, with the values in columns
- When I press Next twice
- Then the value that changed is marked
- When I step into the validate call
- Then the order shows as a tree
- When I press Step out
- Then I am back in the handler, on the validate line

### SC-3 Prove what the database holds

Covers: REQ-3, REQ-4, REQ-5

- When I open the database checks' evidence page
- Then every step passed
- When I open the step that reads the note back
- Then its query and checks show
- When I press Run query
- Then it shows the query loading
- And then the row it returned, with the note's text
