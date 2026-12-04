package main

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/RusimbiPatrick/redigo/config"
	"github.com/RusimbiPatrick/redigo/internal/logging"
	"github.com/RusimbiPatrick/redigo/internal/metrics"
	"github.com/RusimbiPatrick/redigo/internal/server"
)

const (
	defaultConfigPath = ""
	metricsPath       = "/metrics"
)

func main() {
	cfgPath := os.Getenv("REDIGO_CONFIG")
	if cfgPath == "" {
		cfgPath = defaultConfigPath
	}

	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger, err := logging.New(os.Stderr, cfg.LogLevel, "text")
	if err != nil {
		slog.Error("failed to create logger", "error", err)
		os.Exit(1)
	}

	// Metrics (optional).
	var m *metrics.Metrics
	if cfg.Metrics {
		m = metrics.New()
		go func() {
			mux := http.NewServeMux()
			mux.Handle(metricsPath, m.Handler())
			addr := cfg.MetricsPort
			if addr == "" {
				addr = ":9091"
			}
			logger.Info("metrics endpoint listening", "address", addr, "path", metricsPath)
			if err := http.ListenAndServe(addr, mux); err != nil {
				logger.Error("metrics server failed", "error", err)
			}
		}()
	}

	// Build server options.
	opts := []server.Option{
		server.WithLogger(logger),
		server.WithMetrics(m),
		server.WithRequirePass(cfg.RequirePass),
		server.WithMaxClients(cfg.MaxClients),
		server.WithReadTimeout(cfg.ReadTimeout),
		server.WithIdleTimeout(cfg.IdleTimeout),
		server.WithMaxCommandLen(cfg.MaxCommandLen),
	}

	srv := server.NewServer(opts...)

	// Set up listener (with optional TLS).
	var listener net.Listener
	ln, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		logger.Error("failed to listen", "address", cfg.Address(), "error", err)
		os.Exit(1)
	}
	if cfg.TLS {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			logger.Error("failed to load TLS certificate", "error", err)
			os.Exit(1)
		}
		tlsConfig := &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
		listener = tls.NewListener(ln, tlsConfig)
		logger.Info("TLS enabled")
	} else {
		listener = ln
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		logger.Info("shutting down server...")
		ln.Close()
		srv.Close()
		close(done)
		logger.Info("server stopped")
	}()

	logger.Info("server listening", "address", cfg.Address(), "tls", cfg.TLS)
	if err := srv.Serve(listener); err != nil && ctx.Err() == nil {
		logger.Error("serve error", "error", err)
	}

	<-done
}
