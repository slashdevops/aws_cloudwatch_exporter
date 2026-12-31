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
package web

import (
	"html/template"
	"log/slog"
	"net/http"
	"net/http/pprof"
)

var homeTemplate = template.Must(template.New("home").Parse(`<html>
<head>
    <title>{{.Name}}</title>
</head>
<body>
    <h1><a href="{{.GitRepository}}">{{.Name}}</a></h1>
	<h2>{{.Description}}</h2>
	<h3>Links:</h3>
	<ul>
		<li><a href="{{.MetricsPath}}">{{.MetricsPath}}</a></li>
		<li><a href="{{.HealthPath}}">{{.HealthPath}}</a></li>
	</ul>

	<h2>Version</h2>
	<ul>
		<li>{{.VersionInfo}}</li>
		<li>{{.BuildInfo}}</li>
	</ul>
	
	<h2>Go profile is enabled</h2>
	<ul>
		{{range .ProfileLinks}}
		<li><a href="{{.}}">{{.}}</a></li>
		{{ end }}
	</ul>

	<h3><a href="https://prometheus.io/">If you want to know more about Metrics and Exporters go to https://prometheus.io</a></h3>
</body>
</html>
`))

// Page is the information shown in the home page.
type Page struct {
	Name          string
	Description   string
	GitRepository string
	MetricsPath   string
	HealthPath    string
	VersionInfo   string
	BuildInfo     string
}

// ProfileLinks returns the paths of the Go profiler.
func (Page) ProfileLinks() []string {
	return []string{
		"/debug/pprof/",
		"/debug/pprof/heap",
		"/debug/pprof/mutex",
		"/debug/pprof/goroutine",
		"/debug/pprof/threadcreate",
		"/debug/pprof/block",
		"/debug/pprof/cmdline",
		"/debug/pprof/profile",
		"/debug/pprof/symbol",
		"/debug/pprof/trace",
	}
}

// NewHandler returns the routes of the exporter. The metrics handler answers in
// page.MetricsPath.
func NewHandler(page Page, metrics http.Handler, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", home(page, logger))
	mux.HandleFunc(page.HealthPath, health)
	mux.Handle(page.MetricsPath, metrics)

	// Debug & Profiling. Index also answers for heap, mutex, goroutine,
	// threadcreate and block
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	return mux
}

func home(page Page, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := homeTemplate.Execute(w, page); err != nil {
			logger.Error("rendering home page", "error", err)
		}
	}
}

func health(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, http.StatusText(http.StatusOK), http.StatusOK)
}
