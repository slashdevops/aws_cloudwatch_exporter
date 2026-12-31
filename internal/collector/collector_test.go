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
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/prometheus/common/expfmt"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
	"go.yaml.in/yaml/v4"
)

type mockGetMetricDataAPI func(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)

func (m mockGetMetricDataAPI) GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return m(ctx, params, optFns...)
}

func TestCollect(t *testing.T) {
	now := time.Date(2020, 5, 10, 11, 6, 25, 0, time.UTC)
	newest, oldest := now.Add(-6*time.Minute), now.Add(-11*time.Minute)

	testCases := []struct {
		name    string
		out     *cloudwatch.GetMetricDataOutput
		err     error
		want    string   // the metrics which are not zero
		wantLog []string // fragments
	}{
		{
			name: "newest value",
			out: &cloudwatch.GetMetricDataOutput{MetricDataResults: []types.MetricDataResult{{
				Id: aws.String("m1"), StatusCode: types.StatusCodeComplete,
				Timestamps: []time.Time{newest, oldest}, Values: []float64{42.5, 10},
			}}},
			want: `
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="my-asg"} 42.5
test_build_info{branch="main",goversion="go1",revision="abc",version="v1"} 1
test_collector_metrics_scrapes_success_total 1
test_metrics_total 1
test_scrapes_success_total 1
test_up 1
`,
		},
		{
			name: "request fails",
			err:  errors.New("access denied"),
			want: `
test_build_info{branch="main",goversion="go1",revision="abc",version="v1"} 1
test_collector_scrapes_errors_total 1
test_metrics_total 1
`,
			wantLog: []string{"level=ERROR", "access denied"},
		},
		{
			name: "messages and no values",
			out: &cloudwatch.GetMetricDataOutput{
				Messages: []types.MessageData{{Value: aws.String("request message")}},
				MetricDataResults: []types.MetricDataResult{{
					Id: aws.String("m1"), StatusCode: types.StatusCodeComplete,
					Messages: []types.MessageData{{Value: aws.String("metric message")}},
				}},
			},
			want: `
test_build_info{branch="main",goversion="go1",revision="abc",version="v1"} 1
test_collector_metrics_scrapes_empty_total 1
test_collector_metrics_scrapes_messages_total 1
test_collector_scrapes_messages_total 1
test_metrics_total 1
test_scrapes_success_total 1
test_up 1
`,
			wantLog: []string{"request message", "metric message", "no values"},
		},
		{
			name: "internal error and unknown metric",
			out: &cloudwatch.GetMetricDataOutput{MetricDataResults: []types.MetricDataResult{
				{Id: aws.String("m1"), StatusCode: types.StatusCodeInternalError},
				{
					Id: aws.String("unknown"), StatusCode: types.StatusCodeComplete,
					Timestamps: []time.Time{newest}, Values: []float64{1},
				},
			}},
			want: `
test_build_info{branch="main",goversion="go1",revision="abc",version="v1"} 1
test_collector_metrics_scrapes_errors_total 2
test_metrics_total 1
test_scrapes_success_total 1
test_up 1
`,
			wantLog: []string{"id=m1", "id=unknown"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			api := mockGetMetricDataAPI(func(ctx context.Context, params *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
				if _, ok := ctx.Deadline(); !ok {
					t.Error("the request has no deadline")
				}
				if want := time.Date(2020, 5, 10, 10, 55, 0, 0, time.UTC); !params.StartTime.Equal(want) {
					t.Errorf("start: got %v, want %v", params.StartTime, want)
				}
				if want := time.Date(2020, 5, 10, 11, 5, 0, 0, time.UTC); !params.EndTime.Equal(want) {
					t.Errorf("end: got %v, want %v", params.EndTime, want)
				}
				return tc.out, tc.err
			})

			var log bytes.Buffer
			c := newTestCollector(t, api, now, &log)

			registry := prometheus.NewPedanticRegistry()
			if err := registry.Register(c); err != nil {
				t.Fatal(err)
			}
			families, err := registry.Gather()
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			for _, family := range families {
				if _, err := expfmt.MetricFamilyToText(&text, family); err != nil {
					t.Fatal(err)
				}
			}
			if got, want := notZero(text.String()), strings.TrimSpace(tc.want); got != want {
				t.Errorf("metrics:\n%s\n\nwant:\n%s", got, want)
			}
			for _, want := range tc.wantLog {
				if !strings.Contains(log.String(), want) {
					t.Errorf("%q is not in the log:\n%s", want, log.String())
				}
			}
		})
	}
}

// The counters accumulate, and up follows the last scrape.
func TestCollectRecovers(t *testing.T) {
	err := errors.New("throttled")
	api := mockGetMetricDataAPI(func(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
		return &cloudwatch.GetMetricDataOutput{}, err
	})
	c := newTestCollector(t, api, time.Now(), new(bytes.Buffer))

	testutil.CollectAndCount(c)
	if up := testutil.ToFloat64(c.own.Up); up != 0 {
		t.Errorf("up after an error: got %v, want 0", up)
	}

	err = nil
	testutil.CollectAndCount(c)
	if up := testutil.ToFloat64(c.own.Up); up != 1 {
		t.Errorf("up after recovering: got %v, want 1", up)
	}
	if n := testutil.ToFloat64(c.own.ScrapesErrors); n != 1 {
		t.Errorf("scrapes with errors: got %v, want 1", n)
	}
}

func newTestCollector(t *testing.T, api metrics.GetMetricDataAPI, now time.Time, log *bytes.Buffer) *Collector {
	t.Helper()
	var q config.MetricDataQuery
	q.ID = "m1"
	q.MetricStat.Stat = "Average"
	q.MetricStat.Metric.Namespace = "AWS/EC2"
	q.MetricStat.Metric.MetricName = "CPUUtilization"
	q.MetricStat.Metric.Dimensions = append(q.MetricStat.Metric.Dimensions, struct {
		Name  string `mapstructure:"Name" json:"Name" yaml:"Name"`
		Value string `mapstructure:"Value" json:"Value" yaml:"Value"`
	}{"AutoScalingGroupName", "my-asg"})

	queries, err := metrics.NewQueries([]config.MetricDataQuery{q})
	if err != nil {
		t.Fatal(err)
	}

	return New(
		Config{
			Name: "test", Version: "v1", Revision: "abc", Branch: "main", GoVersion: "go1",
			Period: 5 * time.Minute, TimeWindow: 10 * time.Minute, Timeout: time.Minute,
		},
		queries, api,
		func() time.Time { return now },
		slog.New(slog.NewTextHandler(log, nil)),
	)
}

// notZero returns the lines of the metrics with a value.
func notZero(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasSuffix(line, " 0") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// The same metric with different dimensions was rejected by Prometheus.
func TestCollectSameMetricDifferentDimensions(t *testing.T) {
	var conf config.MetricDataQueriesConf
	err := yaml.Load([]byte(`
MetricDataQueries:
  - Id: m1
    MetricStat:
      Metric: {Namespace: AWS/EC2, MetricName: CPUUtilization, Dimensions: [{Name: InstanceId, Value: i-1}]}
      Stat: Average
  - Id: m2
    MetricStat:
      Metric: {Namespace: AWS/EC2, MetricName: CPUUtilization, Dimensions: [{Name: AutoScalingGroupName, Value: asg}]}
      Stat: Average
`), &conf)
	if err != nil {
		t.Fatal(err)
	}
	queries, err := metrics.NewQueries(conf.MetricDataQueries)
	if err != nil {
		t.Fatal(err)
	}

	now := time.UnixMilli(1000)
	api := mockGetMetricDataAPI(func(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
		return &cloudwatch.GetMetricDataOutput{MetricDataResults: []types.MetricDataResult{
			{Id: aws.String("m1"), Timestamps: []time.Time{now}, Values: []float64{1}},
			{Id: aws.String("m2"), Timestamps: []time.Time{now}, Values: []float64{2}},
		}}, nil
	})
	c := New(Config{Name: "test", Period: time.Minute, TimeWindow: time.Minute, Timeout: time.Minute},
		queries, api, time.Now, slog.New(slog.DiscardHandler))

	want := strings.NewReader(`
# HELP aws_ec_2_cpu_utilization_average aws_ec_2_cpu_utilization_average represent the AWS CloudWatch Metric: AWS/EC2 --> CPUUtilization, Statistic: Average
# TYPE aws_ec_2_cpu_utilization_average gauge
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="",InstanceId="i-1"} 1
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="asg",InstanceId=""} 2
`)
	if err := testutil.CollectAndCompare(c, want, "aws_ec_2_cpu_utilization_average"); err != nil {
		t.Error(err)
	}
}

// CloudWatch also answers with the period in progress, whose Sum is not the
// total yet. Each query has its own period.
func TestCollectOnlyFinishedPeriods(t *testing.T) {
	now := time.Date(2020, 5, 10, 11, 6, 25, 0, time.UTC)
	at := func(hour, minute int) time.Time { return time.Date(2020, 5, 10, hour, minute, 0, 0, time.UTC) }

	var conf config.MetricDataQueriesConf
	err := yaml.Load([]byte(`
MetricDataQueries:
  - Id: minute
    MetricStat: {Metric: {Namespace: AWS/Lambda, MetricName: Errors}, Stat: Sum, Period: 60}
  - Id: five
    MetricStat: {Metric: {Namespace: AWS/Lambda, MetricName: Invocations}, Stat: Sum}
  - Id: hour
    MetricStat: {Metric: {Namespace: AWS/Lambda, MetricName: Throttles}, Stat: Sum, Period: 3600}
  - Id: started
    MetricStat: {Metric: {Namespace: AWS/Lambda, MetricName: Duration}, Stat: Sum}
`), &conf)
	if err != nil {
		t.Fatal(err)
	}
	queries, err := metrics.NewQueries(conf.MetricDataQueries)
	if err != nil {
		t.Fatal(err)
	}

	api := mockGetMetricDataAPI(func(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
		if in.StartTime.After(at(10, 0)) {
			t.Errorf("start is %v, the last finished hour is not in the request", in.StartTime)
		}
		return &cloudwatch.GetMetricDataOutput{MetricDataResults: []types.MetricDataResult{
			{Id: aws.String("minute"), Timestamps: []time.Time{at(11, 6), at(11, 5), at(11, 4)}, Values: []float64{25, 60, 61}},
			{Id: aws.String("five"), Timestamps: []time.Time{at(11, 5), at(11, 0)}, Values: []float64{85, 300}},
			{Id: aws.String("hour"), Timestamps: []time.Time{at(11, 0), at(10, 0)}, Values: []float64{385, 3600}},
			{Id: aws.String("started"), Timestamps: []time.Time{at(11, 5)}, Values: []float64{85}},
		}}, nil
	})
	c := New(Config{Name: "test", Period: 5 * time.Minute, TimeWindow: 10 * time.Minute, Timeout: time.Minute},
		queries, api, func() time.Time { return now }, slog.New(slog.DiscardHandler))

	// Without the time of CloudWatch: it is too old for Prometheus
	want := `
# HELP aws_lambda_errors_sum aws_lambda_errors_sum represent the AWS CloudWatch Metric: AWS/Lambda --> Errors, Statistic: Sum
# TYPE aws_lambda_errors_sum gauge
aws_lambda_errors_sum 60
# HELP aws_lambda_invocations_sum aws_lambda_invocations_sum represent the AWS CloudWatch Metric: AWS/Lambda --> Invocations, Statistic: Sum
# TYPE aws_lambda_invocations_sum gauge
aws_lambda_invocations_sum 300
# HELP aws_lambda_throttles_sum aws_lambda_throttles_sum represent the AWS CloudWatch Metric: AWS/Lambda --> Throttles, Statistic: Sum
# TYPE aws_lambda_throttles_sum gauge
aws_lambda_throttles_sum 3600
# HELP test_collector_metrics_scrapes_empty_total The total number of metrics AWS CloudWatch API scraped with empty results.
# TYPE test_collector_metrics_scrapes_empty_total gauge
test_collector_metrics_scrapes_empty_total 1
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "aws_lambda_errors_sum", "aws_lambda_invocations_sum",
		"aws_lambda_throttles_sum", "aws_lambda_duration_sum", "test_collector_metrics_scrapes_empty_total"); err != nil {
		t.Error(err)
	}
}
