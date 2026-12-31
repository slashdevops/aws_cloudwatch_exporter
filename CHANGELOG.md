# Releases

## Unreleased

* [Fixed] A metric query with its own `Period` changed the period of every query defined after it
* [Fixed] `version --extended` and the `build_info` metric reported an empty branch
* [Fixed] The container `HEALTHCHECK` requested the wrong port, so the container was always unhealthy
* [Improved] Update Go to 1.27.5 and all the dependencies
* [Improved] Build with a self-contained Makefile instead of promu, see: docs/build.md
* [Improved] Releases publish binaries for linux, darwin and windows, on amd64 and arm64
* [Changed] The container image is multi-arch: `slashdevops/aws-cloudwatch-exporter:<version>` and `:latest`. The per-architecture image `aws-cloudwatch-exporter-linux-amd64` is no longer published

## 0.0.3 / 2020-09-13

* [Improved] Bump golang to 1.15
* [Refactored] moved config to internal/config

## 0.0.2 / 2020-06-20

* [FIXED] Limits metrics queries to 500

## 0.0.1 / 2020-06-20

* [ENHANCEMENT] First Alpha Version