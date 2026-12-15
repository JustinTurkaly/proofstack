# Publishing the pages

The plan and evidence pages are single HTML files, so sharing them is a
matter of putting files where your team can open them. `proofstack publish`
lays them out so every page has a link that stays put.

```sh
proofstack plan -o plan.html tests/e2e/campaign-sync
proofstack run --html evidence.html tests/e2e/campaign-sync
proofstack publish --site site --base-url https://acme.github.io/shop plan.html evidence.html
```

```
site/
  index.html                       every ticket, newest activity first
  DEMO-142/
    index.html                     this ticket's plans and runs, newest first
    plan.html                      the newest plan (link this on the ticket)
    evidence.html                  the newest evidence (link this on the PR)
    plan-856b57211481.html         each version, named by its content
    evidence-f5032a2f048e.html
    pages.json                     the record the index pages are built from
```

- **Which ticket.** Each page names its ticket, from `ticket` in the plan's
  `proofstack.json`. `--ticket KEY` overrides it. A key is letters, digits,
  `.`, `_` and `-`.
- **Safe to repeat.** A page is known by its content, so publishing it again
  adds nothing and moves nothing. A changed page is a new version and becomes
  the newest of its kind.
- **Links.** `--base-url` (or `PROOFSTACK_SITE_URL`) is where the site is
  served; with it, the command prints full links, and `--json` gives each
  page's `url` and `latest_url` plus the ticket's `index`.
- **Newest means the latest run.** Evidence pages carry the time their run
  started, so publishing an older run later doesn't make it the newest. Plans
  are ordered by when they were published.
- **Keep the folder between runs.** The index pages are rebuilt from each
  ticket's `pages.json`, so publish into the same folder each time: a
  checked-out branch, a cache, or a bucket you sync down first.
- **One publish at a time.** Two publishes into the same ticket folder at once
  can lose an entry, because each rewrites `pages.json`. Run them one after
  another (in GitHub Actions, a `concurrency` group does this); a lost entry
  comes back the next time its page is published.

## Page styles

Published pages keep the style they were rendered in, which is the repo's style from `proofstack.config.json` (see [Page styles](cli.md#page-styles)). `proofstack publish --style NAME` restyles the pages it publishes, and the ticket and site index pages, for that publish only: the copies in the site folder change, the pages you passed in and the repo's config don't. A restyled page counts as a new version. The GitHub Pages workflow takes a `style` input for the same thing; left empty, it uses the repo's style.

## Hosting

The site is plain files with no server code, so any static host works: GitHub
Pages, Cloudflare Pages, Vercel, an S3 bucket, or a folder on an internal web
server. Choose one your team can already open, and check who else can.
Evidence pages show request and response bodies (secrets are masked, other
data isn't).

### GitHub Pages

`.github/workflows/pages.yml` builds a site and deploys it to GitHub Pages. It
only runs when started by hand from the Actions tab, because a Pages site is
public unless your GitHub plan offers private Pages.

1. In the repo's settings, under Pages, set the source to GitHub Actions.
2. In the workflow, replace the "Build the site" step with your own runs, each
   followed by `proofstack publish --site _site ...`. The site's address comes
   from GitHub, so links are right with a custom domain too.
3. Run the workflow. It restores `_site` from the Actions cache, publishes into
   it, saves it, and deploys it, so older versions stay listed. GitHub drops a
   cache that goes unused for 7 days; if your runs are further apart, keep the
   folder on a branch or in a bucket instead.

### Each PR on private GitHub Pages

`.github/workflows/github-pages.yml` publishes each pull request's plan and
evidence pages to the repo's own GitHub Pages site, in a folder of their own
(`pr-N/`), and posts the links as one PR comment that each push updates. When
the PR is closed or merged, its folder is removed. With private Pages, only
people who can read the repo can open the pages, with no sharing step.
The work is done by the `actions/github-pages` step, which any workflow can
use after its own runs.

**One switch.** It is off until the Actions variable `PROOFSTACK_GITHUB_PAGES`
is `on` (`true`, `yes` and `1` work too). While it's off the job is skipped and
costs nothing.

- **One repo:** set the variable on the repo (Settings > Secrets and variables >
  Actions > Variables).
- **Every repo by default:** set it to `on` on the organization (Organization
  settings > Secrets and variables > Actions > Variables). Every repo with the
  workflow publishes.
- **Leave one repo out:** set the variable to `off` on that repo. A repo's
  variable wins over the organization's.

Each repo still needs the workflow file. To have it everywhere without adding
it repo by repo, put it in your repo template, or on GitHub Enterprise Cloud
add it as a required workflow with an organization ruleset (Organization
settings > Rules > Rulesets).

**Setting up private Pages.** Private visibility needs GitHub Enterprise Cloud.
On any other plan the Pages site is public, so publish only what anyone may
see.

1. An organization owner allows private Pages: Organization settings > Pages,
   then allow members to publish private sites.
2. In the repo's settings, under Pages, set the source to "Deploy from a
   branch" with the branch `gh-pages` and the folder `/ (root)`, and set the
   visibility to Private. If the branch doesn't exist yet, open a PR with the
   switch on first: the run creates the branch and warns that Pages isn't
   serving it yet, with no comment. Then pick the branch and push again.
3. Set `PROOFSTACK_GITHUB_PAGES` to `on`, as above.
4. In your copy of the workflow, replace "Run the plans" with your runs, each
   followed by `proofstack --json publish --site _pr_site --base-url ""`, and
   pass the published and run files as `comment-pairs`.

**What it does with the branch.** A `gh-pages` branch the step made holds one
commit, replaced on each publish, so old pages don't pile up in the repo's
history. A branch that already had a site (docs, say) is never rewritten: the
step adds ordinary commits that change only the PR folders, and with the
`path` input the folders go in a subfolder, such as `proofstack/`, so they
stay out of the docs' way. Folders of closed PRs are removed on each publish,
and `keep` (default 20) caps how many PR folders stay, removing the oldest
first. Two PRs publishing at once is fine: a push that loses the race starts
again from the new branch.

**Permissions and cost.** The job needs `contents: write` to push the branch,
`pages: read` for the site's address and `pull-requests: write` for the
comment. It runs on a Linux runner and takes about a minute plus your plans'
run time; Actions minutes on a private repo count against your plan. PRs from
forks and Dependabot are skipped, because their token can't push.

The CI job "GitHub Pages publish, end to end" runs the real step against a
local git remote, building the exact branch and comment a repo would get.
Who can open a private site is enforced by GitHub, so it isn't something
these tests can check.

### Proofstack's own CI: no secrets needed

`.github/workflows/cloudflare.yml` builds Proofstack's own site. Every pull
request publishes its plan and evidence pages to this repo's GitHub Pages
site, in `pr-N/`, with only the built-in `GITHUB_TOKEN`, and posts the links
as one comment that each push updates. It uses the same `actions/github-pages`
step as above, so closed PRs lose their folder and at most 20 stay. Turn
GitHub Pages on once, in Settings > Pages > Build and deployment: **Deploy
from a branch**, `gh-pages`, `/ (root)`. Until then the PR comment says the
pages are on the branch and how to turn Pages on. This repo's pages are at
`https://justinturkaly.github.io/proofstack/pr-N/`. Leave
`PROOFSTACK_GITHUB_PAGES` unset in this repo, since `github-pages.yml` is the
copy-ready version of the same publish and both would write the same folders.

The repo variable `PROOFSTACK_PR_PAGES` picks where PR pages go:
`github-pages` (the default), `cloudflare` (a Cloudflare preview, which needs
the secrets below) or `off`. Cloudflare is optional: pushes to main deploy to
Cloudflare only when its two secrets are set, and are skipped with a note
when they aren't. Linear links stay optional too (step 4 below).

### Cloudflare Pages

With its secrets set, `.github/workflows/cloudflare.yml` also deploys the
site to Cloudflare Pages, which works on Cloudflare's free plan and with a
private repo: every push to main publishes into the site and deploys it to
production, and with `PROOFSTACK_PR_PAGES=cloudflare` every pull request gets
a preview of its own plan and evidence pages at
`https://pr-N.PROJECT.pages.dev` instead of GitHub Pages. You can also start
it by hand. The site and its previews are public unless you put Cloudflare
Access in front of them (free for up to 50 people), which lets you limit them
to your team's email addresses.

Both workflows also build `/formats/`: the campaign-sync example's spec in
EARS and in Gherkin, each taken to Hurl, curl and the pyhttp plugin, with a
page per pair showing the spec, the generated tests and links to the plan and
evidence pages. `tools/docsite` builds it, and `proofstack publish` leaves the
folder alone because it has no `pages.json`.

1. In Cloudflare, create an API token with the **Account > Cloudflare Pages >
   Edit** permission, and copy your account id from the dashboard.
2. In the repo's settings, under Secrets and variables > Actions, add the
   secrets `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`. Never paste
   the token anywhere else.
3. Optionally add the variables `CLOUDFLARE_PROJECT` (the Pages project name,
   default `proofstack`) and `PROOFSTACK_SITE_URL` (only for a custom domain;
   the default is `https://PROJECT.pages.dev`).
4. Optionally add the secret `LINEAR_API_KEY`, which works with GitHub Pages
   too (a Linear personal API key).
   Then each PR's run adds its own tickets' plan and evidence pages to those
   Linear tickets as links, replacing the links that PR added before. The
   tickets come from the branch name and PR title, matched with each plan's
   `ticket`. Without the secret the step says so and goes on, and a Linear
   error is a warning in the log and the PR comment, never a failed build.
5. Merge to main, or open a PR. The first run creates the Pages project.
   `tools/pages-project/ensure.sh` does that: it reads the project first, so
   a run against an existing project makes no create call, and a create that
   loses to another run at the same moment goes on rather than failing. If the
   project's production branch isn't `main`, it says so and leaves it.
   Production publishes into `_site` restored from the Actions cache, so every
   version stays, and deploys it to the project's `main` branch. A preview
   starts from an empty site. PRs from forks can't push or comment, so they
   get no pages.
6. After the first run, check the project's address in Cloudflare. A
   `*.pages.dev` name is shared across all of Cloudflare, so if `proofstack`
   is taken you get one with a suffix; set `PROOFSTACK_SITE_URL` to it so the
   links in the pages are right. If you made the project yourself with
   another production branch, deploys to `main` show up as previews.

