# Evidence page styles

A team picks how Proofstack's plan and evidence pages look when it sets a repo up, and can change it later in one line. There are three built-in looks: the dark default, a light one that also prints cleanly, and a compact one that fits more on a screen. A team can copy a built-in into the repo and edit it, or add a preset someone else made, pinned by its checksum. The choice lives in the repo's `proofstack.config.json`, so CI, teammates and the Pages publisher render the same pages, and a flag changes the look for one page or one publish without touching it. This plan checks it on the lock-modes example's plan, rendered in a throwaway copy of a repo.

## Requirements

- **REQ-1** Where no style is set, the tool shall render pages exactly as before, with no style laid over them.
- **REQ-2** The tool shall offer three built-in styles, default, light and compact, that render visibly different pages.
- **REQ-3** When a person picks a style with `proofstack style use` or `envstack init --evidence-style`, the tool shall save it in the repo's `proofstack.config.json` and render every page under that repo in it.
- **REQ-4** Where the repo sets no style, the tool shall use the `PROOFSTACK_STYLE` environment variable as an organization-wide default.
- **REQ-5** When `--style` is given to plan, run, evidence, serve or publish, or a style is given to the Pages workflow, the tool shall render those pages in it without changing the repo's config.
- **REQ-6** When a person ejects a style, the tool shall copy it into `proofstack-styles/NAME.css`, where an edited copy replaces the built-in for that repo and is kept unless `--force` is given.
- **REQ-7** When a person adds a preset, the tool shall require its SHA-256, write nothing if the download doesn't match it, and record the preset's source and checksum in the config.
- **REQ-8** If a style doesn't exist, is a URL or a file outside the repo, or would load anything from elsewhere or break out of the page's style tag, then the tool shall refuse it with exit code 2 and say how to fix it.

## Scenarios

### SC-1 The default page stays as it was

Covers: REQ-1

- When I render a plan page with no style set, and again with the default named
- Then the two pages are the same, with no style laid over them

### SC-2 Three built-in looks

Covers: REQ-2

- When I list the styles and render the light and compact pages
- Then default, compact and light are listed, and the two pages differ, each marked with its style

### SC-3 The choice is saved for the whole repo

Covers: REQ-3, REQ-4

- When I pick compact once
- Then the config holds it and a page rendered with no flag is compact
- And an organization default applies only where the repo sets nothing

### SC-4 A one-off style leaves the repo's choice alone

Covers: REQ-5

- Given a repo whose style is compact
- When I render one page with `--style default`, or publish with `--style light`
- Then those pages take that style, the config still says compact, and publish leaves the page it was given unchanged
- And the Pages workflow passes its style input to publish

### SC-5 Eject a style and edit it

Covers: REQ-6

- When I eject light and change its page color
- Then pages rendered in light use my color, and ejecting again refuses to overwrite it

### SC-6 A downloaded preset is pinned by its checksum

Covers: REQ-7

- When I add a preset with its checksum
- Then it's written, recorded in the config with the checksum, and used
- But with a wrong checksum nothing is written

### SC-7 Bad or unsafe styles are refused plainly

Covers: REQ-8

- When I ask for a style that doesn't exist, one that loads a file from elsewhere, a URL, or a file outside the repo
- Then each is refused with exit code 2 and a fix
