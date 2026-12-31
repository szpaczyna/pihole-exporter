package exporter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/testutil"
	promclient "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/szpaczyna/pihole-exporter/pkg/pihole"
)

var update = flag.Bool("update", false, "rewrite testdata/metrics.golden from the fixtures")

const (
	fixtureDir = "../../pkg/pihole/testdata"
	goldenPath = "testdata/metrics.golden"
	absentPath = "testdata/golden-absent.txt"
)

// fakeClient serves the live fixtures, with per-endpoint overrides, errors and hangs.
type fakeClient struct {
	mutex    sync.Mutex
	calls    int
	fixtures map[string]string
	errs     map[string]error
	hang     map[string]bool
}

func (f *fakeClient) callCount() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.calls
}

func load[T any](ctx context.Context, f *fakeClient, name string) (*T, error) {
	f.mutex.Lock()
	f.calls++
	file := name
	if override, ok := f.fixtures[name]; ok {
		file = override
	}
	err, hang := f.errs[name], f.hang[name]
	f.mutex.Unlock()

	if err != nil {
		return nil, err
	}
	if hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	data, err := os.ReadFile(filepath.Join(fixtureDir, file+".json"))
	if err != nil {
		return nil, err
	}
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("error decoding %s: %w", file, err)
	}
	return &result, nil
}

func (f *fakeClient) Summary(ctx context.Context) (*pihole.Summary, error) {
	return load[pihole.Summary](ctx, f, "stats_summary")
}

func (f *fakeClient) Blocking(ctx context.Context) (*pihole.Blocking, error) {
	return load[pihole.Blocking](ctx, f, "dns_blocking")
}

func (f *fakeClient) TopDomains(ctx context.Context, blocked bool) (*pihole.TopDomains, error) {
	return load[pihole.TopDomains](ctx, f, fmt.Sprintf("stats_top_domains_blocked_%t_count_10", blocked))
}

func (f *fakeClient) TopClients(ctx context.Context, blocked bool) (*pihole.TopClients, error) {
	return load[pihole.TopClients](ctx, f, fmt.Sprintf("stats_top_clients_blocked_%t_count_10", blocked))
}

func (f *fakeClient) Upstreams(ctx context.Context) (*pihole.Upstreams, error) {
	return load[pihole.Upstreams](ctx, f, "stats_upstreams")
}

func (f *fakeClient) DHCPLeases(ctx context.Context) (*pihole.DHCPLeases, error) {
	return load[pihole.DHCPLeases](ctx, f, "dhcp_leases")
}

func (f *fakeClient) NetworkDevices(ctx context.Context) (*pihole.NetworkDevices, error) {
	return load[pihole.NetworkDevices](ctx, f, "network_devices")
}

func (f *fakeClient) Version(ctx context.Context) (*pihole.Version, error) {
	return load[pihole.Version](ctx, f, "info_version")
}

func (f *fakeClient) System(ctx context.Context) (*pihole.System, error) {
	return load[pihole.System](ctx, f, "info_system")
}

func (f *fakeClient) Sensors(ctx context.Context) (*pihole.Sensors, error) {
	return load[pihole.Sensors](ctx, f, "info_sensors")
}

func (f *fakeClient) Database(ctx context.Context) (*pihole.Database, error) {
	return load[pihole.Database](ctx, f, "info_database")
}

func (f *fakeClient) FTL(ctx context.Context) (*pihole.FTL, error) {
	return load[pihole.FTL](ctx, f, "info_ftl")
}

func (f *fakeClient) Metrics(ctx context.Context) (*pihole.Metrics, error) {
	return load[pihole.Metrics](ctx, f, "info_metrics")
}

func (f *fakeClient) MessagesCount(ctx context.Context) (*pihole.MessagesCount, error) {
	return load[pihole.MessagesCount](ctx, f, "info_messages_count")
}

func (f *fakeClient) Groups(ctx context.Context) (*pihole.Groups, error) {
	return load[pihole.Groups](ctx, f, "groups")
}

func (f *fakeClient) Lists(ctx context.Context) (*pihole.Lists, error) {
	return load[pihole.Lists](ctx, f, "lists")
}

func (f *fakeClient) AllowedDomains(ctx context.Context) (*pihole.Domains, error) {
	return load[pihole.Domains](ctx, f, "domains_allow")
}

func (f *fakeClient) DeniedDomains(ctx context.Context) (*pihole.Domains, error) {
	return load[pihole.Domains](ctx, f, "domains_deny")
}

type testClock struct{ now time.Time }

func newTestExporter(client PiholeClient, opts Options) (*Exporter, *testClock) {
	if opts.ScrapeTimeout == 0 {
		opts.ScrapeTimeout = 10 * time.Second
	}
	opts.Version = "test"
	opts.GoVersion = "go-test"
	clock := &testClock{now: time.Unix(1_798_700_000, 0)}
	e := New(client, slog.New(slog.DiscardHandler), opts)
	e.now = func() time.Time { return clock.now }
	return e, clock
}

func gather(t *testing.T, e *Exporter) map[string]*promclient.MetricFamily {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	require.NoError(t, reg.Register(e))
	mfs, err := reg.Gather()
	require.NoError(t, err)
	result := map[string]*promclient.MetricFamily{}
	for _, mf := range mfs {
		result[mf.GetName()] = mf
	}
	return result
}

// series returns the values of a family keyed by its label values joined with ",".
func series(mfs map[string]*promclient.MetricFamily, name metricName) map[string]float64 {
	mf, ok := mfs[string(name)]
	if !ok {
		return nil
	}
	result := map[string]float64{}
	for _, m := range mf.GetMetric() {
		var labels []string
		for _, l := range m.GetLabel() {
			labels = append(labels, l.GetName()+"="+l.GetValue())
		}
		result[strings.Join(labels, ",")] = m.GetGauge().GetValue()
	}
	return result
}

func single(t *testing.T, mfs map[string]*promclient.MetricFamily, name metricName) float64 {
	t.Helper()
	values := series(mfs, name)
	require.Len(t, values, 1, "family %s", name)
	return values[""]
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	require.NoError(t, scanner.Err())
	return lines
}

func TestGolden(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{}, Options{})

	if *update {
		reg := prometheus.NewRegistry()
		require.NoError(t, reg.Register(e))
		rec := httptest.NewRecorder()
		promhttp.HandlerFor(reg, promhttp.HandlerOpts{}).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
		require.NoError(t, os.WriteFile(goldenPath, rec.Body.Bytes(), 0o644))
	}

	golden, err := os.Open(goldenPath)
	require.NoError(t, err)
	defer golden.Close()
	require.NoError(t, testutil.CollectAndCompare(e, golden))
}

func TestGoldenCoverage(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{}, Options{})
	mfs := gather(t, e)

	absent := map[string]bool{}
	for _, name := range readLines(t, absentPath) {
		absent[name] = true
		assert.NotContains(t, mfs, name, "%s is listed as absent but the fixtures produce it", name)
	}
	for _, cfg := range descConfigs {
		_, inGolden := mfs[string(cfg.Metric)]
		assert.True(t, inGolden || absent[string(cfg.Metric)], "%s is neither in the golden output nor in golden-absent.txt", cfg.Metric)
	}
}

func TestLint(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{}, Options{})
	reg := prometheus.NewRegistry()
	require.NoError(t, reg.Register(e))

	problems, err := testutil.GatherAndLint(reg)
	require.NoError(t, err)
	for _, p := range problems {
		// nbx3 published these names as gauges; renaming them would break existing dashboards.
		if strings.Contains(p.Text, `non-counter metrics should not have "_total" suffix`) {
			continue
		}
		t.Errorf("lint %s: %s", p.Metric, p.Text)
	}
}

func TestEndpointFailure(t *testing.T) {
	client := &fakeClient{errs: map[string]error{"info_sensors": errors.New("GET /api/info/sensors: unexpected 500 status")}}
	e, _ := newTestExporter(client, Options{})
	mfs := gather(t, e)

	assert.NotContains(t, mfs, string(metricNameSystemTemperature))
	assert.NotContains(t, mfs, string(metricNameSystemTemperatureHotLimit))
	up := series(mfs, metricNameEndpointUp)
	assert.Equal(t, 0.0, up["endpoint=info_sensors"])
	assert.Equal(t, 1.0, up["endpoint=info_database"])
	assert.Equal(t, 0.0, single(t, mfs, metricNameScrapeSuccess))
	assert.Equal(t, 171531.0, single(t, mfs, metricNameDNSQueriesTotal))
	assert.Equal(t, len(endpoints), client.callCount(), "other endpoints are still fetched")
}

func TestDecodeError(t *testing.T) {
	client := &fakeClient{fixtures: map[string]string{"info_system": "info_system_broken_custom"}}
	e, _ := newTestExporter(client, Options{})
	mfs := gather(t, e)

	assert.NotContains(t, mfs, string(metricNameSystemUptime))
	assert.Equal(t, 0.0, series(mfs, metricNameEndpointUp)["endpoint=info_system"])
	assert.Equal(t, 0.0, single(t, mfs, metricNameScrapeSuccess))
}

func TestLoginFailure(t *testing.T) {
	client := &fakeClient{errs: map[string]error{"stats_summary": fmt.Errorf("%w: password incorrect", pihole.ErrAuth)}}
	e, _ := newTestExporter(client, Options{})
	mfs := gather(t, e)

	for name := range mfs {
		assert.True(t, strings.HasPrefix(name, "pihole_exporter_"), "unexpected family %s", name)
	}
	for labels, value := range series(mfs, metricNameEndpointUp) {
		assert.Equal(t, 0.0, value, labels)
	}
	assert.Len(t, series(mfs, metricNameEndpointUp), len(endpoints))
	assert.Equal(t, 0.0, single(t, mfs, metricNameScrapeSuccess))
	assert.Equal(t, 1, client.callCount(), "no further requests after a failed login")
}

func TestScrapeTimeout(t *testing.T) {
	client := &fakeClient{hang: map[string]bool{"stats_upstreams": true}}
	e, _ := newTestExporter(client, Options{ScrapeTimeout: 50 * time.Millisecond})
	mfs := gather(t, e)

	up := series(mfs, metricNameEndpointUp)
	assert.Equal(t, 1.0, up["endpoint=stats_summary"])
	assert.Equal(t, 0.0, up["endpoint=stats_upstreams"])
	assert.Equal(t, 0.0, up["endpoint=domains_deny"])
	assert.Equal(t, 0.0, single(t, mfs, metricNameScrapeSuccess))
	assert.Equal(t, 7, client.callCount(), "requests stop once the budget is spent")
	assert.Contains(t, mfs, string(metricNameDNSQueriesTotal))
}

func TestCache(t *testing.T) {
	t.Run("serves the snapshot within the TTL", func(t *testing.T) {
		client := &fakeClient{}
		e, clock := newTestExporter(client, Options{CacheTTL: 30 * time.Second})

		gather(t, e)
		assert.Equal(t, len(endpoints), client.callCount())

		clock.now = clock.now.Add(29 * time.Second)
		mfs := gather(t, e)
		assert.Equal(t, len(endpoints), client.callCount(), "no requests within the TTL")
		assert.Equal(t, 1.0, single(t, mfs, metricNameScrapeSuccess))
		assert.Equal(t, 171531.0, single(t, mfs, metricNameDNSQueriesTotal))

		clock.now = clock.now.Add(time.Second)
		gather(t, e)
		assert.Equal(t, 2*len(endpoints), client.callCount())
	})

	t.Run("does not cache a failed scrape", func(t *testing.T) {
		client := &fakeClient{errs: map[string]error{"lists": errors.New("boom")}}
		e, _ := newTestExporter(client, Options{CacheTTL: 30 * time.Second})

		gather(t, e)
		gather(t, e)
		assert.Equal(t, 2*len(endpoints), client.callCount())
	})

	t.Run("TTL 0 refetches every scrape", func(t *testing.T) {
		client := &fakeClient{}
		e, _ := newTestExporter(client, Options{})

		gather(t, e)
		gather(t, e)
		assert.Equal(t, 2*len(endpoints), client.callCount())
	})
}

func TestTemperature(t *testing.T) {
	tests := []struct {
		fixture  string
		temp     float64
		hotLimit float64
		hasTemp  bool
	}{
		{fixture: "info_sensors", temp: 47.774, hotLimit: 60, hasTemp: true},
		{fixture: "info_sensors_fahrenheit_custom", temp: 50, hotLimit: 60, hasTemp: true},
		{fixture: "info_sensors_kelvin_custom", temp: 50, hotLimit: 60, hasTemp: true},
		{fixture: "info_sensors_null_custom", hotLimit: 60},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"info_sensors": tt.fixture}}, Options{})
			mfs := gather(t, e)

			if tt.hasTemp {
				assert.InDelta(t, tt.temp, single(t, mfs, metricNameSystemTemperature), 1e-9)
			} else {
				assert.NotContains(t, mfs, string(metricNameSystemTemperature))
			}
			assert.InDelta(t, tt.hotLimit, single(t, mfs, metricNameSystemTemperatureHotLimit), 1e-9)
			assert.Equal(t, 1.0, single(t, mfs, metricNameScrapeSuccess))
		})
	}
}

func TestUpstreamPorts(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"stats_upstreams": "stats_upstreams_ports_custom"}}, Options{})
	mfs := gather(t, e)

	assert.Equal(t, map[string]float64{
		"name=router.lan,port=53,upstream=192.0.2.18":   10,
		"name=router.lan,port=5353,upstream=192.0.2.18": 20,
	}, series(mfs, metricNameUpstreamQueries))
	assert.Equal(t, map[string]float64{
		"name=router.lan,port=53,upstream=192.0.2.18":   0.002,
		"name=router.lan,port=5353,upstream=192.0.2.18": 0.003,
	}, series(mfs, metricNameUpstreamResponseTime))
	assert.Len(t, series(mfs, metricNameUpstreamResponseStddev), 2)
}

func TestLiveUpstreams(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{}, Options{})
	values := series(gather(t, e), metricNameUpstreamQueries)

	assert.Equal(t, 13715.0, values["name=blocklist,port=-1,upstream=blocklist"])
	assert.Equal(t, 92834.0, values["name=cache,port=-1,upstream=cache"])
	assert.Len(t, values, 7)
}

func TestDuplicateTopClient(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"stats_top_clients_blocked_false_count_10": "stats_top_clients_duplicate_custom"}}, Options{})
	mfs := gather(t, e)

	assert.Equal(t, map[string]float64{
		"client=192.0.2.1,name=host-1.lan": 100,
		"client=192.0.2.2,name=host-2.lan": 10,
	}, series(mfs, metricNameTopSources))
}

func TestBlockingTimer(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"dns_blocking": "dns_blocking_timer_custom"}}, Options{})
	mfs := gather(t, e)

	assert.Equal(t, 0.0, single(t, mfs, metricNameBlockingEnabled))
	assert.Equal(t, 42.5, single(t, mfs, metricNameBlockingTimer))
}

func TestDHCPLeases(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"dhcp_leases": "dhcp_leases_custom"}}, Options{})
	mfs := gather(t, e)

	assert.Equal(t, 2.0, single(t, mfs, metricNameDHCPLeasesTotal))
	assert.Equal(t, map[string]float64{
		"expires=1798710000,hostname=host-1.lan,ip=192.0.2.1,mac=02:00:00:00:00:01": 1,
		"expires=0,hostname=*,ip=192.0.2.2,mac=02:00:00:00:00:02":                   1,
	}, series(mfs, metricNameDHCPLease))
}

func TestUpdateAvailable(t *testing.T) {
	t.Run("live fixture", func(t *testing.T) {
		e, _ := newTestExporter(&fakeClient{}, Options{})
		mfs := gather(t, e)

		assert.Equal(t, map[string]float64{"component=core": 1, "component=ftl": 1}, series(mfs, metricNameUpdateAvailable))
		assert.Equal(t, map[string]float64{"core=v6.5,ftl=v6.8,web=null": 1}, series(mfs, metricNameVersionInfo))
	})

	t.Run("docker install", func(t *testing.T) {
		e, _ := newTestExporter(&fakeClient{fixtures: map[string]string{"info_version": "info_version_docker_custom"}}, Options{})
		mfs := gather(t, e)

		assert.Equal(t, map[string]float64{
			"component=core":   0,
			"component=web":    1,
			"component=ftl":    0,
			"component=docker": 1,
		}, series(mfs, metricNameUpdateAvailable))
	})
}

func TestUnits(t *testing.T) {
	e, _ := newTestExporter(&fakeClient{}, Options{})
	mfs := gather(t, e)

	assert.InDelta(t, 676488.463243532, single(t, mfs, metricNameFTLUptime), 1e-6)
	assert.InDelta(t, 291236.0/915508.0*100, single(t, mfs, metricNameSystemMemoryUsage), 1e-9)
	assert.Equal(t, 1798341557.0, single(t, mfs, metricNameGravityLastUpdate))
	assert.NotContains(t, series(mfs, metricNameDNSReplies), "type=sum")
	assert.Len(t, series(mfs, metricNameDHCPMessages), 11)
}
