# 💸 Costs and limits

## 🧮 What AWS charges

AWS charges for each metric in each `GetMetricData` request, and these requests are
[never part of the free tier](https://aws.amazon.com/cloudwatch/pricing/). The price is about
[$0.01 for 1,000 metrics](https://aws.amazon.com/blogs/mt/identifying-resources-driving-amazon-cloudwatch-getmetricdata-charges-using-aws-cloudtrail/),
and it depends on the region.

```text
cost per month = metrics × scrapes per month × $0.01 / 1000
```

An estimation for 30 days, with one Prometheus:

| Metrics | Every 1 minute | Every 2 minutes | Every 5 minutes |
|---:|---:|---:|---:|
| 10 | $4.32 | $2.16 | $0.86 |
| 50 | $21.60 | $10.80 | $4.32 |
| 100 | $43.20 | $21.60 | $8.64 |
| 500 | $216.00 | $108.00 | $43.20 |

📌 Check the current price of your region in [CloudWatch pricing](https://aws.amazon.com/cloudwatch/pricing/).

## 🔁 What counts as a scrape

There is no cache. **Every** request to `/metrics` is a new request to AWS:

- 👯 Two Prometheus servers in high availability cost double
- 🌐 Opening `/metrics` in the browser also counts
- 🧪 So do the commands `metrics get` and `metrics collect`

🆓 `/health`, `/` and the command `metrics display` do not call AWS.

## 📉 Spend less

- ⏱️ **Scrape less often.** Many AWS metrics have a value every 5 minutes, and asking every 15 seconds costs 20 times
  more for the same data. With an interval of 5 minutes or more, use `last_over_time` in the queries, because
  Prometheus only looks at the last 5 minutes.
- ✂️ **Request only what you use** in a dashboard or in an alert.
- 🗂️ **Separate by urgency.** One exporter for the few metrics that need a value per minute, and another one, with a
  longer interval, for the rest.
- 📊 **Statistics of the same metric are cheaper.** AWS counts up to five statistics of one metric as one.

Set an [AWS budget](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html) with an
alert before you leave it running.

## 🚧 Limits

| Limit | Value | Of |
|---|---:|---|
| Metrics in an exporter | 500 | One `GetMetricData` request |
| Regions and accounts in an exporter | 1 | This exporter |
| Values per second, last 3 hours | 180,000 | [CloudWatch quotas](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch_limits.html), per account and region |

To go further, run [more than one exporter](deployment.md#-more-than-one-exporter).

## 🤔 Is this exporter for you?

✅ Yes, for a chosen set of metrics next to the rest of your Prometheus metrics.

🔄 For thousands of metrics, look at
[CloudWatch Metric Streams](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/CloudWatch-Metric-Streams.html).
AWS sends the metrics as they arrive, and recommends it to reduce these charges.
