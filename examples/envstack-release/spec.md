# Envstack release pipeline

Envstack ships the way Proofstack ships: one archive per platform, a checksums file, and a draft GitHub release that someone publishes by hand. CI builds the same archives as a snapshot on every PR. This plan runs in CI's release dry run, right after that snapshot, against the archives it wrote to `dist/`.

## Requirements

- **REQ-1** When a v tag is pushed, the release workflow shall build envstack for macOS and Linux on amd64 and arm64, with a checksums file, and open a draft release.
- **REQ-2** When a PR is opened, the CI workflow shall build the same archives as a snapshot and publish nothing.
- **REQ-3** When the released binary runs, the envstack CLI shall print its version, its commit and the schema versions it reads and writes.
- **REQ-4** The release notes shall list the same envstack schema versions as `envstack version`.
- **REQ-5** The README shall show the loop with a short GIF of a real `envstack up` from empty to healthy.
- **REQ-6** When a PR is opened or something merges to main, the Pages workflow shall publish the repo's own plan and evidence pages, Envstack's included.

## Scenarios

### SC-1 The snapshot has an envstack archive per platform, with checksums

Covers: REQ-1, REQ-2

- Given CI just built a snapshot release
- When I list the envstack archives and check them against checksums.txt
- Then there is one for each of macOS and Linux on amd64 and arm64, none for Windows, and each checksum matches

### SC-2 The released binary names its version and schemas

Covers: REQ-3

- Given the Linux amd64 archive
- When I unpack it and run envstack version
- Then it prints the snapshot version and the four schema versions, and the JSON form adds the commit

### SC-3 The release notes list the schemas the binary speaks

Covers: REQ-4

- Given the release header in .goreleaser.yaml
- When I compare its envstack schemas with envstack version
- Then the two lists are the same

### SC-4 A v tag opens a draft release

Covers: REQ-1

- Given the release workflow
- When I read its trigger and GoReleaser's release settings
- Then it runs on v tags and the release is a draft

### SC-5 The README shows a real up from empty to healthy

Covers: REQ-5

- Given the README
- When I look for its Envstack GIF
- Then the GIF is there and the script that records it runs envstack up for real

### SC-6 The plan and evidence pages publish on main, with a preview per PR

Covers: REQ-6

- Given the Pages workflow
- When I read when it runs and which pages it builds
- Then it runs on pushes to main and on PRs, and it builds the Envstack plans
