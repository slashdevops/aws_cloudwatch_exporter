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
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/prometheus/common/version"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
	"github.com/slashdevops/aws_cloudwatch_exporter/internal/metrics"
	"github.com/spf13/cobra"
)

const (
	appName        = "aws_cloudwatch_exporter"
	appDescription = `AWS CloudWatch exporter for prometheus.io
This exporter use GetMetricData API to get the metrics from AWS CloudWatch`
	appDescriptionShort = "AWS CloudWatch exporter for prometheus.io"
	appGitRepository    = "https://github.com/slashdevops/aws_cloudwatch_exporter"
	appMetricsPath      = "/metrics"
	appHealthPath       = "/health"
	appIP               = "127.0.0.1"
	appPort             = 9690
)

// Dependencies are what the commands need from the outside world. main provides
// the real ones, and the tests their own.
type Dependencies struct {
	// NewMetricDataAPI is called only by the commands which use AWS
	NewMetricDataAPI func(context.Context, *slog.Logger) (metrics.GetMetricDataAPI, error)
	Now              func() time.Time
}

// app is what the commands share.
type app struct {
	Dependencies
	loader *config.Loader
}

// NewRootCmd returns the command line of the exporter.
func NewRootCmd(deps Dependencies) (*cobra.Command, error) {
	a := &app{
		Dependencies: deps,
		loader:       config.NewLoader("/etc/"+appName, "."),
	}

	root := &cobra.Command{
		Use:           appName,
		Short:         appDescriptionShort,
		Long:          appDescription,
		SilenceErrors: true, // main prints them
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			// From here the command line is right, showing its usage does not help
			cmd.SilenceUsage = true
		},
	}

	flags := root.PersistentFlags()
	flags.Bool("debug", false, "If enabled, the log debug messages are visible in the log output")
	flags.String("serverFile", "server.yaml", "The file with the server configuration, see: README.md")
	flags.StringSlice("metricsFiles", []string{"metrics.yaml"}, "Metrics queries files, the file or files with the metrics queries. example: --metricsFiles ~/tmp/queries/m1.yaml --metricsFiles ~/tmp/queries/m2.yml")

	metricsCmd, metricsErr := a.newMetricsCmd()
	serverCmd, serverErr := a.newServerCmd()
	root.AddCommand(metricsCmd, serverCmd, newVersionCmd())

	return root, errors.Join(
		a.loader.BindFlag("server.debug", flags.Lookup("debug")),
		a.loader.BindFlag("application.serverFile", flags.Lookup("serverFile")),
		a.loader.BindFlag("application.metricsFiles", flags.Lookup("metricsFiles")),
		metricsErr,
		serverErr,
	)
}

// load returns the configuration, and the logger it asks for. The server file is
// optional: without it the values come from the flags and environment variables.
func (a *app) load(cmd *cobra.Command, withServerFile bool) (*config.All, *slog.Logger, error) {
	var serverFile string
	if withServerFile {
		var err error
		if serverFile, err = a.loader.ReadServerFile(); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
	}

	conf, err := a.loader.Load()
	if err != nil {
		return nil, nil, err
	}

	logger := newLogger(cmd.ErrOrStderr(), conf.Server.LogFormat, conf.Server.Debug)
	if withServerFile && serverFile == "" {
		logger.Warn("server file not found, using flags and environment variables", "file", conf.ServerFile)
	}

	conf.Name = appName
	conf.Description = appDescription
	conf.GitRepository = appGitRepository
	conf.MetricsPath = appMetricsPath
	conf.HealthPath = appHealthPath
	conf.Version = version.Version
	conf.Revision = version.Revision
	conf.Branch = version.Branch
	conf.GoVersion = version.GoVersion
	conf.BuildUser = version.BuildUser
	conf.BuildDate = version.BuildDate
	conf.VersionInfo = version.Info()
	conf.BuildInfo = version.BuildContext()

	logger.Info("configuration loaded", "server_file", serverFile, "metrics_files", conf.MetricsFiles, "queries", len(conf.MetricDataQueries))
	logger.Debug("configuration", "server", conf.Server, "application", conf.Application)

	return conf, logger, nil
}

func newLogger(w io.Writer, format string, debug bool) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if debug {
		opts.Level = slog.LevelDebug
	}

	if strings.EqualFold(format, "json") {
		return slog.New(slog.NewJSONHandler(w, opts))
	}

	return slog.New(slog.NewTextHandler(w, opts))
}
