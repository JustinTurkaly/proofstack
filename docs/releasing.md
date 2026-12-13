# Releasing

A release is a tag. Pushing a tag that starts with `v` (for example `v0.1.0`) runs `.github/workflows/release.yml`, which:

1. runs the tests,
2. builds `proofstack` with GoReleaser for macOS, Linux and Windows on amd64 and arm64,
3. writes one archive per platform and a `checksums.txt` of their SHA-256 sums,
4. opens a **draft** GitHub release with the archives, the checksums and notes built from the commit log.

Nothing is public until someone presses **Publish release** on the draft. Read the notes first: they list the schema versions this release speaks.

## Before you tag

- CI is green on `main`. Its "Release dry run" job builds every archive as a snapshot on each PR, so a broken config shows up there, not at tag time.
- If a schema changed, its version changed with it, and the list in `.goreleaser.yaml`'s release header matches `proofstack version`. A test fails when they don't.

```sh
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

## Try the build locally

```sh
goreleaser check
goreleaser release --snapshot --clean   # writes dist/, publishes nothing
./dist/proofstack_linux_amd64_v1/proofstack version
```

## Versions

- The CLI follows semantic versioning. `proofstack version` prints the build's version, commit and schema versions (`--json version` for the same as JSON). Release builds and `go install …@v0.1.0` both print `v0.1.0`.
- The schemas (`proofstack.spec/v1`, `proofstack.plan/v1`, `proofstack.run/v1`) are versioned on their own and change only in a major release. A plugin names the schema in every plan and run it returns, and Proofstack checks it.

## Not yet

- A Homebrew tap and the Playwright adapter on npm. Both need an account or a repo outside this one, so they wait until the project goes public.
