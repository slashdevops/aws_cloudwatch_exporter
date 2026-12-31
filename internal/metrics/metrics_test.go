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
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
	"go.yaml.in/yaml/v4"
)

func parseQueries(t *testing.T, doc string) []config.MetricDataQuery {
	t.Helper()
	var c config.MetricDataQueriesConf
	if err := yaml.Load([]byte(doc), &c); err != nil {
		t.Fatal(err)
	}
	return c.MetricDataQueries
}

func newQueries(t *testing.T, queries []config.MetricDataQuery) *Queries {
	t.Helper()
	q, err := NewQueries(queries)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func date(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGetMetricDataInput(t *testing.T) {
	queries := newQueries(t, parseQueries(t, `
MetricDataQueries:
  - Id: m1
    MetricStat:
      Metric:
        Namespace: AWS/EC2
        MetricName: CPUUtilization
        Dimensions:
          - Name: AutoScalingGroupName
            Value: my-asg
      Stat: Average
      Unit: Percent
`))
	start, end := date(t, "2020-05-10T11:00:00Z"), date(t, "2020-05-10T11:10:00Z")

	got := queries.GetMetricDataInput(date(t, "2020-05-10T11:12:30Z"), 5*time.Minute, 10*time.Minute)

	want := &cloudwatch.GetMetricDataInput{
		StartTime: &start,
		EndTime:   &end,
		ScanBy:    types.ScanByTimestampDescending,
		MetricDataQueries: []types.MetricDataQuery{{
			Id:    aws.String("m1"),
			Label: aws.String("aws_ec_2_cpu_utilization_average"),
			MetricStat: &types.MetricStat{
				Metric: &types.Metric{
					Dimensions: []types.Dimension{{
						Name:  aws.String("AutoScalingGroupName"),
						Value: aws.String("my-asg"),
					}},
					MetricName: aws.String("CPUUtilization"),
					Namespace:  aws.String("AWS/EC2"),
				},
				Period: aws.Int32(300),
				Stat:   aws.String("Average"),
				Unit:   types.StandardUnitPercent,
			},
			ReturnData: aws.Bool(true),
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("\n got: %+v\nwant: %+v", got, want)
	}
}

func TestGetMetricDataInputPeriodOverride(t *testing.T) {
	conf := make([]config.MetricDataQuery, 3)
	for i, id := range []string{"m1", "m2", "m3"} {
		conf[i].ID = id
		conf[i].MetricStat.Metric.MetricName = id
	}
	conf[1].MetricStat.Period = 60

	got := newQueries(t, conf).GetMetricDataInput(time.Now(), 5*time.Minute, 10*time.Minute)

	// The override belongs to its own metric, not to the ones after it
	for i, want := range []int32{300, 60, 300} {
		if p := aws.ToInt32(got.MetricDataQueries[i].MetricStat.Period); p != want {
			t.Errorf("query %d: got period %d, want %d", i, p, want)
		}
	}
}

func TestDescs(t *testing.T) {
	queries := newQueries(t, parseQueries(t, `
MetricDataQueries:
  - Id: m2
    MetricStat:
      Metric:
        Namespace: AWS/DynamoDB
        MetricName: ProvisionedWriteCapacityUnits
        Dimensions:
          - {Name: TableName, Value: Player}
          - {Name: Region, Value: eu-west-1}
      Stat: Maximum
      Unit: Count
      Period: 60
  - Id: m1
    MetricStat:
      Metric: {Namespace: AWS/EC2, MetricName: CPUUtilization}
      Stat: Average
`))

	descs := queries.Descs()
	if len(descs) != 2 {
		t.Fatalf("got %d descriptions, want 2", len(descs))
	}

	const want = `Desc{fqName: "aws_dynamo_db_provisioned_write_capacity_units_maximum", ` +
		`help: "aws_dynamo_db_provisioned_write_capacity_units_maximum represent the AWS CloudWatch Metric: AWS/DynamoDB --> ProvisionedWriteCapacityUnits, Statistic: Maximum", ` +
		`unit: "", constLabels: {Region="eu-west-1",TableName="Player"}, variableLabels: {}}`
	if got := descs[0].String(); got != want {
		t.Errorf("\n got: %s\nwant: %s", got, want)
	}

	if desc, ok := queries.Desc("m1"); !ok || desc != descs[1] {
		t.Errorf("Desc(m1): got %v, %v", desc, ok)
	}
	if _, ok := queries.Desc("unknown"); ok {
		t.Error("Desc(unknown): got a description")
	}
}

func TestQueriesOfTheSameMetric(t *testing.T) {
	const query = `
  - Id: %ID
    MetricStat:
      Metric: {Namespace: AWS/EC2, MetricName: CPUUtilization, Dimensions: [{Name: %NAME, Value: %VALUE}]}
      Stat: Average
      Period: %PERIOD
`
	doc := func(queries ...[4]string) string {
		out := "MetricDataQueries:"
		for _, q := range queries {
			out += strings.NewReplacer("%ID", q[0], "%NAME", q[1], "%VALUE", q[2], "%PERIOD", q[3]).Replace(query)
		}
		return out
	}

	t.Run("different dimensions", func(t *testing.T) {
		queries := newQueries(t, parseQueries(t, doc(
			[4]string{"m1", "InstanceId", "i-1", "60"},
			[4]string{"m2", "AutoScalingGroupName", "asg", "300"},
		)))

		descs := queries.Descs()
		for i, want := range []string{
			`constLabels: {AutoScalingGroupName="",InstanceId="i-1"}`,
			`constLabels: {AutoScalingGroupName="asg",InstanceId=""}`,
		} {
			if got := descs[i].String(); !strings.Contains(got, want) {
				t.Errorf("got %s, want %s", got, want)
			}
		}
	})

	t.Run("same dimensions", func(t *testing.T) {
		_, err := NewQueries(parseQueries(t, doc(
			[4]string{"m1", "InstanceId", "i-1", "60"},
			[4]string{"m2", "InstanceId", "i-1", "300"},
		)))
		if err == nil || !strings.Contains(err.Error(), "m1 and m2 are the same metric") {
			t.Errorf("got error %v", err)
		}
	})
}

func TestTimeRange(t *testing.T) {
	const m, h = time.Minute, time.Hour
	tests := []struct {
		name, now          string
		window             time.Duration
		periods            []time.Duration
		wantStart, wantEnd string
	}{
		{"exact", "2020-05-10T11:05:00Z", 10 * m, []time.Duration{5 * m}, "2020-05-10T10:55:00Z", "2020-05-10T11:05:00Z"},
		{"after", "2020-05-10T11:06:25Z", 10 * m, []time.Duration{5 * m}, "2020-05-10T10:55:00Z", "2020-05-10T11:05:00Z"},
		{"before", "2020-05-10T11:04:59Z", 10 * m, []time.Duration{5 * m}, "2020-05-10T10:50:00Z", "2020-05-10T11:00:00Z"},
		{"end of day", "2020-05-11T00:04:59Z", 10 * m, []time.Duration{5 * m}, "2020-05-10T23:50:00Z", "2020-05-11T00:00:00Z"},
		{"period longer than the window", "2020-05-10T11:06:25Z", 10 * m, []time.Duration{h}, "2020-05-10T09:00:00Z", "2020-05-10T11:00:00Z"},
		{"window not multiple of the period", "2020-05-10T11:06:25Z", 150 * m, []time.Duration{h}, "2020-05-10T08:00:00Z", "2020-05-10T11:00:00Z"},
		{"several periods", "2020-05-10T11:06:25Z", 10 * m, []time.Duration{5 * m, m, h}, "2020-05-10T09:00:00Z", "2020-05-10T11:06:00Z"},
		{"day", "2020-05-10T11:06:25Z", 10 * m, []time.Duration{24 * h}, "2020-05-08T00:00:00Z", "2020-05-10T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var queries []types.MetricDataQuery
			for _, p := range tt.periods {
				queries = append(queries, types.MetricDataQuery{MetricStat: &types.MetricStat{Period: aws.Int32(int32(p / time.Second))}})
			}

			start, end := TimeRange(date(t, tt.now), tt.window, queries)
			if want := date(t, tt.wantStart); !start.Equal(want) {
				t.Errorf("start: got %v, want %v", start, want)
			}
			if want := date(t, tt.wantEnd); !end.Equal(want) {
				t.Errorf("end: got %v, want %v", end, want)
			}
		})
	}
}

func TestNewest(t *testing.T) {
	now := date(t, "2020-05-10T11:05:00Z")
	result := func(ages ...time.Duration) types.MetricDataResult {
		var r types.MetricDataResult
		for _, age := range ages {
			r.Timestamps = append(r.Timestamps, now.Add(-age))
			r.Values = append(r.Values, age.Minutes())
		}
		return r
	}

	tests := []struct {
		name   string
		result types.MetricDataResult
		want   float64
		wantOK bool
	}{
		{"in progress and finished", result(0, 5*time.Minute, 10*time.Minute), 5, true},
		{"one second left", result(5*time.Minute-time.Second, 10*time.Minute), 10, true},
		{"the last one has not arrived", result(10 * time.Minute), 10, true},
		{"only in progress", result(time.Minute), 0, false},
		{"empty", types.MetricDataResult{}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Newest(tt.result, 5*time.Minute, now)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("got %v, %v, want %v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
