package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/szpaczyna/pihole-exporter/internal/exporter"
	"github.com/szpaczyna/pihole-exporter/pkg/pihole"
)

var version = "dev"

type config struct {
	piholeURL     string
	password      string
	skipTLSVerify bool
	exporterPort  string
	cacheTTL      time.Duration
	scrapeTimeout time.Duration
}

func main() {
	logger := newLogger(os.Getenv("LOG_LEVEL"), os.Stdout)

	if err := run(logger); err != nil {
		logger.Error("fatal error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	logURL, _ := url.Parse(cfg.piholeURL)
	logger.Info(
		"starting pihole-exporter",
		"version", version,
		"piholeURL", logURL.Redacted(),
		"passwordSet", cfg.password != "",
		"skipTLSVerify", cfg.skipTLSVerify,
		"cacheTTLSeconds", cfg.cacheTTL.Seconds(),
		"scrapeTimeoutSeconds", cfg.scrapeTimeout.Seconds(),
	)

	client, err := pihole.New(pihole.ClientParams{
		BaseURL:       cfg.piholeURL,
		Password:      cfg.password,
		SkipTLSVerify: cfg.skipTLSVerify,
		UserAgent:     "pihole-exporter/" + version,
	})
	if err != nil {
		return fmt.Errorf("error instantiating Pi-hole client: %w", err)
	}

	piholeExporter := exporter.New(client, logger, exporter.Options{
		CacheTTL:      cfg.cacheTTL,
		ScrapeTimeout: cfg.scrapeTimeout,
		Version:       version,
		GoVersion:     runtime.Version(),
	})

	reg := prometheus.NewRegistry()
	if err := reg.Register(piholeExporter); err != nil {
		return fmt.Errorf("error registering collector: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/health", health)
	metricsServer := http.Server{
		Addr:              ":" + cfg.exporterPort,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	defer logout(logger, client)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("starting metrics server", "port", cfg.exporterPort)
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
			return
		}
		serverErrors <- nil
	}()

	select {
	case stopSignal := <-stop:
		timeout := 10 * time.Second
		logger.Info(
			"signal received, shutting down server",
			"signal", stopSignal,
			"timeoutSeconds", timeout.Seconds(),
		)

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if errShutdown := metricsServer.Shutdown(ctx); errShutdown != nil {
			logger.Error("server failed to shutdown gracefully, closing instead", "err", errShutdown)
			errClose := metricsServer.Close()
			return errors.Join(errShutdown, errClose)
		}
		if err := <-serverErrors; err != nil {
			return err
		}
		logger.Info("server shutdown gracefully")

	case err := <-serverErrors:
		return err
	}

	return nil
}

// logout frees the Pi-hole API seat held by this process.
// health does not contact Pi-hole, so probes stay cheap and do not use API seats.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "OK")
}

func logout(logger *slog.Logger, client *pihole.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Logout(ctx); err != nil {
		logger.Warn("error deleting Pi-hole session", "err", err)
	}
}

func loadConfig(getenv func(string) string) (config, error) {
	env := func(name, fallback string) string {
		if value := getenv(name); value != "" {
			return value
		}
		return fallback
	}

	var errs []error
	cfg := config{
		password:      getenv("PIHOLE_PASSWORD"),
		skipTLSVerify: parseBool(env("SKIP_TLS_VERIFY", "false")),
	}

	piholeURL, err := parsePiholeURL(env("PIHOLE_URL", "http://localhost"), getenv("PIHOLE_PORT"))
	errs = append(errs, err)
	cfg.piholeURL = piholeURL

	cfg.exporterPort, err = parsePort("EXPORTER_PORT", env("EXPORTER_PORT", "9617"))
	errs = append(errs, err)

	cfg.cacheTTL, err = parseSeconds("CACHE_TTL", env("CACHE_TTL", "30"), true)
	errs = append(errs, err)

	cfg.scrapeTimeout, err = parseSeconds("SCRAPE_TIMEOUT", env("SCRAPE_TIMEOUT", "10"), false)
	errs = append(errs, err)

	if err := errors.Join(errs...); err != nil {
		return config{}, err
	}
	return cfg, nil
}

// parsePiholeURL appends the port only when the URL has none, matching nbx3/pihole-exporter.
func parsePiholeURL(rawURL, rawPort string) (string, error) {
	u, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("environment variable 'PIHOLE_URL' must be an http or https URL with a host, got %q", rawURL)
	}

	defaultPort := "80"
	if u.Scheme == "https" {
		defaultPort = "443"
	}
	if rawPort == "" {
		rawPort = defaultPort
	}
	port, err := parsePort("PIHOLE_PORT", rawPort)
	if err != nil {
		return "", err
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), port)
	}
	return u.String(), nil
}

func parsePort(name, value string) (string, error) {
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("environment variable '%s' must be a port number between 1 and 65535, got %q", name, value)
	}
	return strconv.Itoa(port), nil
}

func parseSeconds(name, value string, allowZero bool) (time.Duration, error) {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || (seconds == 0 && !allowZero) {
		kind := "positive"
		if allowZero {
			kind = "non-negative"
		}
		return 0, fmt.Errorf("environment variable '%s' must be a %s number of seconds, got %q", name, kind, value)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

func parseBool(value string) bool {
	switch strings.ToLower(value) {
	case "true", "1", "yes":
		return true
	default:
		return false
	}
}

func newLogger(level string, w io.Writer) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn", "warning":
		slogLevel = slog.LevelWarn
	case "error", "fatal":
		slogLevel = slog.LevelError
	case "none":
		return slog.New(slog.DiscardHandler)
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slogLevel}))
}
