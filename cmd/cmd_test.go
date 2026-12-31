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
package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
)

type mockGetMetricDataAPI func(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)

func (m mockGetMetricDataAPI) GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return m(ctx, params, optFns...)
}

var now = time.Date(2020, 5, 10, 11, 6, 25, 0, time.UTC)

// answer is a CloudWatch with one value for the metric m1, of the last finished
// period.
var answer = mockGetMetricDataAPI(func(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return &cloudwatch.GetMetricDataOutput{MetricDataResults: []types.MetricDataResult{{
		Id: aws.String("m1"), Label: aws.String("cpu"), StatusCode: types.StatusCodeComplete,
		Timestamps: []time.Time{time.Date(2020, 5, 10, 11, 0, 0, 0, time.UTC)}, Values: []float64{42.5},
	}}}, nil
})

// syncBuffer is written by the server while the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func execute(ctx context.Context, api metrics.GetMetricDataAPI, stdout, stderr io.Writer, args ...string) error {
	root, err := NewRootCmd(Dependencies{
		NewMetricDataAPI: func(context.Context, *slog.Logger) (metrics.GetMetricDataAPI, error) {
			if api == nil {
				return nil, errors.New("this command must not use AWS")
			}
			return api, nil
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		return err
	}
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	return root.ExecuteContext(ctx)
}

func metricsFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "m.yaml")
	err := os.WriteFile(path, []byte(`
MetricDataQueries:
  - Id: m1
    MetricStat:
      Metric: {Namespace: AWS/EC2, MetricName: CPUUtilization}
      Stat: Average
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCommands(t *testing.T) {
	file := metricsFile(t)

	testCases := []struct {
		name    string
		api     metrics.GetMetricDataAPI
		args    []string
		want    string
		wantErr string
	}{
		{
			name: "get yaml",
			api:  answer,
			args: []string{"metrics", "get", "--metricsFiles", file},
			want: `messages: []
metricdataresults:
- id: m1
  label: cpu
  messages: []
  statuscode: Complete
  timestamps:
  - 2020-05-10T11:00:00Z
  values:
  - 42.5

`,
		},
		{
			name: "get json",
			api:  answer,
			args: []string{"metrics", "get", "--metricsFiles", file, "--outFormat", "json"},
			want: `{
 "Messages": null,
 "MetricDataResults": [
  {
   "Id": "m1",
   "Label": "cpu",
   "Messages": null,
   "StatusCode": "Complete",
   "Timestamps": [
    "2020-05-10T11:00:00Z"
   ],
   "Values": [
    42.5
   ]
  }
 ]
}
`,
		},
		{
			name:    "get in an unknown format",
			args:    []string{"metrics", "get", "--metricsFiles", file, "--outFormat", "xml"},
			wantErr: "outFormat",
		},
		{
			name: "display",
			args: []string{"metrics", "display", "--metricsFiles", file},
			want: `Desc{fqName: "aws_ec_2_cpu_utilization_average", help: "aws_ec_2_cpu_utilization_average represent the AWS CloudWatch Metric: AWS/EC2 --> CPUUtilization, Statistic: Average", unit: "", constLabels: {}, variableLabels: {}}
`,
		},
		{
			name:    "missing metrics file",
			args:    []string{"server", "start", "--metricsFiles", "missing.yaml"},
			wantErr: "missing.yaml",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := execute(t.Context(), tc.api, &stdout, io.Discard, tc.args...)

			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("got error %v, want %q", err, tc.wantErr)
			}
			if got := stdout.String(); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestServers(t *testing.T) {
	for _, command := range [][]string{{"server", "start"}, {"metrics", "collect"}} {
		t.Run(strings.Join(command, " "), func(t *testing.T) {
			// Not even at debug level the log may have credentials
			t.Setenv("AWS_SECRET_ACCESS_KEY", "do-not-log-me")

			ctx, stop := context.WithCancel(t.Context())
			defer stop()

			var log syncBuffer
			stopped := make(chan error, 1)
			args := append(command, "--debug", "--port", "0", "--serverFile", "missing.yaml", "--metricsFiles", metricsFile(t))
			go func() { stopped <- execute(ctx, answer, io.Discard, &log, args...) }()

			body := get(t, "http://"+address(t, &log)+"/metrics")
			for _, want := range []string{
				"aws_ec_2_cpu_utilization_average 42.5",
				"aws_cloudwatch_exporter_up 1",
				"go_goroutines",
				"promhttp_metric_handler_requests_total",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%q is not in the metrics:\n%s", want, body)
				}
			}

			stop()
			if err := <-stopped; err != nil {
				t.Errorf("stopping: %v", err)
			}
			if strings.Contains(log.String(), "do-not-log-me") {
				t.Error("the credentials are in the log")
			}
		})
	}
}

// Prometheus has to know that the scrape failed when CloudWatch does not answer.
func TestServerSlowCloudWatch(t *testing.T) {
	slow := mockGetMetricDataAPI(func(ctx context.Context, _ *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	var log syncBuffer
	stopped := make(chan error, 1)
	go func() {
		stopped <- execute(ctx, slow, io.Discard, &log, "server", "start", "--port", "0", "--writeTimeout", "2s",
			"--serverFile", "missing.yaml", "--metricsFiles", metricsFile(t))
	}()

	if body := get(t, "http://"+address(t, &log)+"/metrics"); !strings.Contains(body, "aws_cloudwatch_exporter_up 0") {
		t.Errorf("got metrics:\n%s", body)
	}

	stop()
	if err := <-stopped; err != nil {
		t.Errorf("stopping: %v", err)
	}
}

// address waits for the server and returns where it listens.
func address(t *testing.T, log *syncBuffer) string {
	t.Helper()
	started := regexp.MustCompile(`msg="server started" address=(\S+)`)
	for range 100 {
		if m := started.FindStringSubmatch(log.String()); m != nil {
			return m[1]
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the server did not start:\n%s", log.String())
	return ""
}

func get(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestLogFormat(t *testing.T) {
	for format, want := range map[string]string{"text": `level=WARN msg="server file not found`, "json": `"level":"WARN","msg":"server file not found`} {
		var stderr bytes.Buffer
		ctx, stop := context.WithCancel(t.Context())
		stop() // the server stops as soon as it starts

		t.Setenv("SERVER_LOGFORMAT", format)
		_ = execute(ctx, answer, io.Discard, &stderr, "server", "start", "--port", "0", "--serverFile", "missing.yaml", "--metricsFiles", metricsFile(t))
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: got log:\n%s", format, stderr.String())
		}
	}
}
