# aws_cloudwatch_exporter

[![Release](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/release.yml)
[![CodeQL](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/slashdevops/aws_cloudwatch_exporter/actions/workflows/codeql.yml)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/slashdevops/aws_cloudwatch_exporter?style=plastic)
[![GitHub release](https://img.shields.io/github/v/release/slashdevops/aws_cloudwatch_exporter)](https://github.com/slashdevops/aws_cloudwatch_exporter/releases/latest)
![Docker Pulls](https://img.shields.io/docker/pulls/slashdevops/aws-cloudwatch-exporter)
[![license](https://img.shields.io/github/license/slashdevops/aws_cloudwatch_exporter.svg)](LICENSE)

A [Prometheus](https://prometheus.io) exporter for [Amazon CloudWatch](https://aws.amazon.com/cloudwatch/) metrics.

**🎯 You choose the metrics** - The exporter requests only the metrics you list, up to 500 in a single
[GetMetricData](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html) request.

> [!WARNING]
> 💸 **AWS charges for every metric in every scrape**, and it is not part of the free tier.
> Read [Costs and limits](docs/cost.md) before you start.

## ✨ Key Features

- 📦 **One request for all the metrics** - Up to 500 metrics per scrape
- 📝 **The format of AWS** - The metrics files use the same fields as the CloudWatch API, in YAML or JSON
- 📊 **Every statistic** - `Average`, `Sum`, `Maximum`, percentiles such as `p99`, trimmed means and more
- 🔐 **Every AWS credential** - Environment variables, profiles, SSO, roles to assume, EKS, ECS and EC2 roles
- 🧪 **Test before production** - Commands to check the metrics files and see what AWS answers
- 🩺 **It monitors itself** - Metrics about its own scrapes, a health endpoint and the Go profiler
- 🐳 **Ready to run** - Container images for `amd64` and `arm64`, and binaries for Linux, macOS and Windows

## 🚀 Quick Start

**1️⃣ Define a metric** in `metrics.yaml`. Use the name of one of your Auto Scaling groups:

```yaml
MetricDataQueries:
  - Id: asg_cpu
    MetricStat:
      Metric:
        Namespace: AWS/EC2
        MetricName: CPUUtilization
        Dimensions:
          - Name: AutoScalingGroupName
            Value: my-asg
      Stat: Average
```

**2️⃣ Start the exporter** with your AWS credentials in the environment:

```bash
docker run --rm -p 9690:9690 \
    -e AWS_REGION -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_SESSION_TOKEN \
    -v "$PWD/metrics.yaml:/config/metrics.yaml:ro" \
    slashdevops/aws-cloudwatch-exporter:latest \
    server start --address 0.0.0.0 --metricsFiles /config/metrics.yaml
```

**3️⃣ Get the metrics**:

```bash
curl -s http://localhost:9690/metrics | grep '^aws_ec_2'
```

```text
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="my-asg"} 10.9 1798726140000
```

👉 The [Getting started](docs/getting-started.md) tutorial continues from here, up to a graph in Prometheus.

## 🧭 How It Works

```mermaid
flowchart LR
    P["📈 Prometheus"] -->|"GET /metrics"| E["🔁 Exporter"]
    F["📝 metrics.yaml"] -.->|"what to request"| E
    E -->|"GetMetricData<br/>(up to 500 metrics)"| C["☁️ Amazon CloudWatch"]
    C -->|"values"| E
    E -->|"newest value of each metric"| P

    classDef prom fill:#fff3e0,stroke:#fb8c00,color:#e65100
    classDef exp fill:#e8f5e9,stroke:#43a047,color:#1b5e20
    classDef aws fill:#e1f5ff,stroke:#0288d1,color:#01579b
    class P prom
    class E,F exp
    class C aws
```

There is no cache: every request to `/metrics` is a request to AWS. More in [Architecture](docs/architecture.md).

## 📚 Documentation

| | Guide | What is in it |
|---|---|---|
| 🚀 | [Getting started](docs/getting-started.md) | Tutorial: from nothing to a graph in Prometheus |
| 📝 | [Metrics files](docs/metrics.md) | Choose the metrics, their names in Prometheus, examples by service |
| ⚙️ | [Server configuration](docs/server.md) | Every option, as a file, environment variable or flag |
| 🔐 | [AWS credentials](docs/aws-credentials.md) | The IAM policy, profiles, roles, EKS, ECS and EC2 |
| 🚢 | [Deployment](docs/deployment.md) | Containers, Kubernetes and systemd |
| 📈 | [Prometheus](docs/prometheus.md) | Scrape configuration, queries, alerts and the exporter's own metrics |
| 💸 | [Costs and limits](docs/cost.md) | What AWS charges and how to spend less |
| 🩺 | [Troubleshooting](docs/troubleshooting.md) | Errors, what they mean and how to fix them |
| ⌨️ | [Command line](docs/cli.md) | Every command, with examples |
| 🏛️ | [Architecture](docs/architecture.md) | Components, the life of a scrape and the design decisions |
| 🛠️ | [Development](docs/development.md) | How the code is organized, how to test it and extend it |

## 📥 Installation

| | Where | |
|---|---|---|
| 🐳 | Container image | [`slashdevops/aws-cloudwatch-exporter`](https://hub.docker.com/r/slashdevops/aws-cloudwatch-exporter) |
| 💾 | Binaries | [GitHub releases](https://github.com/slashdevops/aws_cloudwatch_exporter/releases/latest) |
| 🔨 | From the source | `make build`, see [How to build](docs/build.md) |

## 🤝 Contributing

Contributions are welcome! Before opening a pull request:

1. ✅ `make` passes. It runs the linters, the tests and the build.
2. 🧪 The changes have tests, and the documentation is updated.
3. 💬 The commits follow [Conventional Commits](https://www.conventionalcommits.org/). The [releases](docs/release.md) depend on them.

[Development](docs/development.md) explains the code.

## 📄 License

Apache License 2.0. See [LICENSE](LICENSE) for details.

## 👤 Author

[Christian González Di Antonio](https://github.com/christiangda)
