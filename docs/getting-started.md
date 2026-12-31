# 🚀 Getting started

In this tutorial you will see a CloudWatch metric in Prometheus, running both on your machine.

**You need:**

- 🐳 Docker or Podman, with Compose
- 🔐 AWS credentials with the permission `cloudwatch:GetMetricData`, see [AWS credentials](aws-credentials.md)

> [!NOTE]
> 💸 With one metric and a scrape per minute, this costs less than $0.01 for several hours. Stop it when you finish.

## 1️⃣ Choose a metric

Create a new folder, and in it the file `metrics.yaml`. This example is the CPU of an Auto Scaling group.
Change `my-asg` to the name of yours:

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

No Auto Scaling groups? There are [examples of other services](metrics.md#-examples-by-service). To see the metrics
your account has, with their exact dimensions:

```bash
aws cloudwatch list-metrics --namespace AWS/Lambda
```

## 2️⃣ Prepare the credentials

The containers of this tutorial read the credentials from environment variables. If you use a profile or SSO, the
AWS CLI converts it:

```bash
export AWS_REGION=eu-west-1
eval "$(aws configure export-credentials --profile my-profile --format env)"
```

## 3️⃣ Test the file

`metrics display` shows the metrics you will have in Prometheus. It does not call AWS, so it is free:

```bash
docker run --rm -v "$PWD/metrics.yaml:/config/metrics.yaml:ro" \
    slashdevops/aws-cloudwatch-exporter:latest \
    metrics display --metricsFiles /config/metrics.yaml
```

`metrics get` requests the values to AWS once:

```bash
docker run --rm -v "$PWD/metrics.yaml:/config/metrics.yaml:ro" \
    -e AWS_REGION -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_SESSION_TOKEN \
    slashdevops/aws-cloudwatch-exporter:latest \
    metrics get --metricsFiles /config/metrics.yaml
```

```yaml
messages: []
metricdataresults:
- id: asg_cpu
  label: aws_ec_2_cpu_utilization_average
  messages: []
  statuscode: Complete
  timestamps:
  - 2026-12-31T14:05:00Z
  - 2026-12-31T14:00:00Z
  - 2026-12-31T13:55:00Z
  values:
  - 10.5
  - 10
  - 15.5
```

✅ There are values: continue.
❌ `values: []`: the name, the dimensions or the region are not right. See
[The metric has no values](troubleshooting.md#%EF%B8%8F-the-metric-has-no-values).

## 4️⃣ Configure Prometheus

Create `prometheus.yml` in the same folder:

```yaml
scrape_configs:
  - job_name: aws_cloudwatch
    scrape_interval: 1m
    scrape_timeout: 30s
    honor_timestamps: false
    static_configs:
      - targets: ["exporter:9690"]
```

`honor_timestamps: false` is important, [Prometheus](prometheus.md#-why-honor_timestamps-false) explains why.

## 5️⃣ Start everything

Create `compose.yaml`:

```yaml
services:
  exporter:
    image: docker.io/slashdevops/aws-cloudwatch-exporter:latest
    command: server start --address 0.0.0.0 --metricsFiles /config/metrics.yaml
    environment:
      - AWS_REGION
      - AWS_ACCESS_KEY_ID
      - AWS_SECRET_ACCESS_KEY
      - AWS_SESSION_TOKEN
    volumes:
      - ./metrics.yaml:/config/metrics.yaml:ro
    ports:
      - "127.0.0.1:9690:9690"

  prometheus:
    image: docker.io/prom/prometheus:latest
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml:ro
    ports:
      - "127.0.0.1:9090:9090"
```

```bash
docker compose up -d
```

## 6️⃣ See the metric

Wait a minute and open <http://localhost:9090>. Write this query and select the **Graph** tab:

```promql
aws_ec_2_cpu_utilization_average
```

Nothing there? Check that the exporter reaches AWS. This has to be `1`:

```promql
aws_cloudwatch_exporter_up
```

If it is `0`, the reason is in `docker compose logs exporter`.

## 7️⃣ Clean up

```bash
docker compose down
```

## ⏭️ Next steps

- 📝 Add more metrics: [Metrics files](metrics.md)
- 💸 Calculate the cost of your metrics: [Costs and limits](cost.md)
- 🚢 Run it for real: [Deployment](deployment.md)
- 🚨 Create alerts: [Prometheus](prometheus.md#-alerts)
