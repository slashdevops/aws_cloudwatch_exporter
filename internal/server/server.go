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
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"

	"github.com/slashdevops/aws_cloudwatch_exporter/internal/config"
)

// Server is an http server which stops gracefully.
type Server struct {
	http   *http.Server
	logger *slog.Logger
	conf   config.Server
}

func New(conf config.Server, handler http.Handler, logger *slog.Logger) *Server {
	s := &http.Server{
		ReadTimeout:       conf.ReadTimeout,
		WriteTimeout:      conf.WriteTimeout,
		IdleTimeout:       conf.IdleTimeout,
		ReadHeaderTimeout: conf.ReadHeaderTimeout,
		Handler:           handler,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	s.SetKeepAlivesEnabled(conf.KeepAlivesEnabled)

	return &Server{conf: conf, http: s, logger: logger}
}

// Run listens on the configured address until ctx is done.
func (s *Server) Run(ctx context.Context) error {
	address := net.JoinHostPort(s.conf.Address, strconv.Itoa(int(s.conf.Port)))

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("starting server: %w", err)
	}

	return s.Serve(ctx, listener)
}

// Serve accepts connections until ctx is done. Then it waits up to
// ShutdownTimeout for the ones in progress.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	s.logger.Info("server started", "address", listener.Addr().String())

	failed := make(chan error, 1)
	go func() { failed <- s.http.Serve(listener) }()

	select {
	case err := <-failed:
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
	}

	s.logger.Info("stopping server", "timeout", s.conf.ShutdownTimeout)

	// ctx is already done, the shutdown needs its own
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.conf.ShutdownTimeout)
	defer cancel()

	if err := s.http.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("stopping server: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving: %w", err)
	}

	s.logger.Info("server stopped")

	return nil
}
