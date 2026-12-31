# Releases

The notes of the versions after 0.1.0 are in [GitHub releases](https://github.com/slashdevops/aws_cloudwatch_exporter/releases)

## 0.1.0

* [Fixed] A metric query with its own `Period` changed the period of every query defined after it
* [Fixed] `version --extended` and the `build_info` metric reported an empty branch
* [Fixed] The container `HEALTHCHECK` requested the wrong port, so the container was always unhealthy
* [Fixed] The debug log had every environment variable, AWS credentials included
* [Fixed] `logFormat` and `debug` had no effect when set in the server file
* [Fixed] The server did not start without a server file, even with flags or environment variables
* [Fixed] With a web identity (e.g.: EKS service accounts) the role was assumed twice
* [Fixed] Results of AWS CloudWatch with more than one page were truncated
* [Changed] Logs use `log/slog`: the format of the lines is different, and they go to stderr
* [Changed] `metrics get` and `metrics display` write only their result to stdout, without log prefixes
* [Changed] A metrics file with errors stops the exporter, before it was ignored
* [Improved] Use aws-sdk-go-v2, the version 1 is out of support. `AWS_SDK_LOAD_CONFIG` is not needed anymore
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