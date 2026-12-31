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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"
)

func (a *app) newMetricsCmd() (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use:   "metrics [commands]",
		Short: "Useful to debug your metrics defined into the queries files.",
		Long: `The set of commands defined here are usefully to check and test the metrics
defined into your metrics queries files.`,
	}

	getCmd, err := a.newMetricsGetCmd()
	cmd.AddCommand(getCmd, a.newMetricsDisplayCmd(), a.newMetricsCollectCmd())

	return cmd, err
}

func (a *app) newMetricsGetCmd() (*cobra.Command, error) {
	var format, file string

	cmd := &cobra.Command{
		Use:   "get",
		Short: "Execute a call to AWS CloudWatch API to get metrics defined into the metrics queries files.",
		Long: `Using this command you can execute a call to AWS CloudWatch API to get metrics
defined into the metrics queries files.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Before the request, which costs money
			marshal, err := marshaller(format)
			if err != nil {
				return err
			}

			conf, logger, err := a.load(cmd, false)
			if err != nil {
				return err
			}

			queries, err := metrics.NewQueries(conf.MetricDataQueries)
			if err != nil {
				return err
			}

			api, err := a.NewMetricDataAPI(cmd.Context(), logger)
			if err != nil {
				return err
			}

			start, end := metrics.TimeRange(a.Now(), conf.MetricStatPeriod, conf.MetricTimeWindow)
			logger.Debug("getting metrics", "start", start, "end", end, "period", conf.MetricStatPeriod)

			input := queries.GetMetricDataInput(start, end, conf.MetricStatPeriod)
			data, err := metrics.Fetch(cmd.Context(), api, input)
			if err != nil {
				return fmt.Errorf("getting metrics: %w", err)
			}

			out, err := marshal(newMetricsOutput(data))
			if err != nil {
				return fmt.Errorf("encoding metrics: %w", err)
			}

			if file == "" {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), string(out))
				return err
			}

			// Readable by others on purpose: the container writes it as nobody into a mounted directory.
			return os.WriteFile(file, out, 0o644) //nolint:gosec // G306
		},
	}

	cmd.Flags().StringVar(&format, "outFormat", "yaml", "Output format for results, possible values: [yaml|json]")
	cmd.Flags().StringVar(&file, "outFile", "", "Output file where to store the results.")

	flags := cmd.PersistentFlags()
	flags.Duration("metricStatPeriod", 5*time.Minute, "The AWS CloudWatch metrics query stats period")
	flags.Duration("metricTimeWindow", 10*time.Minute, "Time windows gap used to get metrics stats")

	return cmd, errors.Join(
		a.loader.BindFlag("application.metricStatPeriod", flags.Lookup("metricStatPeriod")),
		a.loader.BindFlag("application.metricTimeWindow", flags.Lookup("metricTimeWindow")),
	)
}

func (a *app) newMetricsDisplayCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "display",
		Short: "Display prometheus metrics description build from metrics queries files.",
		Long: `Using this command you can display prometheus metrics description build from metrics queries files
into prometheus format, will be the exactly information you will see as a metric name, help string and dimensions.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conf, _, err := a.load(cmd, false)
			if err != nil {
				return err
			}

			queries, err := metrics.NewQueries(conf.MetricDataQueries)
			if err != nil {
				return err
			}

			for _, desc := range queries.Descs() {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), desc); err != nil {
					return err
				}
			}

			return nil
		},
	}
}

func (a *app) newMetricsCollectCmd() *cobra.Command {
	var (
		address string
		port    uint16
	)

	cmd := &cobra.Command{
		Use:   "collect",
		Short: "Start a basic web server with the collector working and every request is sent to AWS CloudWatch API to collect metrics.",
		Long: `Using this command you can start a basic web server with the collector working and every request is sent
to AWS CloudWatch API to collect metrics,  this work as the command "server start", but you don't
need to use it as a replacement of the last command, this will be used only to test the result
before moving to production state.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conf, logger, err := a.load(cmd, false)
			if err != nil {
				return err
			}

			conf.Server.Address = address
			conf.Server.Port = port
			conf.Server.WriteTimeout = 0 // no limit, this is for debugging

			logger.Warn("this server is only for testing, use 'server start' for prometheus")

			return a.serve(cmd.Context(), conf, logger)
		},
	}
	cmd.Flags().StringVar(&address, "address", appIP, "Server address, empty means all addresses")
	cmd.Flags().Uint16Var(&port, "port", appPort, "Server port")

	return cmd
}

// metricsOutput is what "metrics get" writes. The types of the SDK are not
// written as they are, because they have fields which are not data.
type metricsOutput struct {
	Messages          []message      `json:"Messages" yaml:"messages"`
	MetricDataResults []metricResult `json:"MetricDataResults" yaml:"metricdataresults"`
}

type metricResult struct {
	ID         *string     `json:"Id" yaml:"id"`
	Label      *string     `json:"Label" yaml:"label"`
	Messages   []message   `json:"Messages" yaml:"messages"`
	StatusCode string      `json:"StatusCode" yaml:"statuscode"`
	Timestamps []time.Time `json:"Timestamps" yaml:"timestamps"`
	Values     []float64   `json:"Values" yaml:"values"`
}

type message struct {
	Code  *string `json:"Code" yaml:"code"`
	Value *string `json:"Value" yaml:"value"`
}

func newMetricsOutput(data metrics.Data) metricsOutput {
	var out metricsOutput
	for _, m := range data.Messages {
		out.Messages = append(out.Messages, message{Code: m.Code, Value: m.Value})
	}

	for _, r := range data.Results {
		result := metricResult{
			ID:         r.Id,
			Label:      r.Label,
			StatusCode: string(r.StatusCode),
			Timestamps: r.Timestamps,
			Values:     r.Values,
		}
		for _, m := range r.Messages {
			result.Messages = append(result.Messages, message{Code: m.Code, Value: m.Value})
		}
		out.MetricDataResults = append(out.MetricDataResults, result)
	}

	return out
}

func marshaller(format string) (func(any) ([]byte, error), error) {
	switch format {
	case "yaml":
		return func(v any) ([]byte, error) { return yaml.Dump(v) }, nil
	case "json":
		return func(v any) ([]byte, error) { return json.MarshalIndent(v, "", " ") }, nil
	default:
		return nil, fmt.Errorf("invalid value for outFormat %q, possible values: [yaml|json]", format)
	}
}
