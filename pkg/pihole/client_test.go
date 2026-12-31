package pihole

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPassword = "app-password"

type fakePihole struct {
	t *testing.T

	mutex      sync.Mutex
	logins     int
	deleted    []string
	sids       map[string]bool
	nextSID    int
	sawSIDs    []string
	userAgents []string

	loginStatus   int
	loginBody     string
	noAuthSession bool
	getHandler    func(w http.ResponseWriter, r *http.Request) bool
}

func newFakePihole(t *testing.T) *fakePihole {
	return &fakePihole{t: t, sids: map[string]bool{}}
}

func (f *fakePihole) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	f.mutex.Lock()
	f.userAgents = append(f.userAgents, r.Header.Get("User-Agent"))
	f.mutex.Unlock()

	if r.URL.Path == "/api/auth" {
		f.handleAuth(w, r)
		return
	}

	sid := r.Header.Get(sidHeader)
	f.mutex.Lock()
	f.sawSIDs = append(f.sawSIDs, sid)
	valid := f.noAuthSession || f.sids[sid]
	f.mutex.Unlock()

	if f.getHandler != nil && f.getHandler(w, r) {
		return
	}
	if !valid {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"key":"unauthorized","message":"Unauthorized","hint":null}}`))
		return
	}
	_, _ = w.Write([]byte(`{"count":3,"took":0.001}`))
}

func (f *fakePihole) handleAuth(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	switch r.Method {
	case http.MethodPost:
		f.logins++
		if f.loginStatus != 0 {
			w.WriteHeader(f.loginStatus)
			_, _ = w.Write([]byte(f.loginBody))
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		require.NoError(f.t, json.NewDecoder(r.Body).Decode(&body))
		if f.noAuthSession {
			_, _ = w.Write([]byte(`{"session":{"valid":true,"totp":false,"sid":null,"csrf":null,"validity":-1,"message":"no auth for local user"}}`))
			return
		}
		if body.Password != testPassword {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"session":{"valid":false,"totp":false,"sid":null,"csrf":null,"validity":-1,"message":"password incorrect"}}`))
			return
		}
		f.nextSID++
		sid := fmt.Sprintf("sid-%d", f.nextSID)
		f.sids[sid] = true
		_, _ = fmt.Fprintf(w, `{"session":{"valid":true,"totp":false,"sid":%q,"csrf":"csrf","validity":300,"message":"app-password correct"}}`, sid)
	case http.MethodDelete:
		sid := r.Header.Get(sidHeader)
		f.deleted = append(f.deleted, sid)
		delete(f.sids, sid)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakePihole) expire(sid string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	delete(f.sids, sid)
}

func (f *fakePihole) loginCount() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.logins
}

func newTestClient(t *testing.T, handler http.Handler, password string) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := New(ClientParams{BaseURL: server.URL + "/", Password: password, UserAgent: "pihole-exporter/test"})
	require.NoError(t, err)
	return client
}

func TestNew(t *testing.T) {
	_, err := New(ClientParams{BaseURL: "localhost"})
	assert.Error(t, err)

	client, err := New(ClientParams{BaseURL: "https://pi.hole:443/"})
	require.NoError(t, err)
	assert.Equal(t, "https://pi.hole:443", client.baseURL)
}

func TestClientLogin(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, testPassword)

	count, err := client.MessagesCount(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3.0, *count.Count)

	_, err = client.MessagesCount(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, fake.loginCount())
	assert.Equal(t, []string{"sid-1", "sid-1"}, fake.sawSIDs)
	for _, ua := range fake.userAgents {
		assert.Equal(t, "pihole-exporter/test", ua)
	}
}

func TestClientNoPassword(t *testing.T) {
	t.Run("empty password skips login", func(t *testing.T) {
		fake := newFakePihole(t)
		fake.noAuthSession = true
		client := newTestClient(t, fake, "")

		_, err := client.MessagesCount(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 0, fake.loginCount())
		assert.Equal(t, []string{""}, fake.sawSIDs)
	})

	t.Run("empty password on a protected Pi-hole", func(t *testing.T) {
		fake := newFakePihole(t)
		client := newTestClient(t, fake, "")

		_, err := client.MessagesCount(context.Background())
		require.ErrorIs(t, err, ErrAuth)
		assert.Equal(t, 0, fake.loginCount())
	})

	t.Run("server grants access without a session", func(t *testing.T) {
		fake := newFakePihole(t)
		fake.noAuthSession = true
		client := newTestClient(t, fake, testPassword)

		for range 3 {
			_, err := client.MessagesCount(context.Background())
			require.NoError(t, err)
		}
		assert.Equal(t, 1, fake.loginCount())
		assert.Equal(t, []string{"", "", ""}, fake.sawSIDs)
	})
}

func TestClientWrongPassword(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, "wrong")

	_, err := client.MessagesCount(context.Background())
	require.ErrorIs(t, err, ErrAuth)
	assert.Contains(t, err.Error(), "password incorrect")
	assert.NotContains(t, err.Error(), "wrong")
	assert.Equal(t, 1, fake.loginCount())
	assert.Empty(t, fake.sawSIDs)
}

func TestClientSeatsExceeded(t *testing.T) {
	fake := newFakePihole(t)
	fake.loginStatus = http.StatusTooManyRequests
	fake.loginBody = `{"error":{"key":"api_seats_exceeded","message":"API seats exceeded","hint":"increase webserver.api.max_sessions"}}`
	client := newTestClient(t, fake, testPassword)

	_, err := client.MessagesCount(context.Background())
	require.ErrorIs(t, err, ErrSeatsExceeded)
	require.ErrorIs(t, err, ErrAuth)
	assert.Contains(t, err.Error(), "api_seats_exceeded")
	assert.Equal(t, 1, fake.loginCount())
}

func TestClientReauthOn401(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, testPassword)

	_, err := client.MessagesCount(context.Background())
	require.NoError(t, err)

	fake.expire("sid-1")
	_, err = client.MessagesCount(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, fake.loginCount())
	assert.Equal(t, []string{"sid-1", "sid-1", "sid-2"}, fake.sawSIDs)
}

func TestClientPersistent401(t *testing.T) {
	fake := newFakePihole(t)
	var gets atomic.Int32
	fake.getHandler = func(w http.ResponseWriter, r *http.Request) bool {
		gets.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}
	client := newTestClient(t, fake, testPassword)

	_, err := client.MessagesCount(context.Background())
	require.ErrorIs(t, err, ErrAuth)
	assert.Equal(t, 2, fake.loginCount())
	assert.Equal(t, int32(2), gets.Load())
}

func TestClientExpiryReauth(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, testPassword)
	now := time.Unix(1_800_000_000, 0)
	client.now = func() time.Time { return now }

	_, err := client.MessagesCount(context.Background())
	require.NoError(t, err)

	now = now.Add(280 * time.Second)
	_, err = client.MessagesCount(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, fake.loginCount(), "each request renews the session")

	now = now.Add(295 * time.Second)
	_, err = client.MessagesCount(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, fake.loginCount())
	assert.Equal(t, []string{"sid-1"}, fake.deleted, "old session is released before re-login")
	assert.Equal(t, []string{"sid-1", "sid-1", "sid-2"}, fake.sawSIDs)
}

func TestClientLogout(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, testPassword)

	require.NoError(t, client.Logout(context.Background()), "logout without a session is a no-op")
	assert.Empty(t, fake.deleted)

	_, err := client.MessagesCount(context.Background())
	require.NoError(t, err)
	require.NoError(t, client.Logout(context.Background()))
	assert.Equal(t, []string{"sid-1"}, fake.deleted)

	require.NoError(t, client.Logout(context.Background()))
	assert.Equal(t, []string{"sid-1"}, fake.deleted)
}

func TestClientConcurrentLogin(t *testing.T) {
	fake := newFakePihole(t)
	client := newTestClient(t, fake, testPassword)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, err := client.MessagesCount(context.Background())
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Equal(t, 1, fake.loginCount())
}

func TestClientSingleConnection(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	fake := newFakePihole(t)
	fake.getHandler = func(w http.ResponseWriter, r *http.Request) bool {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			m := maxInFlight.Load()
			if n <= m || maxInFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		return false
	}
	client := newTestClient(t, fake, testPassword)

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			_, err := client.MessagesCount(context.Background())
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1), maxInFlight.Load())
}

func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	fake := newFakePihole(t)
	fake.getHandler = func(w http.ResponseWriter, r *http.Request) bool {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		return false
	}
	client := newTestClient(t, fake, testPassword)
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := client.MessagesCount(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestClientErrorResponse(t *testing.T) {
	fake := newFakePihole(t)
	fake.getHandler = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"key":"database_error","message":"Could not read","hint":null}}`))
		return true
	}
	client := newTestClient(t, fake, testPassword)

	_, err := client.MessagesCount(context.Background())
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrAuth)
	assert.Contains(t, err.Error(), "500")
	assert.Contains(t, err.Error(), "database_error")
}

func TestClientDecodeError(t *testing.T) {
	fake := newFakePihole(t)
	fake.getHandler = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write([]byte(`{"count":"three"}`))
		return true
	}
	client := newTestClient(t, fake, testPassword)

	_, err := client.MessagesCount(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decoding")
}

// fixtureServer serves testdata files by the name derived from the request path and query.
func fixtureServer(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/")
		if r.URL.RawQuery != "" {
			name += "?" + r.URL.RawQuery
		}
		name = strings.NewReplacer("/", "_", "?", "_", "&", "_", "=", "_").Replace(name)
		data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
		if err != nil {
			t.Errorf("no fixture for %s: %v", r.URL, err)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
}

func TestFixturesDecode(t *testing.T) {
	client := newTestClient(t, fixtureServer(t), "")
	ctx := context.Background()

	summary, err := client.Summary(ctx)
	require.NoError(t, err)
	assert.Equal(t, 171531.0, *summary.Queries.Total)
	assert.Len(t, summary.Queries.Status, 19)
	assert.NotNil(t, summary.Gravity.LastUpdate)

	blocking, err := client.Blocking(ctx)
	require.NoError(t, err)
	assert.Equal(t, "enabled", *blocking.Blocking)
	assert.Nil(t, blocking.Timer)

	for _, blocked := range []bool{false, true} {
		domains, err := client.TopDomains(ctx, blocked)
		require.NoError(t, err)
		assert.Len(t, domains.Domains, 10)

		clients, err := client.TopClients(ctx, blocked)
		require.NoError(t, err)
		assert.NotEmpty(t, clients.Clients)
	}

	upstreams, err := client.Upstreams(ctx)
	require.NoError(t, err)
	require.Len(t, upstreams.Upstreams, 7)
	assert.Equal(t, "blocklist", upstreams.Upstreams[0].IP)
	assert.Equal(t, -1, *upstreams.Upstreams[0].Port)
	assert.NotNil(t, upstreams.Upstreams[2].Statistics.Variance)

	leases, err := client.DHCPLeases(ctx)
	require.NoError(t, err)
	assert.NotNil(t, leases.Leases)
	assert.Empty(t, leases.Leases)

	devices, err := client.NetworkDevices(ctx)
	require.NoError(t, err)
	assert.Len(t, devices.Devices, 10)

	version, err := client.Version(ctx)
	require.NoError(t, err)
	assert.Equal(t, "v6.8", *version.Version.FTL.Local.Version)
	assert.Equal(t, "null", *version.Version.Web.Local.Version)
	assert.Nil(t, version.Version.Web.Remote.Version)
	assert.Nil(t, version.Version.Docker.Local)

	system, err := client.System(ctx)
	require.NoError(t, err)
	assert.Len(t, system.System.CPU.Load.Raw, 3)
	assert.NotNil(t, system.System.FTL.CPUPercent)

	sensors, err := client.Sensors(ctx)
	require.NoError(t, err)
	assert.Equal(t, 47.774, *sensors.Sensors.CPUTemp)
	assert.Equal(t, "C", *sensors.Sensors.Unit)

	database, err := client.Database(ctx)
	require.NoError(t, err)
	assert.NotNil(t, database.QueriesDisk)

	ftl, err := client.FTL(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1224.0, *ftl.FTL.PID)
	assert.Equal(t, 1.0, *ftl.FTL.Database.Regex.Allowed.Total)

	metrics, err := client.Metrics(ctx)
	require.NoError(t, err)
	assert.Equal(t, 10000.0, *metrics.Metrics.DNS.Cache.Size)
	assert.NotNil(t, metrics.Metrics.DNS.Replies.Optimized)
	assert.NotNil(t, metrics.Metrics.DHCP.PXE)

	messages, err := client.MessagesCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0.0, *messages.Count)

	groups, err := client.Groups(ctx)
	require.NoError(t, err)
	assert.Len(t, groups.Groups, 1)

	lists, err := client.Lists(ctx)
	require.NoError(t, err)
	assert.Len(t, lists.Lists, 12)

	allowed, err := client.AllowedDomains(ctx)
	require.NoError(t, err)
	assert.Len(t, allowed.Domains, 6)

	denied, err := client.DeniedDomains(ctx)
	require.NoError(t, err)
	assert.Len(t, denied.Domains, 3)
}
