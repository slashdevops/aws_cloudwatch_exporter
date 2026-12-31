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
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/collector"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/server"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/web"
	"github.com/spf13/cobra"
)

const serverDocs = "see: https://github.com/slashdevops/aws_cloudwatch_exporter/blob/main/docs/server.md"

func (a *app) newServerCmd() (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use:   "server [commands]",
		Short: "Useful to start http server as a scrape point for Prometheus.io",
		Long:  `This command start and http server as a scrape point for Prometheus.io.`,
	}

	flags := cmd.PersistentFlags()
	flags.String("address", appIP, "IP Address in the host where you want the service listen, empty means all addresses")
	flags.Uint16("port", appPort, "Port in the host where you want the service listen")
	flags.Duration("readTimeout", 2*time.Second, "ReadTimeout is the maximum duration for reading the entire request, including the body. "+serverDocs)
	flags.Duration("writeTimeout", 30*time.Second, "WriteTimeout is the maximum duration before timing out writes of the response. AWS CloudWatch has 90% of it to answer. "+serverDocs)
	flags.Duration("idleTimeout", 60*time.Second, "IdleTimeout is the maximum amount of time to wait for the next request when keep-alives are enabled. "+serverDocs)
	flags.Duration("readHeaderTimeout", 5*time.Second, "ReadHeaderTimeout is the amount of time allowed to read request headers. "+serverDocs)
	flags.Duration("shutdownTimeout", 30*time.Second, "The time you want to wait until connections established finish before shutdown the server")
	flags.Bool("keepAlivesEnabled", true, "KeepAlivesEnabled controls whether HTTP keep-alives are enabled. "+serverDocs)
	flags.String("logFormat", "text", "Define the log output format of the server, valid values [text|json]")

	var errs []error
	for _, name := range []string{
		"address", "port", "readTimeout", "writeTimeout", "idleTimeout",
		"readHeaderTimeout", "shutdownTimeout", "keepAlivesEnabled", "logFormat",
	} {
		errs = append(errs, a.loader.BindFlag("server."+name, flags.Lookup(name)))
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "start",
		Short: "Start the http server to expose the metrics to Prometheus.io",
		Long: `This command start the http server to handle connections for metrics endpoint.
Usefully when you want to scrap metrics in production environment.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conf, logger, err := a.load(cmd, true)
			if err != nil {
				return err
			}

			return a.serve(cmd.Context(), conf, logger)
		},
	})

	return cmd, errors.Join(errs...)
}

// serve exposes the metrics until ctx is done.
func (a *app) serve(ctx context.Context, conf *config.All, logger *slog.Logger) error {
	api, err := a.NewMetricDataAPI(ctx, logger)
	if err != nil {
		return err
	}

	queries, err := metrics.NewQueries(conf.MetricDataQueries)
	if err != nil {
		return err
	}

	handler, err := newMetricsHandler(collector.New(
		collector.Config{
			Name:       conf.Name,
			Version:    conf.Version,
			Revision:   conf.Revision,
			Branch:     conf.Branch,
			GoVersion:  conf.GoVersion,
			Period:     conf.MetricStatPeriod,
			TimeWindow: conf.MetricTimeWindow,
			Timeout:    scrapeTimeout(conf.Server.WriteTimeout),
		},
		queries, api, a.Now, logger,
	))
	if err != nil {
		return err
	}

	page := web.Page{
		Name:          conf.Name,
		Description:   conf.Description,
		GitRepository: conf.GitRepository,
		MetricsPath:   conf.MetricsPath,
		HealthPath:    conf.HealthPath,
		VersionInfo:   conf.VersionInfo,
		BuildInfo:     conf.BuildInfo,
	}

	return server.New(conf.Server, web.NewHandler(page, handler, logger), logger).Run(ctx)
}

// scrapeTimeout leaves part of the time to write the response, so a CloudWatch
// too slow is reported to Prometheus as a failed scrape.
func scrapeTimeout(writeTimeout time.Duration) time.Duration {
	if writeTimeout <= 0 { // the server has no limit
		return time.Minute
	}

	return writeTimeout - writeTimeout/10
}

// newMetricsHandler exposes a collector, along with the metrics of the Go
// runtime, the process and the handler itself.
func newMetricsHandler(c prometheus.Collector) (http.Handler, error) {
	registry := prometheus.NewRegistry()

	for _, c := range []prometheus.Collector{
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		c,
	} {
		if err := registry.Register(c); err != nil {
			return nil, fmt.Errorf("registering metrics: %w", err)
		}
	}

	return promhttp.InstrumentMetricHandler(registry, promhttp.HandlerFor(registry, promhttp.HandlerOpts{})), nil
}
