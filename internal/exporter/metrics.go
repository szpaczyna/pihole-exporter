package exporter

import "github.com/prometheus/client_golang/prometheus"

const (
	clientLabel    = "client"
	componentLabel = "component"
	coreLabel      = "core"
	domainLabel    = "domain"
	endpointLabel  = "endpoint"
	expiresLabel   = "expires"
	ftlLabel       = "ftl"
	goVersionLabel = "goversion"
	hostnameLabel  = "hostname"
	ipLabel        = "ip"
	macLabel       = "mac"
	nameLabel      = "name"
	portLabel      = "port"
	statusLabel    = "status"
	typeLabel      = "type"
	upstreamLabel  = "upstream"
	versionLabel   = "version"
	webLabel       = "web"
)

type metricName string

const (
	// nbx3/pihole-exporter compatible
	metricNameDNSQueriesTotal           metricName = "pihole_dns_queries_total"
	metricNameAdsBlockedTotal           metricName = "pihole_ads_blocked_total"
	metricNameAdsPercentage             metricName = "pihole_ads_percentage"
	metricNameUniqueDomains             metricName = "pihole_unique_domains"
	metricNameQueriesForwarded          metricName = "pihole_queries_forwarded"
	metricNameQueriesCached             metricName = "pihole_queries_cached"
	metricNameQueryFrequency            metricName = "pihole_query_frequency"
	metricNameQueryType                 metricName = "pihole_query_type"
	metricNameReplyType                 metricName = "pihole_reply_type"
	metricNameClientsEverSeen           metricName = "pihole_clients_ever_seen"
	metricNameUniqueClients             metricName = "pihole_unique_clients"
	metricNameDomainsBlocked            metricName = "pihole_domains_blocked"
	metricNameBlockingEnabled           metricName = "pihole_blocking_enabled"
	metricNameTopQueries                metricName = "pihole_top_queries"
	metricNameTopAds                    metricName = "pihole_top_ads"
	metricNameTopSources                metricName = "pihole_top_sources"
	metricNameTopSourcesBlocked         metricName = "pihole_top_sources_blocked"
	metricNameUpstreamQueries           metricName = "pihole_upstream_queries"
	metricNameUpstreamResponseTime      metricName = "pihole_upstream_response_time_seconds"
	metricNameDHCPLeasesTotal           metricName = "pihole_dhcp_leases_total"
	metricNameDHCPLease                 metricName = "pihole_dhcp_lease"
	metricNameNetworkDevicesTotal       metricName = "pihole_network_devices_total"
	metricNameVersionInfo               metricName = "pihole_version_info"
	metricNameSystemUptime              metricName = "pihole_system_uptime_seconds"
	metricNameSystemMemoryUsage         metricName = "pihole_system_memory_usage_percent"
	metricNameSystemCPUUsage            metricName = "pihole_system_cpu_usage_percent"
	metricNameSystemTemperature         metricName = "pihole_system_temperature_celsius"
	metricNameDatabaseSize              metricName = "pihole_database_size_bytes"
	metricNameDatabaseQueries           metricName = "pihole_database_queries"
	metricNameFTLPID                    metricName = "pihole_ftl_pid"
	metricNameFTLDatabaseGravity        metricName = "pihole_ftl_database_gravity"
	metricNameFTLDatabaseGroups         metricName = "pihole_ftl_database_groups"
	metricNameFTLDatabaseLists          metricName = "pihole_ftl_database_lists"
	metricNameFTLDatabaseClients        metricName = "pihole_ftl_database_clients"
	metricNameFTLDatabaseDomainsAllowed metricName = "pihole_ftl_database_domains_allowed"
	metricNameFTLDatabaseDomainsDenied  metricName = "pihole_ftl_database_domains_denied"
	metricNameGroupsTotal               metricName = "pihole_groups_total"
	metricNameGravityListsTotal         metricName = "pihole_gravity_lists_total"
	metricNameDomainsAllowTotal         metricName = "pihole_domains_allow_total"
	metricNameDomainsDenyTotal          metricName = "pihole_domains_deny_total"
	metricNameMessagesTotal             metricName = "pihole_messages_total"
	metricNameScrapeDuration            metricName = "pihole_exporter_scrape_duration_seconds"
	metricNameScrapeSuccess             metricName = "pihole_exporter_scrape_success"

	// added by this exporter
	metricNameEndpointUp                metricName = "pihole_exporter_endpoint_up"
	metricNameBuildInfo                 metricName = "pihole_exporter_build_info"
	metricNameQueryStatus               metricName = "pihole_query_status"
	metricNameGravityLastUpdate         metricName = "pihole_gravity_last_update_timestamp_seconds"
	metricNameBlockingTimer             metricName = "pihole_blocking_timer_seconds"
	metricNameUpdateAvailable           metricName = "pihole_update_available"
	metricNameFTLUptime                 metricName = "pihole_ftl_uptime_seconds"
	metricNameDNSCacheSize              metricName = "pihole_dns_cache_size"
	metricNameDNSCacheInserted          metricName = "pihole_dns_cache_inserted"
	metricNameDNSCacheEvicted           metricName = "pihole_dns_cache_evicted"
	metricNameDNSCacheExpired           metricName = "pihole_dns_cache_expired"
	metricNameDNSCacheImmortal          metricName = "pihole_dns_cache_immortal"
	metricNameDNSReplies                metricName = "pihole_dns_replies"
	metricNameSystemLoad1               metricName = "pihole_system_load1"
	metricNameSystemLoad5               metricName = "pihole_system_load5"
	metricNameSystemLoad15              metricName = "pihole_system_load15"
	metricNameFTLCPUUsage               metricName = "pihole_ftl_cpu_usage_percent"
	metricNameFTLMemoryUsage            metricName = "pihole_ftl_memory_usage_percent"
	metricNameUpstreamResponseStddev    metricName = "pihole_upstream_response_time_stddev_seconds"
	metricNameDatabaseQueriesDisk       metricName = "pihole_database_queries_disk"
	metricNameFTLDatabaseRegexAllowed   metricName = "pihole_ftl_database_regex_allowed"
	metricNameFTLDatabaseRegexDenied    metricName = "pihole_ftl_database_regex_denied"
	metricNameDHCPMessages              metricName = "pihole_dhcp_messages"
	metricNameSystemTemperatureHotLimit metricName = "pihole_system_temperature_hot_limit_celsius"
)

type descConfig struct {
	Metric         metricName
	Help           string
	VariableLabels []string
}

var upstreamLabels = []string{upstreamLabel, nameLabel, portLabel}

// Help strings of the nbx3-compatible metrics are copied verbatim from nbx3/pihole-exporter v1.2.0.
var descConfigs = []descConfig{
	{Metric: metricNameDNSQueriesTotal, Help: "Total DNS queries"},
	{Metric: metricNameAdsBlockedTotal, Help: "Total ads blocked"},
	{Metric: metricNameAdsPercentage, Help: "Percentage of queries blocked"},
	{Metric: metricNameUniqueDomains, Help: "Unique domains queried"},
	{Metric: metricNameQueriesForwarded, Help: "Queries forwarded to upstream"},
	{Metric: metricNameQueriesCached, Help: "Queries answered from cache"},
	{Metric: metricNameQueryFrequency, Help: "DNS queries per second"},
	{Metric: metricNameQueryType, Help: "Query count by type", VariableLabels: []string{typeLabel}},
	{Metric: metricNameReplyType, Help: "Reply count by type", VariableLabels: []string{typeLabel}},
	{Metric: metricNameClientsEverSeen, Help: "Total clients ever seen"},
	{Metric: metricNameUniqueClients, Help: "Unique active clients"},
	{Metric: metricNameDomainsBlocked, Help: "Domains on blocklist (gravity)"},
	{Metric: metricNameBlockingEnabled, Help: "Whether blocking is enabled (1=yes, 0=no)"},
	{Metric: metricNameTopQueries, Help: "Top permitted domain query count", VariableLabels: []string{domainLabel}},
	{Metric: metricNameTopAds, Help: "Top blocked domain count", VariableLabels: []string{domainLabel}},
	{Metric: metricNameTopSources, Help: "Top client query count", VariableLabels: []string{clientLabel, nameLabel}},
	{Metric: metricNameTopSourcesBlocked, Help: "Top blocked client count", VariableLabels: []string{clientLabel, nameLabel}},
	{Metric: metricNameUpstreamQueries, Help: "Queries sent to upstream", VariableLabels: upstreamLabels},
	{Metric: metricNameUpstreamResponseTime, Help: "Upstream avg response time", VariableLabels: upstreamLabels},
	{Metric: metricNameDHCPLeasesTotal, Help: "Number of active DHCP leases"},
	{Metric: metricNameDHCPLease, Help: "DHCP lease info (value=1)", VariableLabels: []string{ipLabel, macLabel, hostnameLabel, expiresLabel}},
	{Metric: metricNameNetworkDevicesTotal, Help: "Discovered network devices"},
	{Metric: metricNameVersionInfo, Help: "Version info (value=1)", VariableLabels: []string{ftlLabel, webLabel, coreLabel}},
	{Metric: metricNameSystemUptime, Help: "System uptime in seconds"},
	{Metric: metricNameSystemMemoryUsage, Help: "Memory usage percentage"},
	{Metric: metricNameSystemCPUUsage, Help: "CPU usage percentage"},
	{Metric: metricNameSystemTemperature, Help: "CPU temperature"},
	{Metric: metricNameDatabaseSize, Help: "FTL database size"},
	{Metric: metricNameDatabaseQueries, Help: "Queries in database"},
	{Metric: metricNameFTLPID, Help: "FTL process ID"},
	{Metric: metricNameFTLDatabaseGravity, Help: "Gravity database entries"},
	{Metric: metricNameFTLDatabaseGroups, Help: "Groups in database"},
	{Metric: metricNameFTLDatabaseLists, Help: "Lists in database"},
	{Metric: metricNameFTLDatabaseClients, Help: "Clients in database"},
	{Metric: metricNameFTLDatabaseDomainsAllowed, Help: "Allowed domains in database"},
	{Metric: metricNameFTLDatabaseDomainsDenied, Help: "Denied domains in database"},
	{Metric: metricNameGroupsTotal, Help: "Number of groups"},
	{Metric: metricNameGravityListsTotal, Help: "Number of configured adlists"},
	{Metric: metricNameDomainsAllowTotal, Help: "Allowlisted domains"},
	{Metric: metricNameDomainsDenyTotal, Help: "Denylisted domains"},
	{Metric: metricNameMessagesTotal, Help: "System messages/warnings"},
	{Metric: metricNameScrapeDuration, Help: "Time taken to scrape Pi-hole"},
	{Metric: metricNameScrapeSuccess, Help: "Whether last scrape succeeded (1/0)"},

	{Metric: metricNameEndpointUp, Help: "Whether the last request to a Pi-hole API endpoint succeeded (1/0)", VariableLabels: []string{endpointLabel}},
	{Metric: metricNameBuildInfo, Help: "Exporter build info (value=1)", VariableLabels: []string{versionLabel, goVersionLabel}},
	{Metric: metricNameQueryStatus, Help: "Query count by status", VariableLabels: []string{statusLabel}},
	{Metric: metricNameGravityLastUpdate, Help: "Unix time of the last gravity update"},
	{Metric: metricNameBlockingTimer, Help: "Seconds until the blocking timer reverts the blocking state"},
	{Metric: metricNameUpdateAvailable, Help: "Whether a newer version is available (1=yes, 0=no)", VariableLabels: []string{componentLabel}},
	{Metric: metricNameFTLUptime, Help: "FTL uptime in seconds"},
	{Metric: metricNameDNSCacheSize, Help: "DNS cache size"},
	{Metric: metricNameDNSCacheInserted, Help: "DNS cache insertions since FTL start"},
	{Metric: metricNameDNSCacheEvicted, Help: "DNS cache entries evicted before expiry since FTL start"},
	{Metric: metricNameDNSCacheExpired, Help: "DNS cache entries expired since FTL start"},
	{Metric: metricNameDNSCacheImmortal, Help: "DNS cache entries that never expire"},
	{Metric: metricNameDNSReplies, Help: "DNS replies by type since FTL start", VariableLabels: []string{typeLabel}},
	{Metric: metricNameSystemLoad1, Help: "System load average over 1 minute"},
	{Metric: metricNameSystemLoad5, Help: "System load average over 5 minutes"},
	{Metric: metricNameSystemLoad15, Help: "System load average over 15 minutes"},
	{Metric: metricNameFTLCPUUsage, Help: "FTL CPU usage percentage"},
	{Metric: metricNameFTLMemoryUsage, Help: "FTL memory usage percentage"},
	{Metric: metricNameUpstreamResponseStddev, Help: "Upstream response time standard deviation", VariableLabels: upstreamLabels},
	{Metric: metricNameDatabaseQueriesDisk, Help: "Queries in on-disk database"},
	{Metric: metricNameFTLDatabaseRegexAllowed, Help: "Allowed regex filters in database"},
	{Metric: metricNameFTLDatabaseRegexDenied, Help: "Denied regex filters in database"},
	{Metric: metricNameDHCPMessages, Help: "DHCP messages by type since FTL start", VariableLabels: []string{typeLabel}},
	{Metric: metricNameSystemTemperatureHotLimit, Help: "CPU temperature hot limit"},
}

var descs = descByMetricName(descConfigs)

func descByMetricName(descConfigs []descConfig) map[metricName]*prometheus.Desc {
	var result = make(map[metricName]*prometheus.Desc)
	for _, config := range descConfigs {
		result[config.Metric] = prometheus.NewDesc(
			string(config.Metric),
			config.Help,
			config.VariableLabels,
			nil,
		)
	}
	return result
}
