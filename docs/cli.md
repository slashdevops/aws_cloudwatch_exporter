# ⌨️ Command line

```text
aws_cloudwatch_exporter
├── server
│   └── start        🚀 the exporter, for production
├── metrics
│   ├── display      🆓 show the metrics of the files, without calling AWS
│   ├── get          💸 request the values once
│   └── collect      💸 the exporter, for tests
├── version          🏷️ the version
└── completion       ✨ completion for your shell
```

All the commands have `--help`.

## 🌐 Flags of every command

| Flag | Default | Description |
|---|---|---|
| `--metricsFiles` | `metrics.yaml` | A [metrics file](metrics.md). Repeat it for more files |
| `--serverFile` | `server.yaml` | The [server file](server.md). Only `server start` reads it |
| `--debug` | `false` | More detail in the log |

The log goes to *stderr* and the results to *stdout*, so you can save or process the results.

## 🚀 `server start`

Starts the exporter. Its flags are in [Server configuration](server.md).

```bash
aws_cloudwatch_exporter server start --metricsFiles metrics.yaml
```

To stop it use `Ctrl+C` or `SIGTERM`. It waits for the requests in progress, and a second signal stops it immediately.

## 🔍 `metrics display`

Checks the metrics files, and shows the name and the labels of each metric in Prometheus. It does not need
credentials, so it is useful in a CI pipeline: with a mistake in a file, it ends with an error.

```bash
aws_cloudwatch_exporter metrics display --metricsFiles metrics.yaml 2>/dev/null
```

```text
Desc{fqName: "aws_ec_2_cpu_utilization_average", help: "aws_ec_2_cpu_utilization_average represent the AWS CloudWatch Metric: AWS/EC2 --> CPUUtilization, Statistic: Average", unit: "", constLabels: {AutoScalingGroupName="my-asg"}, variableLabels: {}}
```

## ☁️ `metrics get`

Requests the metrics to AWS once, and writes all the values received.

| Flag | Default | Description |
|---|---|---|
| `--outFormat` | `yaml` | `yaml` or `json` |
| `--outFile` | | Write to this file, and not to *stdout* |
| `--metricStatPeriod` | `5m` | Period of the metrics without their own |
| `--metricTimeWindow` | `10m` | How far back to look for values |

For example, the newest value of each metric, with [jq](https://jqlang.org/):

```bash
aws_cloudwatch_exporter metrics get --metricsFiles metrics.yaml --outFormat json 2>/dev/null \
    | jq -r '.MetricDataResults[] | "\(.Id) \(.Values[0])"'
```

```text
asg_cpu 10.5
queue_depth 20.9
```

## 🧪 `metrics collect`

The same as `server start` for tests on your machine. It does not read the server file, and it has no `writeTimeout`: a
scrape can take up to a minute.

```bash
aws_cloudwatch_exporter metrics collect --port 9999 --metricsFiles metrics.yaml
```

## 🏷️ `version`

```bash
aws_cloudwatch_exporter version             # v0.1.1
aws_cloudwatch_exporter version --extended  # with the commit and the branch
```

## ✨ `completion`

For `bash`, `zsh`, `fish` and `powershell`. For example, in the current zsh session, if it has `compinit`:

```bash
source <(aws_cloudwatch_exporter completion zsh)
```
