package exporter

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/szpaczyna/pihole-exporter/pkg/pihole"
)

type PiholeClient interface {
	Summary(ctx context.Context) (*pihole.Summary, error)
	Blocking(ctx context.Context) (*pihole.Blocking, error)
	TopDomains(ctx context.Context, blocked bool) (*pihole.TopDomains, error)
	TopClients(ctx context.Context, blocked bool) (*pihole.TopClients, error)
	Upstreams(ctx context.Context) (*pihole.Upstreams, error)
	DHCPLeases(ctx context.Context) (*pihole.DHCPLeases, error)
	NetworkDevices(ctx context.Context) (*pihole.NetworkDevices, error)
	Version(ctx context.Context) (*pihole.Version, error)
	System(ctx context.Context) (*pihole.System, error)
	Sensors(ctx context.Context) (*pihole.Sensors, error)
	Database(ctx context.Context) (*pihole.Database, error)
	FTL(ctx context.Context) (*pihole.FTL, error)
	Metrics(ctx context.Context) (*pihole.Metrics, error)
	MessagesCount(ctx context.Context) (*pihole.MessagesCount, error)
	Groups(ctx context.Context) (*pihole.Groups, error)
	Lists(ctx context.Context) (*pihole.Lists, error)
	AllowedDomains(ctx context.Context) (*pihole.Domains, error)
	DeniedDomains(ctx context.Context) (*pihole.Domains, error)
}

type Options struct {
	CacheTTL      time.Duration
	ScrapeTimeout time.Duration
	Version       string
	GoVersion     string
}

// Exporter implements prometheus.Collector
type Exporter struct {
	client PiholeClient
	logger *slog.Logger
	opts   Options
	now    func() time.Time

	// mutex serializes scrapes so concurrent Prometheus requests never hit FTL in parallel.
	mutex  sync.Mutex
	cached *snapshot
}

func New(client PiholeClient, logger *slog.Logger, opts Options) *Exporter {
	return &Exporter{client: client, logger: logger, opts: opts, now: time.Now}
}

type snapshot struct {
	start    time.Time
	duration time.Duration
	success  bool
	up       []bool

	summary         *pihole.Summary
	blocking        *pihole.Blocking
	topDomains      *pihole.TopDomains
	topDomainsBlock *pihole.TopDomains
	topClients      *pihole.TopClients
	topClientsBlock *pihole.TopClients
	upstreams       *pihole.Upstreams
	dhcpLeases      *pihole.DHCPLeases
	networkDevices  *pihole.NetworkDevices
	version         *pihole.Version
	system          *pihole.System
	sensors         *pihole.Sensors
	database        *pihole.Database
	ftl             *pihole.FTL
	metrics         *pihole.Metrics
	messagesCount   *pihole.MessagesCount
	groups          *pihole.Groups
	lists           *pihole.Lists
	allowedDomains  *pihole.Domains
	deniedDomains   *pihole.Domains
}

type endpoint struct {
	name  string
	fetch func(ctx context.Context, c PiholeClient, s *snapshot) error
}

var endpoints = []endpoint{
	{"stats_summary", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.summary, err = c.Summary(ctx)
		return err
	}},
	{"dns_blocking", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.blocking, err = c.Blocking(ctx)
		return err
	}},
	{"stats_top_domains", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.topDomains, err = c.TopDomains(ctx, false)
		return err
	}},
	{"stats_top_domains_blocked", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.topDomainsBlock, err = c.TopDomains(ctx, true)
		return err
	}},
	{"stats_top_clients", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.topClients, err = c.TopClients(ctx, false)
		return err
	}},
	{"stats_top_clients_blocked", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.topClientsBlock, err = c.TopClients(ctx, true)
		return err
	}},
	{"stats_upstreams", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.upstreams, err = c.Upstreams(ctx)
		return err
	}},
	{"dhcp_leases", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.dhcpLeases, err = c.DHCPLeases(ctx)
		return err
	}},
	{"network_devices", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.networkDevices, err = c.NetworkDevices(ctx)
		return err
	}},
	{"info_version", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.version, err = c.Version(ctx)
		return err
	}},
	{"info_system", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.system, err = c.System(ctx)
		return err
	}},
	{"info_sensors", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.sensors, err = c.Sensors(ctx)
		return err
	}},
	{"info_database", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.database, err = c.Database(ctx)
		return err
	}},
	{"info_ftl", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.ftl, err = c.FTL(ctx)
		return err
	}},
	{"info_metrics", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.metrics, err = c.Metrics(ctx)
		return err
	}},
	{"info_messages_count", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.messagesCount, err = c.MessagesCount(ctx)
		return err
	}},
	{"groups", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.groups, err = c.Groups(ctx)
		return err
	}},
	{"lists", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.lists, err = c.Lists(ctx)
		return err
	}},
	{"domains_allow", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.allowedDomains, err = c.AllowedDomains(ctx)
		return err
	}},
	{"domains_deny", func(ctx context.Context, c PiholeClient, s *snapshot) (err error) {
		s.deniedDomains, err = c.DeniedDomains(ctx)
		return err
	}},
}

func (e *Exporter) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range descs {
		ch <- desc
	}
}

func (e *Exporter) Collect(ch chan<- prometheus.Metric) {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	s := e.cached
	if s != nil && e.now().Sub(s.start) < e.opts.CacheTTL {
		e.logger.Debug("serving cached snapshot")
	} else {
		s = e.fetch()
		e.cached = nil
		// Failed snapshots are not cached so the next scrape retries.
		if s.success && e.opts.CacheTTL > 0 {
			e.cached = s
		}
	}

	e.emit(&emitter{ch: ch, logger: e.logger, seen: map[string]struct{}{}}, s)
}

func (e *Exporter) fetch() *snapshot {
	s := &snapshot{start: e.now(), success: true, up: make([]bool, len(endpoints))}
	ctx, cancel := context.WithTimeout(context.Background(), e.opts.ScrapeTimeout)
	defer cancel()

	aborted := false
	for i, ep := range endpoints {
		if aborted {
			continue
		}
		err := ep.fetch(ctx, e.client, s)
		if err == nil {
			s.up[i] = true
			continue
		}
		s.success = false
		e.logger.Error("error fetching Pi-hole endpoint", "endpoint", ep.name, "err", err)
		// Without a session or time budget the remaining requests would fail the same way.
		if errors.Is(err, pihole.ErrAuth) || ctx.Err() != nil {
			aborted = true
		}
	}

	s.duration = e.now().Sub(s.start)
	e.logger.Debug("scrape finished", "success", s.success, "durationSeconds", s.duration.Seconds())
	return s
}

type emitter struct {
	ch     chan<- prometheus.Metric
	logger *slog.Logger
	seen   map[string]struct{}
}

func (m *emitter) value(name metricName, value float64, labels ...string) {
	// A repeated label set makes the registry fail the whole scrape, so keep the first one.
	key := string(name) + "\xff" + strings.Join(labels, "\xff")
	if _, ok := m.seen[key]; ok {
		m.logger.Debug("dropping duplicate series", "metric", string(name), "labels", labels)
		return
	}
	m.seen[key] = struct{}{}
	m.ch <- prometheus.MustNewConstMetric(descs[name], prometheus.GaugeValue, value, labels...)
}

func (m *emitter) gauge(name metricName, value *float64, labels ...string) {
	if value != nil {
		m.value(name, *value, labels...)
	}
}

// count emits the length of a list, or nothing when the API omitted the list.
func count[T any](m *emitter, name metricName, items []T) {
	if items != nil {
		m.value(name, float64(len(items)))
	}
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (e *Exporter) emit(m *emitter, s *snapshot) {
	emitSummary(m, s.summary)
	emitBlocking(m, s.blocking)
	emitTopDomains(m, metricNameTopQueries, s.topDomains)
	emitTopDomains(m, metricNameTopAds, s.topDomainsBlock)
	emitTopClients(m, metricNameTopSources, s.topClients)
	emitTopClients(m, metricNameTopSourcesBlocked, s.topClientsBlock)
	emitUpstreams(m, s.upstreams)
	emitDHCPLeases(m, s.dhcpLeases)
	if s.networkDevices != nil {
		count(m, metricNameNetworkDevicesTotal, s.networkDevices.Devices)
	}
	emitVersion(m, s.version)
	emitSystem(m, s.system)
	emitSensors(m, s.sensors)
	if d := s.database; d != nil {
		m.gauge(metricNameDatabaseSize, d.Size)
		m.gauge(metricNameDatabaseQueries, d.Queries)
		m.gauge(metricNameDatabaseQueriesDisk, d.QueriesDisk)
	}
	emitFTL(m, s.ftl)
	emitMetrics(m, s.metrics)
	if s.messagesCount != nil {
		m.gauge(metricNameMessagesTotal, s.messagesCount.Count)
	}
	if s.groups != nil {
		count(m, metricNameGroupsTotal, s.groups.Groups)
	}
	if s.lists != nil {
		count(m, metricNameGravityListsTotal, s.lists.Lists)
	}
	if s.allowedDomains != nil {
		count(m, metricNameDomainsAllowTotal, s.allowedDomains.Domains)
	}
	if s.deniedDomains != nil {
		count(m, metricNameDomainsDenyTotal, s.deniedDomains.Domains)
	}

	for i, ep := range endpoints {
		m.value(metricNameEndpointUp, boolValue(s.up[i]), ep.name)
	}
	m.value(metricNameBuildInfo, 1, e.opts.Version, e.opts.GoVersion)
	m.value(metricNameScrapeDuration, s.duration.Seconds())
	m.value(metricNameScrapeSuccess, boolValue(s.success))
}

func emitSummary(m *emitter, s *pihole.Summary) {
	if s == nil {
		return
	}
	if q := s.Queries; q != nil {
		m.gauge(metricNameDNSQueriesTotal, q.Total)
		m.gauge(metricNameAdsBlockedTotal, q.Blocked)
		m.gauge(metricNameAdsPercentage, q.PercentBlocked)
		m.gauge(metricNameUniqueDomains, q.UniqueDomains)
		m.gauge(metricNameQueriesForwarded, q.Forwarded)
		m.gauge(metricNameQueriesCached, q.Cached)
		m.gauge(metricNameQueryFrequency, q.Frequency)
		for key, value := range q.Types {
			m.gauge(metricNameQueryType, value, key)
		}
		for key, value := range q.Replies {
			m.gauge(metricNameReplyType, value, key)
		}
		for key, value := range q.Status {
			m.gauge(metricNameQueryStatus, value, key)
		}
	}
	if c := s.Clients; c != nil {
		m.gauge(metricNameClientsEverSeen, c.Total)
		m.gauge(metricNameUniqueClients, c.Active)
	}
	if g := s.Gravity; g != nil {
		m.gauge(metricNameDomainsBlocked, g.DomainsBeingBlocked)
		// FTL reports 0 when the last gravity run is unknown.
		if g.LastUpdate != nil && *g.LastUpdate > 0 {
			m.gauge(metricNameGravityLastUpdate, g.LastUpdate)
		}
	}
}

func emitBlocking(m *emitter, b *pihole.Blocking) {
	if b == nil {
		return
	}
	if b.Blocking != nil {
		m.value(metricNameBlockingEnabled, boolValue(*b.Blocking == "enabled"))
	}
	m.gauge(metricNameBlockingTimer, b.Timer)
}

func emitTopDomains(m *emitter, name metricName, t *pihole.TopDomains) {
	if t == nil {
		return
	}
	for _, d := range t.Domains {
		if d.Domain != "" {
			m.gauge(name, d.Count, d.Domain)
		}
	}
}

func emitTopClients(m *emitter, name metricName, t *pihole.TopClients) {
	if t == nil {
		return
	}
	for _, c := range t.Clients {
		if c.IP != "" {
			m.gauge(name, c.Count, c.IP, c.Name)
		}
	}
}

func emitUpstreams(m *emitter, u *pihole.Upstreams) {
	if u == nil {
		return
	}
	for _, up := range u.Upstreams {
		if up.IP == "" {
			continue
		}
		port := ""
		if up.Port != nil {
			port = strconv.Itoa(*up.Port)
		}
		m.gauge(metricNameUpstreamQueries, up.Count, up.IP, up.Name, port)
		if st := up.Statistics; st != nil {
			m.gauge(metricNameUpstreamResponseTime, st.Response, up.IP, up.Name, port)
			m.gauge(metricNameUpstreamResponseStddev, st.Variance, up.IP, up.Name, port)
		}
	}
}

func emitDHCPLeases(m *emitter, d *pihole.DHCPLeases) {
	if d == nil || d.Leases == nil {
		return
	}
	m.value(metricNameDHCPLeasesTotal, float64(len(d.Leases)))
	for _, l := range d.Leases {
		expires := "0"
		if l.Expires != nil {
			expires = strconv.FormatInt(int64(*l.Expires), 10)
		}
		m.value(metricNameDHCPLease, 1, l.IP, l.Hwaddr, l.Name, expires)
	}
}

// knownVersion treats JSON null and the string "null" (sent for web on some installs) as unknown.
func knownVersion(v *string) bool {
	return v != nil && *v != "" && *v != "null"
}

func localVersion(c *pihole.VersionComponent) *string {
	if c == nil || c.Local == nil {
		return nil
	}
	return c.Local.Version
}

func remoteVersion(c *pihole.VersionComponent) *string {
	if c == nil || c.Remote == nil {
		return nil
	}
	return c.Remote.Version
}

func emitVersion(m *emitter, v *pihole.Version) {
	if v == nil || v.Version == nil {
		return
	}
	vc := v.Version
	label := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	m.value(metricNameVersionInfo, 1, label(localVersion(vc.FTL)), label(localVersion(vc.Web)), label(localVersion(vc.Core)))

	update := func(component string, local, remote *string) {
		if knownVersion(local) && knownVersion(remote) {
			m.value(metricNameUpdateAvailable, boolValue(*local != *remote), component)
		}
	}
	update("core", localVersion(vc.Core), remoteVersion(vc.Core))
	update("web", localVersion(vc.Web), remoteVersion(vc.Web))
	update("ftl", localVersion(vc.FTL), remoteVersion(vc.FTL))
	if vc.Docker != nil {
		update("docker", vc.Docker.Local, vc.Docker.Remote)
	}
}

func emitSystem(m *emitter, s *pihole.System) {
	if s == nil || s.System == nil {
		return
	}
	sys := s.System
	m.gauge(metricNameSystemUptime, sys.Uptime)
	if sys.Memory != nil && sys.Memory.RAM != nil {
		ram := sys.Memory.RAM
		if ram.Used != nil && ram.Total != nil && *ram.Total > 0 {
			m.value(metricNameSystemMemoryUsage, *ram.Used / *ram.Total * 100)
		}
	}
	if cpu := sys.CPU; cpu != nil {
		m.gauge(metricNameSystemCPUUsage, cpu.Percent)
		if cpu.Load != nil {
			for i, name := range []metricName{metricNameSystemLoad1, metricNameSystemLoad5, metricNameSystemLoad15} {
				if i < len(cpu.Load.Raw) {
					m.value(name, cpu.Load.Raw[i])
				}
			}
		}
	}
	if ftl := sys.FTL; ftl != nil {
		m.gauge(metricNameFTLCPUUsage, ftl.CPUPercent)
		m.gauge(metricNameFTLMemoryUsage, ftl.MemPercent)
	}
}

func toCelsius(value float64, unit *string) (float64, bool) {
	if unit == nil {
		return value, true
	}
	switch *unit {
	case "C":
		return value, true
	case "F":
		return (value - 32) * 5 / 9, true
	case "K":
		return value - 273.15, true
	default:
		return 0, false
	}
}

func emitSensors(m *emitter, s *pihole.Sensors) {
	if s == nil || s.Sensors == nil {
		return
	}
	for name, value := range map[metricName]*float64{
		metricNameSystemTemperature:         s.Sensors.CPUTemp,
		metricNameSystemTemperatureHotLimit: s.Sensors.HotLimit,
	} {
		if value == nil {
			continue
		}
		if celsius, ok := toCelsius(*value, s.Sensors.Unit); ok {
			m.value(name, celsius)
		} else {
			m.logger.Debug("unknown temperature unit", "unit", *s.Sensors.Unit)
		}
	}
}

func emitFTL(m *emitter, f *pihole.FTL) {
	if f == nil || f.FTL == nil {
		return
	}
	ftl := f.FTL
	m.gauge(metricNameFTLPID, ftl.PID)
	if ftl.Uptime != nil {
		m.value(metricNameFTLUptime, *ftl.Uptime/1000)
	}
	db := ftl.Database
	if db == nil {
		return
	}
	m.gauge(metricNameFTLDatabaseGravity, db.Gravity)
	m.gauge(metricNameFTLDatabaseGroups, db.Groups)
	m.gauge(metricNameFTLDatabaseLists, db.Lists)
	m.gauge(metricNameFTLDatabaseClients, db.Clients)
	emitDBCounts(m, db.Domains, metricNameFTLDatabaseDomainsAllowed, metricNameFTLDatabaseDomainsDenied)
	emitDBCounts(m, db.Regex, metricNameFTLDatabaseRegexAllowed, metricNameFTLDatabaseRegexDenied)
}

func emitDBCounts(m *emitter, c *pihole.FTLDBCounts, allowed, denied metricName) {
	if c == nil {
		return
	}
	if c.Allowed != nil {
		m.gauge(allowed, c.Allowed.Total)
	}
	if c.Denied != nil {
		m.gauge(denied, c.Denied.Total)
	}
}

func emitMetrics(m *emitter, mt *pihole.Metrics) {
	if mt == nil || mt.Metrics == nil {
		return
	}
	if dns := mt.Metrics.DNS; dns != nil {
		if c := dns.Cache; c != nil {
			m.gauge(metricNameDNSCacheSize, c.Size)
			m.gauge(metricNameDNSCacheInserted, c.Inserted)
			m.gauge(metricNameDNSCacheEvicted, c.Evicted)
			m.gauge(metricNameDNSCacheExpired, c.Expired)
			m.gauge(metricNameDNSCacheImmortal, c.Immortal)
		}
		if r := dns.Replies; r != nil {
			m.gauge(metricNameDNSReplies, r.Forwarded, "forwarded")
			m.gauge(metricNameDNSReplies, r.Unanswered, "unanswered")
			m.gauge(metricNameDNSReplies, r.Local, "local")
			m.gauge(metricNameDNSReplies, r.Optimized, "optimized")
			m.gauge(metricNameDNSReplies, r.Auth, "auth")
		}
	}
	if d := mt.Metrics.DHCP; d != nil {
		for label, value := range map[string]*float64{
			"ack": d.Ack, "nak": d.Nak, "decline": d.Decline, "offer": d.Offer,
			"discover": d.Discover, "inform": d.Inform, "request": d.Request,
			"release": d.Release, "noanswer": d.Noanswer, "bootp": d.Bootp, "pxe": d.PXE,
		} {
			m.gauge(metricNameDHCPMessages, value, label)
		}
	}
}
