# 📝 Metrics files

The metrics files say what to request to CloudWatch. They have the same fields as
[MetricDataQuery](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_MetricDataQuery.html)
in the AWS API, in YAML or JSON.

```yaml
MetricDataQueries:
  - Id: asg_cpu                          # 🆔 yours, unique in all the files
    MetricStat:
      Metric:
        Namespace: AWS/EC2               # ☁️ the AWS service
        MetricName: CPUUtilization
        Dimensions:                      # 🎯 which resource
          - Name: AutoScalingGroupName
            Value: my-asg
      Stat: Average                      # 📊 how to summarize each period
      Period: 300                        # ⏱️ optional, in seconds
```

## 🧾 Fields

| Field | Required | Description |
|---|---|---|
| `Id` | ✅ | Starts with a lowercase letter, and has only letters, numbers and `_`. It cannot be repeated, not even in different files. |
| `Metric.Namespace` | ✅ | The [AWS services and their namespaces](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/aws-services-cloudwatch-metrics.html), or your own. |
| `Metric.MetricName` | ✅ | The name of the metric in CloudWatch. |
| `Metric.Dimensions` | | A list of `Name` and `Value`. CloudWatch needs **exactly** the dimensions of the metric: with one missing, there are no values. |
| `Stat` | ✅ | See [Statistics](#-statistics). |
| `Period` | | Seconds of each value, a multiple of 60 for the metrics of AWS. The default is [`metricStatPeriod`](server.md#-application), 5 minutes. |
| `Unit` | | Better without it. With a unit that is not the one of the data, there are no values. |

❌ **Not supported:** `Expression` (metric math and Metrics Insights) and `AccountId` (cross-account). For math, use
[PromQL](prometheus.md#-queries).

## 🔎 Find the metrics

The AWS CLI lists the metrics, with the exact names and dimensions:

```bash
aws cloudwatch list-metrics --namespace AWS/ApplicationELB --metric-name RequestCount
```

## 🏷️ Names in Prometheus

The name is the namespace, the metric and the statistic, in *snake_case*. The dimensions are labels.

| Namespace | MetricName | Stat | Name in Prometheus |
|---|---|---|---|
| `AWS/EC2` | `CPUUtilization` | `Average` | `aws_ec_2_cpu_utilization_average` |
| `AWS/Lambda` | `Errors` | `Sum` | `aws_lambda_errors_sum` |
| `AWS/ApplicationELB` | `TargetResponseTime` | `p99.9` | `aws_application_elb_target_response_time_p_99_9` |
| `AWS/CloudFront` | `4xxErrorRate` | `Average` | `aws_cloud_front_4_xx_error_rate_average` |
| `AWS/ApplicationELB` | `HTTPCode_Target_5XX_Count` | `Sum` | `aws_application_elb_http_code___target___5_xx___count_sum` |
| `CWAgent` | `mem_used_percent` | `Average` | `cw_agent_mem___used___percent_average` |

⚠️ Each `_` in the CloudWatch name becomes `___`. You do not have to guess: this shows the names, without calling AWS.

```bash
aws_cloudwatch_exporter metrics display --metricsFiles metrics.yaml
```

### 🔀 The same metric for several resources

It is one name with a different label for each resource, even when the dimensions are different:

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
  - Id: bastion_cpu
    MetricStat:
      Metric:
        Namespace: AWS/EC2
        MetricName: CPUUtilization
        Dimensions:
          - Name: InstanceId
            Value: i-0123456789abcdef0
      Stat: Average
```

```text
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="my-asg",InstanceId=""} 10.9
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="",InstanceId="i-0123456789abcdef0"} 20.9
```

For Prometheus an empty label is the same as no label. Two queries with the same namespace, metric, statistic
**and** dimensions are an error, although the period is different.

## 📊 Statistics

| Stat | What it is |
|---|---|
| `Average`, `Minimum`, `Maximum` | Of the values in the period |
| `Sum` | Total of the period. ⚠️ Read [the note about `Sum`](prometheus.md#-sum-and-samplecount) |
| `SampleCount` | Number of values. ⚠️ The same note applies |
| `p50`, `p95`, `p99.9` | Percentiles |
| `tm90`, `TM(2%:98%)` | Trimmed means, without the extreme values |

There are [more statistics](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/Statistics-definitions.html).
The documentation of each AWS service says which ones make sense for each metric.

## 🗂️ Several files

Repeat the flag, for example with a file per team or per service:

```bash
aws_cloudwatch_exporter server start \
    --metricsFiles /etc/exporter/databases.yaml \
    --metricsFiles /etc/exporter/queues.yaml
```

All the files together can have up to **500** queries. For more, run
[several exporters](deployment.md#-more-than-one-exporter).

🔄 The exporter reads the files only when it starts. Restart it after a change.

## 🧰 Examples by service

Each block is an item of `MetricDataQueries`. Change the values of the dimensions to yours.

<details>
<summary>⚖️ <b>Application Load Balancer</b> - slow responses and errors</summary>

```yaml
MetricDataQueries:
  - Id: alb_latency_p99
    MetricStat:
      Metric:
        Namespace: AWS/ApplicationELB
        MetricName: TargetResponseTime
        Dimensions:
          - Name: LoadBalancer             # the end of its ARN
            Value: app/my-alb/50dc6c495c0c9188
      Stat: p99
      Period: 60
  - Id: alb_errors
    MetricStat:
      Metric:
        Namespace: AWS/ApplicationELB
        MetricName: HTTPCode_Target_5XX_Count
        Dimensions:
          - Name: LoadBalancer
            Value: app/my-alb/50dc6c495c0c9188
      Stat: Sum
      Period: 60
```

</details>

<details>
<summary>🗄️ <b>RDS</b> - CPU and free space</summary>

```yaml
MetricDataQueries:
  - Id: db_cpu
    MetricStat:
      Metric:
        Namespace: AWS/RDS
        MetricName: CPUUtilization
        Dimensions:
          - Name: DBInstanceIdentifier
            Value: my-database
      Stat: Average
      Period: 60
  - Id: db_free_storage
    MetricStat:
      Metric:
        Namespace: AWS/RDS
        MetricName: FreeStorageSpace
        Dimensions:
          - Name: DBInstanceIdentifier
            Value: my-database
      Stat: Minimum
```

</details>

<details>
<summary>📬 <b>SQS</b> - messages waiting and their age</summary>

```yaml
MetricDataQueries:
  - Id: queue_messages
    MetricStat:
      Metric:
        Namespace: AWS/SQS
        MetricName: ApproximateNumberOfMessagesVisible
        Dimensions:
          - Name: QueueName
            Value: my-queue
      Stat: Maximum
      Period: 60
  - Id: queue_age
    MetricStat:
      Metric:
        Namespace: AWS/SQS
        MetricName: ApproximateAgeOfOldestMessage
        Dimensions:
          - Name: QueueName
            Value: my-queue
      Stat: Maximum
      Period: 60
```

</details>

<details>
<summary>⚡ <b>Lambda</b> - duration and concurrency</summary>

```yaml
MetricDataQueries:
  - Id: lambda_duration_p95
    MetricStat:
      Metric:
        Namespace: AWS/Lambda
        MetricName: Duration
        Dimensions:
          - Name: FunctionName
            Value: my-function
      Stat: p95
      Period: 60
  - Id: lambda_concurrency
    MetricStat:
      Metric:
        Namespace: AWS/Lambda
        MetricName: ConcurrentExecutions
        Dimensions:
          - Name: FunctionName
            Value: my-function
      Stat: Maximum
      Period: 60
```

</details>

<details>
<summary>🌍 <b>CloudFront</b> - error rate</summary>

CloudFront is global, and its metrics are only in the region `us-east-1`. Start an exporter with
`AWS_REGION=us-east-1` for them. The dimension `Region` is always `Global`.

```yaml
MetricDataQueries:
  - Id: cdn_errors
    MetricStat:
      Metric:
        Namespace: AWS/CloudFront
        MetricName: 5xxErrorRate
        Dimensions:
          - Name: DistributionId
            Value: E1ABCDEFGHIJKL
          - Name: Region
            Value: Global
      Stat: Average
```

</details>

## 🔗 Links

- [AWS services that publish metrics](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/aws-services-cloudwatch-metrics.html)
- [CloudWatch concepts](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch_concepts.html)
- [GetMetricData](https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html)
