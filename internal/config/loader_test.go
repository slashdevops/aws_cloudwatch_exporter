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
package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// query is a valid metrics query in the YAML flow style.
func query(id string) string {
	return "{Id: " + id + ", MetricStat: {Metric: {Namespace: AWS/EC2, MetricName: " + id + "}, Stat: Average}}"
}

func newTestLoader(t *testing.T, args []string, searchPaths ...string) *Loader {
	t.Helper()

	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.String("serverFile", "server.yaml", "")
	flags.StringSlice("metricsFiles", nil, "")
	flags.Duration("metricStatPeriod", 5*time.Minute, "")
	flags.Duration("metricTimeWindow", 10*time.Minute, "")
	flags.Uint16("port", 9690, "")

	l := NewLoader(searchPaths...)
	for key, name := range map[string]string{
		"application.serverFile":       "serverFile",
		"application.metricsFiles":     "metricsFiles",
		"application.metricStatPeriod": "metricStatPeriod",
		"application.metricTimeWindow": "metricTimeWindow",
		"server.port":                  "port",
	} {
		if err := l.BindFlag(key, flags.Lookup(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}

	return l
}

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	metricsFile := writeFile(t, dir, "m.yaml", "MetricDataQueries: ["+query("m1")+"]")
	serverFile := writeFile(t, dir, "server.yaml", "server: {port: 1000}\napplication: {metricStatPeriod: 1m}")

	testCases := []struct {
		name string
		args []string
		env  string
		want uint16
	}{
		{name: "default", want: 9690},
		{name: "file", args: []string{"--serverFile", serverFile}, want: 1000},
		{name: "env over file", args: []string{"--serverFile", serverFile}, env: "2000", want: 2000},
		{name: "flag over env", args: []string{"--serverFile", serverFile, "--port", "3000"}, env: "2000", want: 3000},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("SERVER_PORT", tc.env)
			}
			l := newTestLoader(t, append(tc.args, "--metricsFiles", metricsFile))
			if _, err := l.ReadServerFile(); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}

			c, err := l.Load()
			if err != nil {
				t.Fatal(err)
			}
			if c.Server.Port != tc.want {
				t.Errorf("got port %d, want %d", c.Server.Port, tc.want)
			}
			if tc.want != 9690 && c.MetricStatPeriod != time.Minute {
				t.Errorf("got period %s, want the one of the file", c.MetricStatPeriod)
			}
		})
	}
}

func TestReadServerFile(t *testing.T) {
	dir := t.TempDir()
	found := writeFile(t, dir, "server.yaml", "server: {port: 1000}")
	broken := writeFile(t, dir, "broken.yaml", "server: [")

	t.Run("in a search path", func(t *testing.T) {
		got, err := newTestLoader(t, []string{"--serverFile", "nowhere/server.yaml"}, dir).ReadServerFile()
		if err != nil || got != found {
			t.Errorf("got %q, %v, want %q", got, err, found)
		}
	})
	t.Run("missing", func(t *testing.T) {
		if _, err := newTestLoader(t, []string{"--serverFile", "nowhere.yaml"}, dir).ReadServerFile(); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v, want fs.ErrNotExist", err)
		}
	})
	t.Run("broken", func(t *testing.T) {
		if _, err := newTestLoader(t, []string{"--serverFile", broken}).ReadServerFile(); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v, want a syntax error", err)
		}
	})
}

func TestLoadMetricsFiles(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		writeFile(t, dir, "m1.yaml", "MetricDataQueries:\n  - "+query("m1")+"\n  - "+strings.Replace(query("m2"), "Stat: Average", "Stat: Average, Period: 60", 1)+"\n"),
		writeFile(t, dir, "m2.YML", strings.ToLower("MetricDataQueries: ["+query("m3")+"]")), // the case does not matter
		writeFile(t, dir, "m3.json", `{"MetricDataQueries": [{"Id": "m4", "MetricStat": {"Metric": {"Namespace": "AWS/EC2", "MetricName": "m4"}, "Stat": "Average"}}]}`),
	}

	c, err := newTestLoader(t, []string{"--metricsFiles", strings.Join(files, ",")}).Load()
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, q := range c.MetricDataQueries {
		ids = append(ids, q.ID)
	}
	if got := strings.Join(ids, " "); got != "m1 m2 m3 m4" {
		t.Errorf("got queries %q", got)
	}
	if got := c.MetricDataQueries[1].MetricStat.Period; got != 60 {
		t.Errorf("got period %d, want 60", got)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	valid := writeFile(t, dir, "valid.yaml", "MetricDataQueries: ["+query("m1")+"]")
	empty := writeFile(t, dir, "empty.yaml", "MetricDataQueries: []")
	broken := writeFile(t, dir, "broken.yaml", "MetricDataQueries: [")
	unknown := writeFile(t, dir, "m.txt", "")
	many := writeFile(t, dir, "many.yaml", "MetricDataQueries:\n"+strings.Repeat("  - Id: m\n", MaxMetricDataQueries+1))

	repeated := writeFile(t, dir, "repeated.yaml", "MetricDataQueries: ["+query("m1")+", "+query("m1")+"]")
	badID := writeFile(t, dir, "id.yaml", "MetricDataQueries: ["+query("M1")+"]")
	expression := writeFile(t, dir, "expression.yaml", `MetricDataQueries: [{Id: e1, Expression: "m1*2"}]`)
	incomplete := writeFile(t, dir, "incomplete.yaml", "MetricDataQueries: [{Id: m1, MetricStat: {Metric: {Namespace: AWS/EC2}, Stat: Sum}}]")

	testCases := []struct {
		name string
		args []string
		want string
	}{
		{"repeated id", []string{"--metricsFiles", repeated}, "the Id is repeated"},
		{"wrong id", []string{"--metricsFiles", badID}, "must start with a lowercase letter"},
		{"expression", []string{"--metricsFiles", expression}, "Expression is not supported"},
		{"incomplete", []string{"--metricsFiles", incomplete}, "MetricStat.Metric.MetricName is missing"},
		{"no queries", []string{"--metricsFiles", empty}, "no metrics queries"},
		{"too many queries", []string{"--metricsFiles", many}, "the limit is 500"},
		{"missing file", []string{"--metricsFiles", filepath.Join(dir, "missing.yaml")}, "missing.yaml"},
		{"broken file", []string{"--metricsFiles", valid + "," + broken}, "broken.yaml"},
		{"unknown format", []string{"--metricsFiles", unknown}, "m.txt"},
		{"period", []string{"--metricsFiles", valid, "--metricStatPeriod", "0s"}, "metricStatPeriod"},
		{"window", []string{"--metricsFiles", valid, "--metricTimeWindow", "-1s"}, "metricTimeWindow"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestLoader(t, tc.args).Load()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got error %v, want one with %q", err, tc.want)
			}
		})
	}
}
