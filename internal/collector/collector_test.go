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
)

type mockGetMetricDataAPI func(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)

func (m mockGetMetricDataAPI) GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return m(ctx, params, optFns...)
}

func TestCollect(t *testing.T) {
	now := time.Date(2020, 5, 10, 11, 6, 25, 0, time.UTC)
	newest, oldest := now.Add(-time.Minute), now.Add(-6*time.Minute)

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
aws_ec_2_cpu_utilization_average{AutoScalingGroupName="my-asg"} 42.5 1589108725000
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
				if want := time.Date(2020, 5, 10, 11, 15, 0, 0, time.UTC); !params.EndTime.Equal(want) {
					t.Errorf("end: got %v, want %v", params.EndTime, want)
				}
				return tc.out, tc.err
			})

			var log bytes.Buffer
			c := newTestCollector(api, now, &log)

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
	c := newTestCollector(api, time.Now(), new(bytes.Buffer))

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

func newTestCollector(api metrics.GetMetricDataAPI, now time.Time, log *bytes.Buffer) *Collector {
	var q config.MetricDataQuery
	q.ID = "m1"
	q.MetricStat.Stat = "Average"
	q.MetricStat.Metric.Namespace = "AWS/EC2"
	q.MetricStat.Metric.MetricName = "CPUUtilization"
	q.MetricStat.Metric.Dimensions = append(q.MetricStat.Metric.Dimensions, struct {
		Name  string `mapstructure:"Name" json:"Name" yaml:"Name"`
		Value string `mapstructure:"Value" json:"Value" yaml:"Value"`
	}{"AutoScalingGroupName", "my-asg"})

	return New(
		Config{
			Name: "test", Version: "v1", Revision: "abc", Branch: "main", GoVersion: "go1",
			Period: 5 * time.Minute, TimeWindow: 10 * time.Minute,
		},
		metrics.NewQueries([]config.MetricDataQuery{q}), api,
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
