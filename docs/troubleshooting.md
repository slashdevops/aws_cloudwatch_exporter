# 🩺 Troubleshooting

## 🧭 Where is the problem?

```mermaid
flowchart TD
    A{"Does it start?"} -->|"no"| B["📝 The configuration<br/>The error says what is wrong"]
    A -->|"yes"| C{"aws_cloudwatch_exporter_up"}
    C -->|"0"| D["🔐 The access to AWS<br/>The reason is in the log"]
    C -->|"1"| E{"Is the metric<br/>in /metrics?"}
    E -->|"no"| F["🕳️ The metric has no values<br/>The log says which one"]
    E -->|"yes"| G["📈 The configuration<br/>of Prometheus"]

    classDef bad fill:#ffebee,stroke:#e53935,color:#b71c1c
    class B,D,F,G bad
```

These commands help to find it:

```bash
aws_cloudwatch_exporter metrics display --metricsFiles metrics.yaml      # 🆓 is the file right?
aws_cloudwatch_exporter metrics get --metricsFiles metrics.yaml --debug  # 💸 what does AWS answer?
```

## 📝 It does not start

| Message | What to do |
|---|---|
| `there are no metrics queries` | The metrics file is empty, or everything in it is a comment |
| `the Id is repeated` | Each `Id` has to be unique in **all** the files |
| `the Id must start with a lowercase letter` | `CPU-1` is wrong, `cpu_1` is right |
| `Expression is not supported` | Use `MetricStat`, and do the math in Prometheus |
| `MetricStat.Stat is missing` | Add the field. The same for the other fields in this message |
| `are the same metric` | Two queries have the same namespace, metric, statistic and dimensions. Remove one |
| `the limit is 500` | Use [more than one exporter](deployment.md#-more-than-one-exporter) |
| `reading metrics file …: no such file` | The path is relative to the folder where you run it. In a container, it is the path **inside** it |
| `address already in use` | Another program has the port. Change it with `--port` |
| `unknown flag` | See the flags with `--help`. For example it is `--port`, not `--serverPort` |

⚠️ `server file not found` is only a warning: the exporter continues with the flags and environment variables.

## 🔐 `aws_cloudwatch_exporter_up` is 0

The log has a line `getting AWS CloudWatch metrics` with the reason.

| Message | What to do |
|---|---|
| `Missing Region` | Set `AWS_REGION` |
| `failed to refresh cached credentials` | It did not find credentials. See [where they come from](aws-credentials.md#%EF%B8%8F-where-the-credentials-come-from) |
| `InvalidClientTokenId` | The access key is wrong, or it was deleted |
| `ExpiredToken` | The temporary credentials expired. Use a role for a server |
| `AccessDenied` | The identity needs `cloudwatch:GetMetricData`. See the [policy](aws-credentials.md#-iam-policy) |
| `Throttling` | Too many requests in your account and region. Scrape less often |
| `context deadline exceeded` | CloudWatch did not answer on time. Check the network, or increase [`writeTimeout`](server.md#%EF%B8%8F-writetimeout) and `scrape_timeout` |

## 🕳️ The metric has no values

The log has `the metric has no values` with the `id`. Check, in this order:

1. 🌍 **The region.** CloudFront is only in `us-east-1`.
2. 🎯 **The dimensions.** They must be exactly the ones in CloudWatch, all of them:

   ```bash
   aws cloudwatch list-metrics --namespace AWS/RDS --metric-name CPUUtilization
   ```

3. 📏 **The unit.** Remove `Unit` from the query.
4. ⏱️ **The time.** Some metrics arrive late or only sometimes. S3 publishes the size of the buckets once a day, and
   services without activity publish nothing. Look further back:

   ```bash
   aws_cloudwatch_exporter metrics get --metricsFiles metrics.yaml --metricTimeWindow 48h
   ```

   If there are values now, increase [`metricTimeWindow`](server.md#-application) in the server.

## 📈 The metric is in `/metrics`, but not in Prometheus

| What you see | Why |
|---|---|
| 👻 The graph is empty or has gaps | `scrape_interval` is longer than the 5 minutes Prometheus looks back, or you have a version before 0.1.2 |
| 📉 A `Sum` much lower than in AWS | A version before 0.1.2. [Update it](prometheus.md#-which-value-you-get) |
| 🕐 The graph is some minutes behind AWS | It is normal: the exporter waits until [the period finishes](prometheus.md#-which-value-you-get) |
| ⏱️ `context deadline exceeded` in the targets page | `scrape_timeout` is too short. Its default is 10s |
| 🔀 The values are not the ones of the AWS console | Compare the same statistic **and** the same period |

## 🐳 In a container

| What you see | Why |
|---|---|
| 🔌 `connection refused` or an empty reply | It needs `--address 0.0.0.0` |
| 🔒 `permission denied` in a file | The user in the container is `nobody`. Give it permission to read the file, or see [how to use your `~/.aws`](deployment.md#-containers) |
| 💔 The container is `unhealthy`, but it works | You changed the port. Add `-e PORT=<port>` |

## 🆘 Still not working?

[Open an issue](https://github.com/slashdevops/aws_cloudwatch_exporter/issues) with the output of
`aws_cloudwatch_exporter version --extended`, your metrics file and the log with `--debug`. Remove the names and account
numbers you do not want to publish.
