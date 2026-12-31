# 📈 Prometheus

## 🔧 Scrape configuration

```yaml
scrape_configs:
  - job_name: aws_cloudwatch
    scrape_interval: 1m
    scrape_timeout: 30s
    honor_timestamps: false
    static_configs:
      - targets: ["localhost:9690"]
```

| Option | Why |
|---|---|
| `scrape_interval` | 💸 It decides the cost, see [Costs and limits](cost.md). A shorter interval than the period of the metrics only repeats values. |
| `scrape_timeout` | ⏱️ The default, 10s, can be too short for CloudWatch. Do not make it shorter than [`writeTimeout`](server.md#%EF%B8%8F-writetimeout). |
| `honor_timestamps` | 🕐 Without `false` you lose data. The next section explains it. |

## 🕐 Why `honor_timestamps: false`

CloudWatch values are from some minutes ago, and the exporter sends each one with its original time. By default
Prometheus stores them with that time, and this has two problems:

1. 👻 **Metrics that disappear.** A query only sees the values of the last 5 minutes. When the newest value in
   CloudWatch is older than that, the metric exists but the graph is empty.
2. 📉 **Wrong totals.** The newest period may not have finished. Prometheus keeps the first value it receives for each
   time and discards the next ones, which were more complete.

With `honor_timestamps: false` Prometheus uses the time of the scrape. The cost is that the graphs are some minutes
to the right of the graphs in AWS.

If you prefer the original times, use `last_over_time` in the queries, with a range that covers the delay. It solves
the first problem, but not the second:

```promql
last_over_time(aws_ec_2_cpu_utilization_average[15m])
```

## ➕ `Sum` and `SampleCount`

> [!WARNING]
> ⚠️ **Known limitation.** The exporter sends the value of the newest period, which is usually still in progress. A
> `Sum` starts each period near zero and grows until the period ends. `SampleCount` does the same.

For example, with a real total of 60 requests per minute and a scrape every 10 seconds, Prometheus stores:

| | Values stored |
|---|---|
| ✅ `honor_timestamps: false` | 5, 15, 25, 35, 45, 55, 5, 15, 25… |
| ❌ `honor_timestamps: true` | 2, 2, 2… |

With `honor_timestamps: false`, take the maximum of a time longer than the period. The result is approximate, and
closer to the real total with more scrapes in each period:

```promql
max_over_time(aws_application_elb_request_count_sum[10m])
```

🚫 Do not use `rate()` or `increase()`: these metrics are gauges, not counters.

`Average`, `Minimum`, `Maximum` and the percentiles do not grow this way. During the period they are calculated with
the data received so far.

## 🔍 Queries

A label selects the resource, with the name of the dimension:

```promql
aws_rds_cpu_utilization_average{DBInstanceIdentifier="my-database"}
```

The names have the characters that Prometheus accepts. To know the name of a metric, use
[`metrics display`](metrics.md#%EF%B8%8F-names-in-prometheus).

## 🚨 Alerts

```yaml
groups:
  - name: aws_cloudwatch_exporter
    rules:
      - alert: CloudWatchExporterDown
        expr: up{job="aws_cloudwatch"} == 0
        for: 5m
        annotations:
          summary: Prometheus cannot reach the CloudWatch exporter

      - alert: CloudWatchRequestsFail
        expr: aws_cloudwatch_exporter_up == 0
        for: 5m
        annotations:
          summary: The exporter works, but AWS CloudWatch does not answer it
          description: Check the credentials, the region and the log of the exporter.

      - alert: CloudWatchMetricsWithoutValues
        expr: delta(aws_cloudwatch_exporter_collector_metrics_scrapes_empty_total[15m]) > 0
        for: 30m
        annotations:
          summary: Some of the metrics have no values in CloudWatch
          description: The log of the exporter says which ones.

  - name: aws
    rules:
      - alert: DatabaseCPUHigh
        expr: aws_rds_cpu_utilization_average > 80
        for: 15m
        annotations:
          summary: "The CPU of {{ $labels.DBInstanceIdentifier }} is {{ $value }}%"
```

`up` and `aws_cloudwatch_exporter_up` are different: the first one is `1` when Prometheus reaches the exporter, and
the second one when the exporter reaches AWS. You need both.

## 🩺 Metrics of the exporter

All of them start with `aws_cloudwatch_exporter_`.

| Metric | Type | Description |
|---|---|---|
| `up` | gauge | 💚 `1` if the last request to CloudWatch worked |
| `metrics_total` | gauge | 🔢 Metrics defined in the metrics files |
| `scrapes_success_total` | counter | ✅ Requests that worked |
| `collector_scrapes_errors_total` | counter | ❌ Requests that failed |
| `collector_scrapes_messages_total` | counter | 💬 Requests that CloudWatch answered with a message, which is in the log |
| `collector_metrics_scrapes_success_total` | gauge | ✅ Metrics received |
| `collector_metrics_scrapes_empty_total` | gauge | 🕳️ Metrics without values |
| `collector_metrics_scrapes_errors_total` | gauge | ❌ Metrics that failed |
| `collector_metrics_scrapes_messages_total` | gauge | 💬 Metrics with a message, which is in the log |
| `build_info` | gauge | 🏷️ Always `1`. The version is in its labels |

The four `collector_metrics_*` are totals since the exporter started, although their type is gauge.

There are also metrics of Go (`go_*`), of the process (`process_*`) and of the `/metrics` endpoint (`promhttp_*`).
