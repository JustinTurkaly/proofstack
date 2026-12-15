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

### Cloudflare Pages

`.github/workflows/cloudflare.yml` builds the same site and deploys it to
Cloudflare Pages, which works on Cloudflare's free plan and with a private
repo. It runs by itself: every push to main publishes into the site and
deploys it to production, and every pull request gets a preview of its own
plan and evidence pages at `https://pr-N.PROJECT.pages.dev`, with the links
posted as one comment on the PR that each push updates. You can also start it
by hand. The site and its previews are public unless you put Cloudflare Access
in front of them (free for up to 50 people), which lets you limit them to your
team's email addresses.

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
4. Optionally add the secret `LINEAR_API_KEY` (a Linear personal API key).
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
   starts from an empty site. PRs from forks get no secrets, so they get no
   preview.
6. After the first run, check the project's address in Cloudflare. A
   `*.pages.dev` name is shared across all of Cloudflare, so if `proofstack`
   is taken you get one with a suffix; set `PROOFSTACK_SITE_URL` to it so the
   links in the pages are right. If you made the project yourself with
   another production branch, deploys to `main` show up as previews.

