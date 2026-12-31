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
package metrics

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/camelcase"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
)

// Queries translates the queries of the metrics files to CloudWatch queries and
// to Prometheus metrics.
type Queries struct {
	descs   map[string]*prometheus.Desc // by query id
	queries []config.MetricDataQuery
}

// NewQueries returns an error when two queries are the same Prometheus metric.
func NewQueries(queries []config.MetricDataQuery) (*Queries, error) {
	// Prometheus needs the same labels in all the metrics with the same name.
	// The ones a query does not have are empty, which is the same as absent.
	names := make(map[string]prometheus.Labels)
	for _, q := range queries {
		name := metricName(q)
		if names[name] == nil {
			names[name] = make(prometheus.Labels)
		}
		for _, d := range q.MetricStat.Metric.Dimensions {
			names[name][d.Name] = ""
		}
	}

	var errs []error
	descs := make(map[string]*prometheus.Desc, len(queries))
	seen := make(map[string]string, len(queries)) // the id of each metric
	for _, q := range queries {
		desc := newDesc(q, names[metricName(q)])
		if id, ok := seen[desc.String()]; ok {
			errs = append(errs, fmt.Errorf("metrics queries %s and %s are the same metric: %s", id, q.ID, metricName(q)))
		}
		seen[desc.String()] = q.ID
		descs[q.ID] = desc
	}

	return &Queries{queries: queries, descs: descs}, errors.Join(errs...)
}

// GetMetricDataInput returns the request for the data of every query until now,
// see TimeRange. The period applies to the queries without their own.
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch_concepts.html
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html
func (q *Queries) GetMetricDataInput(now time.Time, period, window time.Duration) *cloudwatch.GetMetricDataInput {
	queries := make([]types.MetricDataQuery, 0, len(q.queries))
	for _, query := range q.queries {
		queries = append(queries, newMetricDataQuery(query, period))
	}
	start, end := TimeRange(now, window, queries)

	return &cloudwatch.GetMetricDataInput{
		StartTime:         aws.Time(start),
		EndTime:           aws.Time(end),
		MetricDataQueries: queries,
		ScanBy:            types.ScanByTimestampDescending, // Get the fresh data first
	}
}

// Desc returns the Prometheus description of the query with that id.
func (q *Queries) Desc(id string) (*prometheus.Desc, bool) {
	desc, ok := q.descs[id]
	return desc, ok
}

// Descs returns the Prometheus description of every query, in the order they
// were defined.
func (q *Queries) Descs() []*prometheus.Desc {
	descs := make([]*prometheus.Desc, 0, len(q.queries))
	for _, query := range q.queries {
		descs = append(descs, q.descs[query.ID])
	}

	return descs
}

func newMetricDataQuery(q config.MetricDataQuery, period time.Duration) types.MetricDataQuery {
	// CloudWatch needs the period in seconds
	seconds := int32(period / time.Second) //nolint:gosec // G115: 68 years fit
	if q.MetricStat.Period != 0 {
		seconds = q.MetricStat.Period
	}

	var dimensions []types.Dimension
	for _, d := range q.MetricStat.Metric.Dimensions {
		dimensions = append(dimensions, types.Dimension{
			Name:  aws.String(d.Name),
			Value: aws.String(d.Value),
		})
	}

	return types.MetricDataQuery{
		Id:    aws.String(q.ID),
		Label: aws.String(metricName(q)),
		MetricStat: &types.MetricStat{
			Metric: &types.Metric{
				Dimensions: dimensions,
				MetricName: aws.String(q.MetricStat.Metric.MetricName),
				Namespace:  aws.String(q.MetricStat.Metric.Namespace),
			},
			Period: aws.Int32(seconds),
			Stat:   aws.String(q.MetricStat.Stat),
			Unit:   types.StandardUnit(q.MetricStat.Unit), // not sent when empty
		},
		ReturnData: aws.Bool(true), // Return the timestamps and raw data values of this metric.
	}
}

// metricName returns the name in Prometheus of a CloudWatch metric, e.g.:
// AWS/EC2, CPUUtilization and Average is aws_ec_2_cpu_utilization_average
func metricName(q config.MetricDataQuery) string {
	return camelcase.ToSnake(q.MetricStat.Metric.Namespace) +
		"_" + camelcase.ToSnake(q.MetricStat.Metric.MetricName) +
		"_" + camelcase.ToSnake(q.MetricStat.Stat)
}

// newDesc returns the Prometheus metric of a query, with its dimensions as
// labels. The help has only what is common to all the metrics with that name,
// because Prometheus needs it to be the same.
func newDesc(q config.MetricDataQuery, labels prometheus.Labels) *prometheus.Desc {
	labels = maps.Clone(labels)
	for _, d := range q.MetricStat.Metric.Dimensions {
		labels[d.Name] = d.Value
	}

	name := metricName(q)
	help := fmt.Sprintf("%s represent the AWS CloudWatch Metric: %s --> %s, Statistic: %s",
		name, q.MetricStat.Metric.Namespace, q.MetricStat.Metric.MetricName, q.MetricStat.Stat)

	return prometheus.NewDesc(name, help, nil, labels)
}

// TimeRange returns the start and the end of the request. For the period of each
// query it covers the window, and at least two finished periods: the data of the
// last one may not have arrived yet.
//
//	now   2020-05-10T11:06:25Z with a period of 5m and a window of 10m
//	start 2020-05-10T10:55:00Z
//	end   2020-05-10T11:05:00Z
//
// With several periods, the end can be in the middle of the longest ones. See
// Newest.
//
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_MetricStat.html
func TimeRange(now time.Time, window time.Duration, queries []types.MetricDataQuery) (start, end time.Time) {
	for _, q := range queries {
		period := Period(q)
		current := now.Truncate(period) // the period in progress
		periods := max(2, (window+period-1)/period)

		if first := current.Add(-periods * period); start.IsZero() || first.Before(start) {
			start = first
		}
		if current.After(end) {
			end = current
		}
	}

	return start, end
}

// Period returns the period of a query of a GetMetricData request.
func Period(q types.MetricDataQuery) time.Duration {
	return time.Duration(aws.ToInt32(q.MetricStat.Period)) * time.Second
}

// Newest returns the value of the last period finished before now, or false when
// there is none. The value of a period in progress is not final: a Sum starts
// near zero in each period.
//
// The values of result are the newest first, as GetMetricDataInput asks for.
func Newest(result types.MetricDataResult, period time.Duration, now time.Time) (float64, bool) {
	for i, start := range result.Timestamps {
		if i < len(result.Values) && !start.Add(period).After(now) {
			return result.Values[i], true
		}
	}

	return 0, false
}
