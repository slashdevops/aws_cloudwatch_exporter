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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// MaxMetricDataQueries is the limit of queries in one GetMetricData request.
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_GetMetricData.html
const MaxMetricDataQueries = 500

// Loader reads the configuration. The precedence is: flags, environment
// variables, server file and the default values of the flags.
type Loader struct {
	v           *viper.Viper
	searchPaths []string
}

// NewLoader returns a Loader which looks for the server file in its own path
// first, and then by name in searchPaths.
func NewLoader(searchPaths ...string) *Loader {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	return &Loader{v: v, searchPaths: searchPaths}
}

// BindFlag makes a command line flag the source of a configuration key.
func (l *Loader) BindFlag(key string, flag *pflag.Flag) error {
	return l.v.BindPFlag(key, flag)
}

// ReadServerFile adds the values of the server file and returns the path of the
// file used. The error is fs.ErrNotExist when there is no such file.
func (l *Loader) ReadServerFile() (string, error) {
	path, err := l.findServerFile(l.v.GetString("application.serverFile"))
	if err != nil {
		return "", err
	}

	l.v.SetConfigFile(path)
	if err := l.v.ReadInConfig(); err != nil {
		return "", fmt.Errorf("reading server file %s: %w", path, err)
	}

	return path, nil
}

func (l *Loader) findServerFile(file string) (string, error) {
	candidates := []string{file}
	for _, dir := range l.searchPaths {
		candidates = append(candidates, filepath.Join(dir, filepath.Base(file)))
	}

	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}

	return "", fmt.Errorf("server file %q: %w", file, fs.ErrNotExist)
}

// Load returns the configuration, with the metrics queries of every metrics file.
func (l *Loader) Load() (*All, error) {
	var c All
	if err := l.v.Unmarshal(&c); err != nil {
		return nil, fmt.Errorf("decoding configuration: %w", err)
	}

	queries, err := loadQueries(c.MetricsFiles)
	if err != nil {
		return nil, err
	}
	c.MetricDataQueries = queries

	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &c, nil
}

// Validate reports every problem found in the configuration.
func (c *All) Validate() error {
	var errs []error

	switch n := len(c.MetricDataQueries); {
	case n == 0:
		errs = append(errs, errors.New("there are no metrics queries, define at least one in the metrics files"))
	case n > MaxMetricDataQueries:
		// TODO: Allow more than 500 metrics queries and remove it
		errs = append(errs, fmt.Errorf("there are %d metrics queries, the limit is %d", n, MaxMetricDataQueries))
	}

	errs = append(errs, validateQueries(c.MetricDataQueries)...)

	if c.MetricStatPeriod < time.Second {
		errs = append(errs, fmt.Errorf("metricStatPeriod is %s, the minimum is 1s", c.MetricStatPeriod))
	}
	if c.MetricTimeWindow <= 0 {
		errs = append(errs, fmt.Errorf("metricTimeWindow is %s, it must be positive", c.MetricTimeWindow))
	}

	return errors.Join(errs...)
}

// queryID is the format AWS requires.
// https://docs.aws.amazon.com/AmazonCloudWatch/latest/APIReference/API_MetricDataQuery.html
var queryID = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]*$`)

func validateQueries(queries []MetricDataQuery) []error {
	var errs []error
	seen := make(map[string]bool, len(queries))

	for i, q := range queries {
		name := fmt.Sprintf("metrics query %d (Id: %q)", i+1, q.ID)

		if !queryID.MatchString(q.ID) {
			errs = append(errs, fmt.Errorf("%s: the Id must start with a lowercase letter, and have only letters, numbers and _", name))
		}
		if seen[q.ID] {
			errs = append(errs, fmt.Errorf("%s: the Id is repeated", name))
		}
		seen[q.ID] = true

		if q.Expression != "" {
			errs = append(errs, fmt.Errorf("%s: Expression is not supported, only MetricStat", name))
			continue
		}
		for _, field := range []struct{ name, value string }{
			{"Metric.Namespace", q.MetricStat.Metric.Namespace},
			{"Metric.MetricName", q.MetricStat.Metric.MetricName},
			{"Stat", q.MetricStat.Stat},
		} {
			if field.value == "" {
				errs = append(errs, fmt.Errorf("%s: MetricStat.%s is missing", name, field.name))
			}
		}
	}

	return errs
}

// loadQueries returns the queries of all the files, in order.
func loadQueries(files []string) ([]MetricDataQuery, error) {
	var queries []MetricDataQuery

	for _, file := range files {
		// A new viper per file: merging them in one would keep only the last
		// list. It is used instead of a decoder because it ignores the case of
		// the keys.
		v := viper.New()
		v.SetConfigFile(file)
		v.SetConfigType(strings.ToLower(strings.TrimPrefix(filepath.Ext(file), ".")))

		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("reading metrics file %s: %w", file, err)
		}

		var c MetricDataQueriesConf
		if err := v.Unmarshal(&c); err != nil {
			return nil, fmt.Errorf("decoding metrics file %s: %w", file, err)
		}
		queries = append(queries, c.MetricDataQueries...)
	}

	return queries, nil
}
