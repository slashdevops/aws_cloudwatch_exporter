# 📈 Prometheus

## 🔧 Scrape configuration

```yaml
scrape_configs:
  - job_name: aws_cloudwatch
    scrape_interval: 1m
    scrape_timeout: 30s
    static_configs:
      - targets: ["localhost:9690"]
```

| Option | Why |
|---|---|
| `scrape_interval` | 💸 It decides the cost, see [Costs and limits](cost.md). A shorter interval than the period of the metrics only repeats values. |
| `scrape_timeout` | ⏱️ The default, 10s, can be too short for CloudWatch. Do not make it shorter than [`writeTimeout`](server.md#%EF%B8%8F-writetimeout). |

## 🕐 Which value you get

For each metric, the exporter sends the value of the **last finished period**. It ignores the one in progress, because
its value is not final: a `Sum` starts near zero in each period.

With a period of 5 minutes, at 11:06 you get the value from 11:00 to 11:05, and it is the same until 11:10. So the graphs
are some minutes behind the ones in AWS. For more recent values, use a shorter [`Period`](metrics.md#-fields).

The value does not have the time of CloudWatch, and Prometheus stores it with the time of the scrape.

> [!NOTE]
> 📬 Some AWS services send their data late. In the first minutes after a period ends, a `Sum` can still grow until all the
> data has arrived. In an alert, `for: 5m` avoids most of the false alarms.

> [!IMPORTANT]
> ⬆️ Before the version 0.1.2 the exporter sent the period in progress, with the time of CloudWatch. The totals were too
> low, and some metrics disappeared from the graphs. If you have `honor_timestamps: false` because of it, you do not need
> it anymore.

## ➕ `Sum` and `SampleCount`

They are the total of **one** period, not a counter that always grows. Prometheus repeats the value in every scrape of
the period, so:

- 🚫 Do not use `rate()` or `increase()`. They are for counters.
- 🚫 Do not use `sum_over_time()`. It adds the same value many times.
- ✅ For a rate per second, divide by the seconds of the period. With a period of 60:

```promql
aws_application_elb_request_count_sum / 60
```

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
