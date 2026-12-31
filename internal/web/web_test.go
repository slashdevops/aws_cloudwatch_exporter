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
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	metrics := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "the metrics")
	})
	page := Page{Name: "exporter", MetricsPath: "/metrics", HealthPath: "/health", VersionInfo: "<v1>"}
	handler := NewHandler(page, metrics, slog.New(slog.DiscardHandler))

	testCases := []struct {
		path string
		want []string
	}{
		{"/", []string{"<title>exporter</title>", `href="/metrics"`, `href="/health"`, `href="/debug/pprof/heap"`, "&lt;v1&gt;"}},
		{"/health", []string{"OK"}},
		{"/metrics", []string{"the metrics"}},
		{"/debug/pprof/", []string{"goroutine"}},
		{"/debug/pprof/heap?debug=1", []string{"heap profile"}},
		{"/debug/pprof/cmdline", []string{"web.test"}},
	}

	for _, tc := range testCases {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != http.StatusOK {
				t.Errorf("got status %d", rec.Code)
			}
			for _, want := range tc.want {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("%q is not in the body:\n%s", want, rec.Body)
				}
			}
		})
	}
}
