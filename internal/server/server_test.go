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
package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
)

func TestServeFinishesRequestsBeforeStopping(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		stop() // the signal arrives in the middle of the request
		time.Sleep(50 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})
	s := New(config.Server{ShutdownTimeout: 5 * time.Second}, handler, slog.New(slog.DiscardHandler))

	stopped := make(chan error, 1)
	go func() { stopped <- s.Serve(ctx, listener) }()

	resp, err := http.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != "done" {
		t.Errorf("got %q, %v", body, err)
	}

	if err := <-stopped; err != nil {
		t.Errorf("stopping: %v", err)
	}
}

func TestRunAddressInUse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	conf := config.Server{Address: "127.0.0.1", Port: uint16(listener.Addr().(*net.TCPAddr).Port)}
	if err := New(conf, http.NotFoundHandler(), slog.New(slog.DiscardHandler)).Run(t.Context()); err == nil {
		t.Error("got no error")
	}
}
