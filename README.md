# aws_cloudwatch_exporter

[![Release](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/release.yml)
![Docker Pulls](https://img.shields.io/docker/pulls/slashdevops/aws-cloudwatch-exporter)

Prometheus exporter for AWS CloudWatch

This exporter used the [AWS CloudWatch GetMetricsData API call](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html), please it is important you read

* [cloudwatch-getmetricdata-api](https://aws.amazon.com/premiumsupport/knowledge-center/cloudwatch-getmetricdata-api/)
* [Amazon CloudWatch pricing](https://aws.amazon.com/cloudwatch/pricing/?nc1=h_ls)

**WARNING**:

* The use of this exporter could be expensive, this need be used taking care.

**NOTES**:

* When you use [AWS CloudWatch GetMetricsData API call](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html) with 1 request you can get 500 metrics a time, so
read the links above before use it.

LIMITATIONS:

* You could define 500 metrics queries in total (a future release will allow more)

## Configuration

### Server

To configure the server you have 3 ways:

1. Configuration Files   (i.e.: ./server.yaml)
2. Environment Variables (i.e.: SERVER_PORT, SERVER_ADDRESS, etc)
3. Program Flags         (i.e.: --serverPort, --serverAddress,etc)

### Metrics Queries

This exporter used the standard metrics queries format used by [AWS CloudWatch API GetMetricData](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html)
More information at [metrics.md](docs/metrics.md)

### Docs

* [server.yaml](docs/server.md)
* [metrics.yaml](docs/metrics.md)

### Running

#### Docker

Using your own `~/.aws` configuration in local

```bash
docker run --rm \
    -i \
    -u nobody:nogroup \
    --privileged \
    -v ~/tmp/queries/m1.yaml:/home/nobody/m1.yaml:ro \
    -v ~/tmp/queries/m2.yaml:/home/nobody/m2.yaml:ro \
    -v /tmp/:/home/nobody/tmp/:rw \
    -v ~/.aws:/home/nobody/.aws:ro \
    -e "AWS_PROFILE=slashdevops" \
    slashdevops/aws-cloudwatch-exporter:latest metrics get --metricsFiles /home/nobody/m1.yaml --outFile /home/nobody/tmp/out.yaml
```

Check the result

```bash
cat /tmp/out.yaml
```

Start the server. Inside a container it has to listen on all the addresses, the default is only `127.0.0.1`

```bash
docker run --rm \
    -p 9690:9690 \
    -v ~/tmp/queries/m1.yaml:/home/nobody/m1.yaml:ro \
    -v ~/.aws:/home/nobody/.aws:ro \
    -e "AWS_PROFILE=slashdevops" \
    slashdevops/aws-cloudwatch-exporter:latest server start --address 0.0.0.0 --metricsFiles /home/nobody/m1.yaml
```

The metrics are in http://localhost:9690/metrics

#### Binary

If you download the binary from releases

```bash
AWS_PROFILE="slashdevops" \
./aws_cloudwatch_exporter metrics get \
    --metricsFiles ~/tmp/queries/m1.yaml \
    --debug
```

## Development / Contributing

Requires Go (the version in [go.mod](go.mod)) and make; [podman](https://podman.io/) only for the container images.

```bash
make help   # list every target
make        # clean, lint, test and build into ./build
```

How the code is organized:

* `main.go` creates the real dependencies (AWS client, clock) and injects them in the commands.
* `cmd` has the commands. They only connect the packages below.
* `internal/config` reads and validates the configuration.
* `internal/metrics` translates the metrics queries to CloudWatch and Prometheus, and requests the data.
* `internal/collector` is the Prometheus collector.
* `internal/web` and `internal/server` are the http routes and server.
* `internal/awshelper` loads the AWS credentials.

AWS is behind an interface with the only operation used, so the tests [mock it with a function](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/unit-testing.html).
Prefer the standard library to a new dependency.

The commits follow [Conventional Commits](https://www.conventionalcommits.org/), the releases [depend on them](docs/release.md).

More information at [build.md](docs/build.md) and [release.md](docs/release.md)

## License

This software is released under the APACHE LICENSE, VERSION 2.0:

* [http://www.apache.org/licenses/LICENSE-2.0](http://www.apache.org/licenses/LICENSE-2.0)

## Author Information

* [Christian González Di Antonio](https://github.com/christiangda)
