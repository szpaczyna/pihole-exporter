package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func envMap(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoadConfig(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		cfg, err := loadConfig(envMap(nil))
		require.NoError(t, err)
		assert.Equal(t, config{
			piholeURL:     "http://localhost:80",
			exporterPort:  "9617",
			cacheTTL:      30 * time.Second,
			scrapeTimeout: 10 * time.Second,
		}, cfg)
	})

	t.Run("empty values fall back to defaults", func(t *testing.T) {
		cfg, err := loadConfig(envMap(map[string]string{
			"PIHOLE_URL": "", "PIHOLE_PORT": "", "EXPORTER_PORT": "", "CACHE_TTL": "", "SCRAPE_TIMEOUT": "", "SKIP_TLS_VERIFY": "",
		}))
		require.NoError(t, err)
		assert.Equal(t, "http://localhost:80", cfg.piholeURL)
		assert.Equal(t, "9617", cfg.exporterPort)
		assert.Equal(t, 30*time.Second, cfg.cacheTTL)
		assert.Equal(t, 10*time.Second, cfg.scrapeTimeout)
		assert.False(t, cfg.skipTLSVerify)
	})

	t.Run("explicit values", func(t *testing.T) {
		cfg, err := loadConfig(envMap(map[string]string{
			"PIHOLE_URL":      "https://pi.hole/",
			"PIHOLE_PASSWORD": "secret",
			"EXPORTER_PORT":   "29617",
			"CACHE_TTL":       "0",
			"SCRAPE_TIMEOUT":  "2.5",
			"SKIP_TLS_VERIFY": "YES",
		}))
		require.NoError(t, err)
		assert.Equal(t, config{
			piholeURL:     "https://pi.hole:443",
			password:      "secret",
			skipTLSVerify: true,
			exporterPort:  "29617",
			cacheTTL:      0,
			scrapeTimeout: 2500 * time.Millisecond,
		}, cfg)
	})

	t.Run("invalid values name the variable", func(t *testing.T) {
		_, err := loadConfig(envMap(map[string]string{
			"PIHOLE_URL":     "pi.hole",
			"EXPORTER_PORT":  "http",
			"CACHE_TTL":      "-1",
			"SCRAPE_TIMEOUT": "0",
		}))
		require.Error(t, err)
		for _, name := range []string{"PIHOLE_URL", "EXPORTER_PORT", "CACHE_TTL", "SCRAPE_TIMEOUT"} {
			assert.Contains(t, err.Error(), name)
		}
	})
}

func TestParsePiholeURL(t *testing.T) {
	tests := []struct {
		url, port, want string
	}{
		{url: "http://pi.hole", want: "http://pi.hole:80"},
		{url: "https://pi.hole", want: "https://pi.hole:443"},
		{url: "http://pi.hole", port: "8080", want: "http://pi.hole:8080"},
		{url: "http://pi.hole:8081", port: "8080", want: "http://pi.hole:8081"},
		{url: "http://pi.hole:8081/", want: "http://pi.hole:8081"},
		{url: "http://192.0.2.1", port: "8080", want: "http://192.0.2.1:8080"},
		{url: "http://[2001:db8::1]", want: "http://[2001:db8::1]:80"},
		{url: "https://[2001:db8::1]:8443", want: "https://[2001:db8::1]:8443"},
	}
	for _, tt := range tests {
		t.Run(tt.url+" "+tt.port, func(t *testing.T) {
			got, err := parsePiholeURL(tt.url, tt.port)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	for _, bad := range []string{"pi.hole", "localhost:80", "ftp://pi.hole", "http://", "://x"} {
		t.Run("invalid "+bad, func(t *testing.T) {
			_, err := parsePiholeURL(bad, "")
			assert.ErrorContains(t, err, "PIHOLE_URL")
		})
	}

	t.Run("invalid port", func(t *testing.T) {
		_, err := parsePiholeURL("http://pi.hole", "70000")
		assert.ErrorContains(t, err, "PIHOLE_PORT")
	})
}

func TestParseSeconds(t *testing.T) {
	for _, bad := range []string{"abc", "NaN", "Inf", "-0.5"} {
		_, err := parseSeconds("CACHE_TTL", bad, true)
		assert.Error(t, err, bad)
	}
	_, err := parseSeconds("SCRAPE_TIMEOUT", "0", false)
	assert.Error(t, err)

	d, err := parseSeconds("CACHE_TTL", "0", true)
	require.NoError(t, err)
	assert.Equal(t, time.Duration(0), d)
}

func TestParseBool(t *testing.T) {
	for _, value := range []string{"true", "TRUE", "1", "yes", "Yes"} {
		assert.True(t, parseBool(value), value)
	}
	for _, value := range []string{"false", "0", "no", "on", ""} {
		assert.False(t, parseBool(value), value)
	}
}

func TestNewLogger(t *testing.T) {
	tests := []struct {
		level   string
		enabled slog.Level
		blocked slog.Level
	}{
		{level: "", enabled: slog.LevelInfo, blocked: slog.LevelDebug},
		{level: "DEBUG", enabled: slog.LevelDebug, blocked: slog.LevelDebug - 1},
		{level: "info", enabled: slog.LevelInfo, blocked: slog.LevelDebug},
		{level: "Warn", enabled: slog.LevelWarn, blocked: slog.LevelInfo},
		{level: "warning", enabled: slog.LevelWarn, blocked: slog.LevelInfo},
		{level: "error", enabled: slog.LevelError, blocked: slog.LevelWarn},
		{level: "FATAL", enabled: slog.LevelError, blocked: slog.LevelWarn},
		{level: "bogus", enabled: slog.LevelInfo, blocked: slog.LevelDebug},
	}
	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			handler := newLogger(tt.level, &bytes.Buffer{}).Handler()
			assert.True(t, handler.Enabled(context.Background(), tt.enabled))
			assert.False(t, handler.Enabled(context.Background(), tt.blocked))
		})
	}

	t.Run("none discards everything", func(t *testing.T) {
		handler := newLogger("none", &bytes.Buffer{}).Handler()
		assert.False(t, handler.Enabled(context.Background(), slog.LevelError))
	})

	t.Run("json output", func(t *testing.T) {
		var buf bytes.Buffer
		newLogger("info", &buf).Info("hello")
		assert.Contains(t, buf.String(), `"msg":"hello"`)
	})
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	health(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "OK", rec.Body.String())
}
