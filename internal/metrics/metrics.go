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
	"fmt"
	"strings"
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
	queries []config.MetricDataQuery
	descs   map[string]*prometheus.Desc // by query id
}

func NewQueries(queries []config.MetricDataQuery) *Queries {
	descs := make(map[string]*prometheus.Desc, len(queries))
	for _, q := range queries {
		descs[q.ID] = newDesc(q)
	}

	return &Queries{queries: queries, descs: descs}
}

// GetMetricDataInput returns the request for the data of every query between
// start and end. The period applies to the queries without their own.
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch_concepts.html
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html
func (q *Queries) GetMetricDataInput(start, end time.Time, period time.Duration) *cloudwatch.GetMetricDataInput {
	queries := make([]types.MetricDataQuery, 0, len(q.queries))
	for _, query := range q.queries {
		queries = append(queries, newMetricDataQuery(query, period))
	}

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

// newDesc returns the Prometheus metric of a query, with its dimensions as labels.
func newDesc(q config.MetricDataQuery) *prometheus.Desc {
	labels := make(prometheus.Labels)
	var names []string
	for _, d := range q.MetricStat.Metric.Dimensions {
		labels[d.Name] = d.Value
		names = append(names, d.Name)
	}

	name := metricName(q)
	help := fmt.Sprintf("%s represent the AWS CloudWatch Metric: %s --> %s, Dimensions: [%s], Statistic: %s",
		name, q.MetricStat.Metric.Namespace, q.MetricStat.Metric.MetricName, strings.Join(names, ","), q.MetricStat.Stat)
	if q.MetricStat.Unit != "" {
		help += ", Unit: " + q.MetricStat.Unit
	}
	if q.MetricStat.Period > 0 {
		help += fmt.Sprintf(", Period: %ds", q.MetricStat.Period)
	}

	return prometheus.NewDesc(name, help, nil, labels)
}

// TimeRange returns the start and the end, both multiples of the period, of the
// window of time to request.
//
//	window     period        now
//	  ↓        ↓→  ←↓         ↓
//
// [(start)............................(end)] → time
//
// The start is the period of now minus the window, and the end is in the future:
//
//	now   2020-05-10T11:06:25Z with a period of 5m and a window of 10m
//	start 2020-05-10T10:55:00Z
//	end   2020-05-10T11:15:00Z
//
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_MetricStat.html
func TimeRange(now time.Time, period, window time.Duration) (start, end time.Time) {
	current := now.Truncate(period)
	return current.Add(-window), current.Add(2 * period)
}
