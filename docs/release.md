# 🏷️ How to release

Releases are automatic. Every push to `main` runs the [release workflow](../.github/workflows/release.yml),
where [semantic-release](https://semantic-release.gitbook.io/) reads the commits since the last tag and decides
the next version. Do not create tags by hand.

The commits follow [Conventional Commits](https://www.conventionalcommits.org/). Every pull request checks it.

## 💬 Which commits publish a version

| Commit | Release | Example |
|---|---|---|
| `fix:`, `perf:`, `refactor:`, `revert:` | patch, 0.1.0 → 0.1.1 | `fix: use the period of each metric` |
| `feat:` | minor, 0.1.0 → 0.2.0 | `feat: allow more than 500 metrics` |
| With `!` or a `BREAKING CHANGE:` footer | minor while the version is 0.x | `refactor!: change the log format` |
| `build:`, `chore:`, `ci:`, `docs:`, `style:`, `test:` | none | `docs: explain the server file` |

For the 1.0.0, change the rule of the breaking changes in [.releaserc.yaml](../.releaserc.yaml) to `major`.

When no commit asks for a version, the workflow ends without running the tests or the build.

## 📦 What is in a release

* 💾 The binaries for linux, darwin and windows, on amd64 and arm64. Verify where a file comes from with
  `gh attestation verify <file> --repo slashdevops/aws_cloudwatch_exporter`
* 🐳 The container image in Docker Hub: `slashdevops/aws-cloudwatch-exporter`, with the version and `latest`

## 🚑 If it fails

The release is a draft until everything is ready. If a job fails, use "Re-run failed jobs" to continue.
