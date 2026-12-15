# Releasing

A release is a tag. Pushing a tag that starts with `v` (for example `v0.1.0`) runs `.github/workflows/release.yml`, which:

1. runs the tests,
2. builds `proofstack` with GoReleaser for macOS, Linux and Windows on amd64 and arm64, and `envstack` for macOS and Linux on amd64 and arm64 (Windows is out for Envstack v0.1),
3. writes one archive per platform and a `checksums.txt` of their SHA-256 sums,
4. opens a **draft** GitHub release with the archives, the checksums and notes built from the commit log.

Nothing is public until someone presses **Publish release** on the draft. Read the notes first: they list the schema versions this release speaks, Proofstack's and Envstack's.

## Before you tag

- CI is green on `main`. Its "Release dry run" job builds every archive as a snapshot on each PR, so a broken config shows up there, not at tag time. The same job runs the `examples/envstack-release` plan against the snapshot: one Envstack archive per platform, matching checksums, and a binary that names its version and schemas.
- If a schema changed, its version changed with it, and the lists in `.goreleaser.yaml`'s release header match `proofstack version` and `envstack version`. A test in each command fails when they don't.

```sh
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

Without a terminal (from a phone, say): open **Actions**, pick **Release**, press **Run workflow**, and give the tag and the commit on `main`. The run checks the tag looks like `v1.2.3`, doesn't exist yet and points at a commit on `main`, runs the tests on that commit, and only then creates the tag and builds the same draft release. If the build fails after that, delete the tag before running it again.

## Try the build locally

```sh
goreleaser check
goreleaser release --snapshot --clean   # writes dist/, publishes nothing
./dist/proofstack_linux_amd64_v1/proofstack version
./dist/envstack_linux_amd64_v1/envstack version
```

## Versions

- Both commands share one version and follow semantic versioning. `proofstack version` prints the build's version, commit and schema versions (`--json version` for the same as JSON). Release builds and `go install …@v0.1.0` both print `v0.1.0`.
- The schemas (`proofstack.spec/v1`, `proofstack.plan/v1`, `proofstack.run/v1`, and Envstack's `envstack.stack/v1`, `envstack.report/v1`, `envstack.factory/v1`, `envstack.dataset/v1`) are versioned on their own and change only in a major release. A plugin names the schema in every plan and run it returns, and Proofstack checks it.

## Not yet

- A Homebrew tap and the Playwright adapter on npm. Both need an account or a repo outside this one, so they wait until the project goes public.
