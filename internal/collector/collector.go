/*
Copyright © 2020 Christian González Di Antonio christian@slashdevops.com

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package collector

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
)

// https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/aws-services-cloudwatch-metrics.html
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/using-metric-math.html#metric-math-syntax
// https://docs.aws.amazon.com/sdk-for-go/api/service/cloudwatch/#CloudWatch.GetMetricData
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html
// https://aws.amazon.com/premiumsupport/knowledge-center/cloudwatch-getmetricdata-api/
// https://aws.amazon.com/cloudwatch/pricing/

// Queries are the metrics to collect.
type Queries interface {
	GetMetricDataInput(now time.Time, period, window time.Duration) *cloudwatch.GetMetricDataInput
	Desc(id string) (*prometheus.Desc, bool)
	Descs() []*prometheus.Desc
}

// Config are the settings of the Collector.
type Config struct {
	// Name is the prefix of the metrics about the exporter itself
	Name string

	// Labels of the build_info metric
	Version   string
	Revision  string
	Branch    string
	GoVersion string

	// Period and TimeWindow select the data to request, see metrics.TimeRange
	Period     time.Duration
	TimeWindow time.Duration

	// Timeout limits one scrape: the wait for the one in progress, and the
	// requests to CloudWatch with their retries. It has to be shorter than the
	// time the server has to answer, or Prometheus gets nothing, not even up.
	Timeout time.Duration
}

// Collector requests metrics to CloudWatch every time Prometheus scrapes it.
// It implements prometheus.Collector.
type Collector struct {
	own     ownMetrics
	queries Queries
	api     metrics.GetMetricDataAPI
	now     func() time.Time
	logger  *slog.Logger
	conf    Config

	mutex sync.Mutex // one scrape at a time
}

// ownMetrics are the metrics about the exporter itself.
type ownMetrics struct {
	Up                     prometheus.Gauge
	Info                   prometheus.Gauge
	MetricsTotal           prometheus.Gauge
	ScrapesSuccess         prometheus.Counter
	ScrapesErrors          prometheus.Counter
	ScrapesMessages        prometheus.Counter
	MetricsScrapesSuccess  prometheus.Gauge
	MetricsScrapesErrors   prometheus.Gauge
	MetricsScrapesEmpty    prometheus.Gauge
	MetricsScrapesMessages prometheus.Gauge
}

func (m *ownMetrics) all() []prometheus.Metric {
	return []prometheus.Metric{
		m.Up,
		m.Info,
		m.MetricsTotal,
		m.ScrapesSuccess,
		m.ScrapesErrors,
		m.ScrapesMessages,
		m.MetricsScrapesSuccess,
		m.MetricsScrapesErrors,
		m.MetricsScrapesEmpty,
		m.MetricsScrapesMessages,
	}
}

// New returns a Collector of queries. now is the clock, time.Now outside of tests.
func New(conf Config, queries Queries, api metrics.GetMetricDataAPI, now func() time.Time, logger *slog.Logger) *Collector {
	return &Collector{
		conf:    conf,
		queries: queries,
		api:     api,
		now:     now,
		logger:  logger,
		own:     newOwnMetrics(conf),
	}
}

func newOwnMetrics(conf Config) ownMetrics {
	return ownMetrics{
		Up: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: conf.Name,
			Name:      "up",
			Help:      "Was the last scrape of " + conf.Name + " successful.",
		}),
		Info: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Name:      "build_info",
				Help: fmt.Sprintf(
					"A metric with a constant '1' value labeled by version, revision, branch, and goversion from which %s was built.",
					conf.Name,
				),
				ConstLabels: prometheus.Labels{
					"version":   conf.Version,
					"revision":  conf.Revision,
					"branch":    conf.Branch,
					"goversion": conf.GoVersion,
				},
			},
		),
		MetricsTotal: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Name:      "metrics_total",
				Help:      "The total number of metrics to be scraped and was defined as metrics queries files.",
			},
		),
		ScrapesSuccess: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: conf.Name,
				Name:      "scrapes_success_total",
				Help:      "The total number of times AWS CloudWatch API scraped for metrics with successful results.",
			},
		),
		ScrapesErrors: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "scrapes_errors_total",
				Help:      "The total number of times AWS CloudWatch API scraped for metrics with error results.",
			},
		),
		ScrapesMessages: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "scrapes_messages_total",
				Help:      "The total number of times AWS CloudWatch API scraped for metrics and we got some message results. (see exporter logs)",
			},
		),
		MetricsScrapesSuccess: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "metrics_scrapes_success_total",
				Help:      "The total number of metrics AWS CloudWatch API scraped with successful results.",
			},
		),
		MetricsScrapesErrors: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "metrics_scrapes_errors_total",
				Help:      "The total number of metrics AWS CloudWatch API scraped with errors results.",
			},
		),
		MetricsScrapesEmpty: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "metrics_scrapes_empty_total",
				Help:      "The total number of metrics AWS CloudWatch API scraped with empty results.",
			},
		),
		MetricsScrapesMessages: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: conf.Name,
				Subsystem: "collector",
				Name:      "metrics_scrapes_messages_total",
				Help:      "The total number of metrics AWS CloudWatch API scraped and we got some messages results. (see exporter logs)",
			},
		),
	}
}

// Describe implements prometheus.Collector.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, m := range c.own.all() {
		ch <- m.Desc()
	}
	for _, desc := range c.queries.Descs() {
		ch <- desc
	}
}

// Collect implements prometheus.Collector.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	// The interface of Prometheus has no context
	ctx, cancel := context.WithTimeout(context.Background(), c.conf.Timeout)
	defer cancel()

	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.own.Info.Set(1)
	c.scrape(ctx, ch)

	for _, m := range c.own.all() {
		ch <- m
	}
}

// scrape requests the metrics to CloudWatch and sends them to Prometheus.
func (c *Collector) scrape(ctx context.Context, ch chan<- prometheus.Metric) {
	now := c.now()
	input := c.queries.GetMetricDataInput(now, c.conf.Period, c.conf.TimeWindow)

	// number of metrics to be scraped, as defined in the metrics files
	c.own.MetricsTotal.Set(float64(len(input.MetricDataQueries)))

	data, err := metrics.Fetch(ctx, c.api, input)
	if err != nil {
		c.own.Up.Set(0)
		c.own.ScrapesErrors.Inc()
		c.logger.Error("getting AWS CloudWatch metrics", "error", err)

		return
	}
	c.own.Up.Set(1)
	c.own.ScrapesSuccess.Inc()

	if len(data.Messages) > 0 {
		c.own.ScrapesMessages.Inc()
		c.logger.Warn("AWS CloudWatch answered with messages", "messages", join(data.Messages))
	}

	periods := make(map[string]time.Duration, len(input.MetricDataQueries)) // by query id
	for _, q := range input.MetricDataQueries {
		periods[aws.ToString(q.Id)] = metrics.Period(q)
	}

	for _, result := range data.Results {
		if metric, ok := c.convert(result, periods[aws.ToString(result.Id)], now); ok {
			c.own.MetricsScrapesSuccess.Inc()
			ch <- metric
		}
	}
}

// convert returns the value of the last finished period of a result as a
// Prometheus metric, or false when there is none.
//
// The metric does not have the time of CloudWatch, so Prometheus uses the one of
// the scrape. The start of a finished period is often older than the 5 minutes
// Prometheus looks back, and the metric would not be in the graphs.
func (c *Collector) convert(result types.MetricDataResult, period time.Duration, now time.Time) (prometheus.Metric, bool) {
	id := aws.ToString(result.Id)
	logger := c.logger.With("id", id, "label", aws.ToString(result.Label))

	if result.StatusCode == types.StatusCodeInternalError {
		c.own.MetricsScrapesErrors.Inc()
		logger.Error("AWS CloudWatch failed to get the metric, check your metrics files")

		return nil, false
	}

	if len(result.Messages) > 0 {
		c.own.MetricsScrapesMessages.Inc()
		logger.Warn("AWS CloudWatch answered with messages for the metric, check your metrics files", "messages", join(result.Messages))
	}

	value, ok := metrics.Newest(result, period, now)
	if !ok {
		c.own.MetricsScrapesEmpty.Inc()
		logger.Warn("the metric has no values of a finished period, check your metrics files")

		return nil, false
	}

	desc, ok := c.queries.Desc(id)
	if !ok {
		c.own.MetricsScrapesErrors.Inc()
		logger.Error("AWS CloudWatch answered with a metric nobody asked for")

		return nil, false
	}

	metric, err := prometheus.NewConstMetric(desc, prometheus.GaugeValue, value)
	if err != nil {
		c.own.MetricsScrapesErrors.Inc()
		logger.Error("creating the Prometheus metric", "error", err)

		return nil, false
	}

	return metric, true
}

func join(messages []types.MessageData) string {
	values := make([]string, 0, len(messages))
	for _, m := range messages {
		values = append(values, aws.ToString(m.Value))
	}

	return strings.Join(values, ",")
}
