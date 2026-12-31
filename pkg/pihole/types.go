package pihole

import "encoding/json"

// Pointer fields stay nil when the API omits a value or returns null, so the
// exporter can skip the series instead of reporting a fake zero.

type Summary struct {
	Queries *SummaryQueries `json:"queries"`
	Clients *SummaryClients `json:"clients"`
	Gravity *SummaryGravity `json:"gravity"`
}

type SummaryQueries struct {
	Total          *float64            `json:"total"`
	Blocked        *float64            `json:"blocked"`
	PercentBlocked *float64            `json:"percent_blocked"`
	UniqueDomains  *float64            `json:"unique_domains"`
	Forwarded      *float64            `json:"forwarded"`
	Cached         *float64            `json:"cached"`
	Frequency      *float64            `json:"frequency"`
	Types          map[string]*float64 `json:"types"`
	Status         map[string]*float64 `json:"status"`
	Replies        map[string]*float64 `json:"replies"`
}

type SummaryClients struct {
	Active *float64 `json:"active"`
	Total  *float64 `json:"total"`
}

type SummaryGravity struct {
	DomainsBeingBlocked *float64 `json:"domains_being_blocked"`
	LastUpdate          *float64 `json:"last_update"`
}

type Blocking struct {
	Blocking *string  `json:"blocking"`
	Timer    *float64 `json:"timer"`
}

type TopDomains struct {
	Domains []TopDomain `json:"domains"`
}

type TopDomain struct {
	Domain string   `json:"domain"`
	Count  *float64 `json:"count"`
}

type TopClients struct {
	Clients []TopClient `json:"clients"`
}

type TopClient struct {
	IP    string   `json:"ip"`
	Name  string   `json:"name"`
	Count *float64 `json:"count"`
}

type Upstreams struct {
	Upstreams []Upstream `json:"upstreams"`
}

type Upstream struct {
	IP         string              `json:"ip"`
	Name       string              `json:"name"`
	Port       *int                `json:"port"`
	Count      *float64            `json:"count"`
	Statistics *UpstreamStatistics `json:"statistics"`
}

type UpstreamStatistics struct {
	Response *float64 `json:"response"`
	Variance *float64 `json:"variance"`
}

type DHCPLeases struct {
	Leases []DHCPLease `json:"leases"`
}

type DHCPLease struct {
	Expires *float64 `json:"expires"`
	Name    string   `json:"name"`
	Hwaddr  string   `json:"hwaddr"`
	IP      string   `json:"ip"`
}

type NetworkDevices struct {
	Devices []json.RawMessage `json:"devices"`
}

type Version struct {
	Version *VersionComponents `json:"version"`
}

type VersionComponents struct {
	Core   *VersionComponent `json:"core"`
	Web    *VersionComponent `json:"web"`
	FTL    *VersionComponent `json:"ftl"`
	Docker *DockerVersion    `json:"docker"`
}

type VersionComponent struct {
	Local  *VersionDetail `json:"local"`
	Remote *VersionDetail `json:"remote"`
}

type VersionDetail struct {
	Version *string `json:"version"`
}

type DockerVersion struct {
	Local  *string `json:"local"`
	Remote *string `json:"remote"`
}

type System struct {
	System *SystemInfo `json:"system"`
}

type SystemInfo struct {
	Uptime *float64      `json:"uptime"`
	Memory *SystemMemory `json:"memory"`
	CPU    *SystemCPU    `json:"cpu"`
	FTL    *SystemFTL    `json:"ftl"`
}

type SystemMemory struct {
	RAM *SystemRAM `json:"ram"`
}

type SystemRAM struct {
	Total *float64 `json:"total"`
	Used  *float64 `json:"used"`
}

type SystemCPU struct {
	Percent *float64       `json:"%cpu"`
	Load    *SystemCPULoad `json:"load"`
}

type SystemCPULoad struct {
	Raw []float64 `json:"raw"`
}

type SystemFTL struct {
	CPUPercent *float64 `json:"%cpu"`
	MemPercent *float64 `json:"%mem"`
}

type Sensors struct {
	Sensors *SensorsInfo `json:"sensors"`
}

type SensorsInfo struct {
	CPUTemp  *float64 `json:"cpu_temp"`
	HotLimit *float64 `json:"hot_limit"`
	Unit     *string  `json:"unit"`
}

type Database struct {
	Size        *float64 `json:"size"`
	Queries     *float64 `json:"queries"`
	QueriesDisk *float64 `json:"queries_disk"`
}

type FTL struct {
	FTL *FTLInfo `json:"ftl"`
}

type FTLInfo struct {
	PID      *float64     `json:"pid"`
	Uptime   *float64     `json:"uptime"`
	Database *FTLDatabase `json:"database"`
}

type FTLDatabase struct {
	Gravity *float64     `json:"gravity"`
	Groups  *float64     `json:"groups"`
	Lists   *float64     `json:"lists"`
	Clients *float64     `json:"clients"`
	Domains *FTLDBCounts `json:"domains"`
	Regex   *FTLDBCounts `json:"regex"`
}

type FTLDBCounts struct {
	Allowed *FTLDBCount `json:"allowed"`
	Denied  *FTLDBCount `json:"denied"`
}

type FTLDBCount struct {
	Total *float64 `json:"total"`
}

type Metrics struct {
	Metrics *MetricsInfo `json:"metrics"`
}

type MetricsInfo struct {
	DNS  *MetricsDNS  `json:"dns"`
	DHCP *MetricsDHCP `json:"dhcp"`
}

type MetricsDNS struct {
	Cache   *MetricsDNSCache   `json:"cache"`
	Replies *MetricsDNSReplies `json:"replies"`
}

type MetricsDNSCache struct {
	Size     *float64 `json:"size"`
	Inserted *float64 `json:"inserted"`
	Evicted  *float64 `json:"evicted"`
	Expired  *float64 `json:"expired"`
	Immortal *float64 `json:"immortal"`
}

type MetricsDNSReplies struct {
	Forwarded  *float64 `json:"forwarded"`
	Unanswered *float64 `json:"unanswered"`
	Local      *float64 `json:"local"`
	Optimized  *float64 `json:"optimized"`
	Auth       *float64 `json:"auth"`
}

type MetricsDHCP struct {
	Ack      *float64 `json:"ack"`
	Nak      *float64 `json:"nak"`
	Decline  *float64 `json:"decline"`
	Offer    *float64 `json:"offer"`
	Discover *float64 `json:"discover"`
	Inform   *float64 `json:"inform"`
	Request  *float64 `json:"request"`
	Release  *float64 `json:"release"`
	Noanswer *float64 `json:"noanswer"`
	Bootp    *float64 `json:"bootp"`
	PXE      *float64 `json:"pxe"`
}

type MessagesCount struct {
	Count *float64 `json:"count"`
}

type Groups struct {
	Groups []json.RawMessage `json:"groups"`
}

type Lists struct {
	Lists []json.RawMessage `json:"lists"`
}

type Domains struct {
	Domains []json.RawMessage `json:"domains"`
}
