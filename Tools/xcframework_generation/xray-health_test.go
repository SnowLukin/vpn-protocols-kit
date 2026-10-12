package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	libxray "github.com/xtls/libxray"
	"github.com/xtls/xray-core/app/observatory/health"
)

func TestHealthObserverOfCoreStartedThroughLibXray(t *testing.T) {
	config := `{"log": {"loglevel": "none"},
		"outbounds": [{"tag": "a1", "protocol": "freedom", "path": {"balancer": "auto", "cost": 1}}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {},
		"routing": {"balancers": [{"tag": "auto",
			"strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}`
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: config})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))

	observer := health.Current()
	if observer == nil {
		t.Fatal("core started through libXray has no current health observatory")
	}
	observer.NetworkChanged("test-network")
	var drained struct {
		Dropped uint64            `json:"dropped"`
		Events  []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(healthDrainEnvelope(observer.DrainEvents()), &drained); err != nil {
		t.Fatal(err)
	}
	if len(drained.Events) == 0 {
		t.Fatal("network change did not reach the drained events")
	}
	if err := json.Unmarshal(healthDrainEnvelope(observer.DrainEvents()), &drained); err != nil || len(drained.Events) != 0 {
		t.Fatalf("second drain is not an empty array: %v %d", err, len(drained.Events))
	}

	assertLibXrayOK(t, libxray.StopXray())
	if health.Current() != nil {
		t.Fatal("stopped core still has a current health observatory")
	}
}

func TestHealthProbeTicketOfCoreStartedThroughLibXray(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		conn, err := target.Accept()
		if err == nil {
			accepted <- struct{}{}
			conn.Close()
		}
	}()
	inbound := freeTCPPort(t)
	config := fmt.Sprintf(`{"log": {"loglevel": "none"},
		"inbounds": [{"tag": "in", "listen": "127.0.0.1", "port": %d, "protocol": "dokodemo-door",
			"settings": {"address": "127.0.0.1", "port": %d, "network": "tcp"}}],
		"outbounds": [{"tag": "a1", "protocol": "freedom", "path": {"balancer": "auto", "cost": 1}}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {},
		"routing": {"rules": [{"inboundTag": ["in"], "balancerTag": "auto"}],
			"balancers": [{"tag": "auto", "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}`,
		inbound, target.Addr().(*net.TCPAddr).Port)
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: config})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	defer libxray.StopXray()
	observer := health.Current()
	assertHealthError := func(balancer, outbounds string) {
		t.Helper()
		var answer struct {
			ID    uint64 `json:"id"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(healthProbeTicket(observer, balancer, outbounds), &answer); err != nil || answer.Error == "" || answer.ID != 0 {
			t.Fatalf("%q %q: not an error answer: %+v %v", balancer, outbounds, answer, err)
		}
	}
	assertHealthError("nope", "")
	assertHealthError("auto", "")

	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", inbound))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("no connection went through the balancer")
	}
	assertHealthError("auto", "a1")
	assertHealthError("auto", `["b9"]`)
	var ticket health.ProbeTicket
	if err := json.Unmarshal(healthProbeTicket(observer, "auto", `["a1"]`), &ticket); err != nil {
		t.Fatal(err)
	}
	if ticket.ID == 0 || ticket.Run == "" || len(ticket.Outbounds) != 1 || ticket.Outbounds[0] != "a1" {
		t.Fatalf("unexpected ticket: %+v", ticket)
	}
	if result, _ := observer.ProbeResult(ticket.ID); result == nil {
		t.Fatal("the ticket does not name a kept request")
	}
}

func TestHealthUserPresentOfCoreStartedThroughLibXray(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	probeTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	defer probeTarget.Close()
	releaseProbe := sync.OnceFunc(func() { close(release) })
	defer releaseProbe()

	if LibXrayHealthUserPresent() != 0 {
		t.Fatal("a call without a core was taken")
	}

	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		conn, err := target.Accept()
		if err == nil {
			accepted <- struct{}{}
			conn.Close()
		}
	}()
	inbound := freeTCPPort(t)
	// Every proof is stale and no interval holds the wake probe back, so the
	// call always starts one.
	config := fmt.Sprintf(`{"log": {"loglevel": "none"},
		"inbounds": [{"tag": "in", "listen": "127.0.0.1", "port": %d, "protocol": "dokodemo-door",
			"settings": {"address": "127.0.0.1", "port": %d, "network": "tcp"}}],
		"outbounds": [{"tag": "a1", "protocol": "freedom", "path": {"balancer": "auto", "cost": 1, "probe": "held"}}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {
			"probes": [{"name": "held", "destination": "%s/204", "timeout": "10s", "progressTimeout": "10s"}],
			"schedule": {"minProbeInterval": "10ms"},
			"wake": {"freshness": "0s", "minInterval": "0s"}},
		"routing": {"rules": [{"inboundTag": ["in"], "balancerTag": "auto"}],
			"balancers": [{"tag": "auto", "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}`,
		inbound, target.Addr().(*net.TCPAddr).Port, probeTarget.URL)
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: config})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	defer libxray.StopXray()
	observer := health.Current()

	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", inbound))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("no connection went through the balancer")
	}
	observer.DrainEvents()

	type event struct {
		Type   string         `json:"type"`
		Fields map[string]any `json:"fields"`
	}
	drain := func() []event {
		t.Helper()
		raw, _ := observer.DrainEvents()
		var events []event
		if err := json.Unmarshal(raw, &events); err != nil {
			t.Fatalf("events are not JSON: %s", raw)
		}
		return events
	}
	wakeEvents := func(events []event, kind string) []event {
		var found []event
		for _, e := range events {
			if e.Type == kind && e.Fields["reason"] == "wake" {
				found = append(found, e)
			}
		}
		return found
	}

	returned := make(chan int, 1)
	go func() { returned <- int(LibXrayHealthUserPresent()) }()
	select {
	case taken := <-returned:
		if taken != 1 {
			t.Fatalf("a running core did not take the call: %d", taken)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the call waited for the probe")
	}
	select {
	case <-arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("no wake probe reached the target")
	}
	held := drain()
	if started := wakeEvents(held, "probe_start"); len(started) != 1 || started[0].Fields["outbound"] != "a1" {
		t.Fatalf("wake probe start: %+v", held)
	}
	if ended := wakeEvents(held, "probe_result"); len(ended) != 0 {
		t.Fatalf("the probe ended while its answer was held: %+v", ended)
	}

	releaseProbe()
	var results []event
	for deadline := time.Now().Add(10 * time.Second); len(results) == 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		results = wakeEvents(drain(), "probe_result")
	}
	if len(results) != 1 || results[0].Fields["outbound"] != "a1" || results[0].Fields["is_ok"] != true {
		t.Fatalf("wake probe result: %+v", results)
	}

	assertLibXrayOK(t, libxray.StopXray())
	if LibXrayHealthUserPresent() != 0 {
		t.Fatal("a stopped core took the call")
	}
}

// providerCoreConfig starts with a provider whose initial set holds one
// token; its triggers are off, so no request ever leaves.
const providerCoreConfig = `{"log": {"loglevel": "none"},
	"outbounds": [{"tag": "direct", "protocol": "freedom"}, {"tag": "p-old", "protocol": "blackhole", "path": {"balancer": "auto", "cost": 1}}],
	"routing": {"balancers": [{"tag": "auto", "strategy": {"type": "leastCost", "settings": {}}}]},
	"healthObservatory": {"providers": [{
		"tag": "fresh", "url": "http://127.0.0.1:9/set", "isPlainHttpAllowed": true, "via": ["direct"],
		"triggers": {"interval": "1h", "minHealthyOutbounds": 0, "shouldRefreshWhenExhausted": false, "maxAge": "0s", "networkChangeMode": "never"},
		"apply": {"balancer": "auto", "tagPrefix": "p-", "allowedProtocols": ["freedom"]},
		"initialAnswer": {"protocol": 1, "version": "v1", "outbounds": [{"tag": "x1", "path": {"balancer": "auto", "cost": 1}, "protocol": "freedom"}],
			"headers": {"Authorization": "Bearer saved"}}}]}}`

func TestHealthProviderHeadersAndSetOfCoreStartedThroughLibXray(t *testing.T) {
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: providerCoreConfig})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	defer libxray.StopXray()
	observer := health.Current()

	type setAnswer struct {
		Seq   uint64 `json:"seq"`
		Set   string `json:"set"`
		Error string `json:"error"`
	}
	askSet := func(provider string, after uint64) *setAnswer {
		t.Helper()
		raw := healthProviderSet(observer, provider, after)
		if raw == nil {
			return nil
		}
		var answer setAnswer
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("not JSON: %s", raw)
		}
		return &answer
	}
	setHeaders := func(provider, headers string) string {
		t.Helper()
		var answer struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		raw := healthSetProviderHeaders(observer, provider, headers)
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("not JSON: %s", raw)
		}
		if answer.OK == (answer.Error != "") {
			t.Fatalf("neither ok nor an error, or both: %s", raw)
		}
		return answer.Error
	}
	headersOf := func(answer *setAnswer) map[string]string {
		t.Helper()
		var set struct {
			Version string            `json:"version"`
			Headers map[string]string `json:"headers"`
		}
		if answer == nil || json.Unmarshal([]byte(answer.Set), &set) != nil || set.Version != "v1" {
			t.Fatalf("not the set of the provider: %+v", answer)
		}
		return set.Headers
	}

	first := askSet("fresh", 0)
	if first == nil || first.Seq == 0 || headersOf(first)["Authorization"] != "Bearer saved" {
		t.Fatalf("the set the core started with: %+v", first)
	}
	if again := askSet("fresh", first.Seq); again != nil {
		t.Fatalf("nothing changed since %d, got %+v", first.Seq, again)
	}
	if answer := askSet("nope", 0); answer == nil || !strings.Contains(answer.Error, "no provider nope") {
		t.Fatalf("unknown provider: %+v", answer)
	}

	if err := setHeaders("fresh", `{"Authorization": "Bearer a&b<c>", "X-Device": "d1"}`); err != "" {
		t.Fatal(err)
	}
	second := askSet("fresh", first.Seq)
	if second == nil || second.Seq <= first.Seq {
		t.Fatalf("the headers changed, the set did not follow: %+v", second)
	}
	if got := headersOf(second); got["Authorization"] != "Bearer a&b<c>" || got["X-Device"] != "d1" {
		t.Fatalf("headers of the set: %v", got)
	}
	// The set is kept as the core gives it: no HTML escaped on the way.
	if !strings.Contains(second.Set, `"Bearer a&b<c>"`) {
		t.Fatalf("the set was changed on the way: %s", second.Set)
	}

	if err := setHeaders("fresh", `{"authorization": "", "x-device": ""}`); err != "" {
		t.Fatal(err)
	}
	if third := askSet("fresh", second.Seq); third == nil || third.Seq <= second.Seq || len(headersOf(third)) != 0 {
		t.Fatalf("the headers were removed: %+v", third)
	}
}

func TestHealthSetProviderHeadersRefusals(t *testing.T) {
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: providerCoreConfig})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	defer libxray.StopXray()
	observer := health.Current()
	_, seq, err := observer.ProviderSet("fresh", 0)
	if err != nil {
		t.Fatal(err)
	}

	secret := "s3cr3t-token"
	for _, tc := range []struct{ name, provider, headers, want string }{
		{"unknown provider", "nope", `{"X-A": "v"}`, "no provider nope"},
		{"not JSON", "fresh", `not json`, "JSON object of strings"},
		{"empty", "fresh", ``, "JSON object of strings"},
		{"null", "fresh", `null`, "JSON object of strings"},
		{"array", "fresh", `["X-A"]`, "JSON object of strings"},
		{"value is a number", "fresh", `{"X-A": 5}`, "JSON object of strings"},
		{"not UTF-8", "fresh", "{\"X-A\": \"" + secret + "\xff\"}", "UTF-8"},
		{"name of the transport", "fresh", `{"Host": "` + secret + `"}`, "Host cannot be set"},
		{"name that is no token", "fresh", `{"X A": "` + secret + `"}`, "not a token"},
		{"name given twice", "fresh", `{"x-a": "1", "X-A": "` + secret + `"}`, "X-A given twice"},
		{"line break in a value", "fresh", `{"X-A": "` + secret + `\nX-B: 1"}`, "X-A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := string(healthSetProviderHeaders(observer, tc.provider, tc.headers))
			if !strings.HasPrefix(raw, `{"error":`) || !strings.Contains(raw, tc.want) || strings.Contains(raw, secret) {
				t.Fatalf("answer %s, want an error about %q that does not quote the value", raw, tc.want)
			}
		})
	}
	if set, now, _ := observer.ProviderSet("fresh", 0); now != seq || !strings.Contains(string(set), "Bearer saved") {
		t.Fatalf("a refused call changed the headers: seq %d, was %d", now, seq)
	}
}

func TestHealthProviderCallsWithoutProviders(t *testing.T) {
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: `{"log": {"loglevel": "none"},
		"outbounds": [{"tag": "a1", "protocol": "freedom", "path": {"balancer": "auto", "cost": 1}}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {},
		"routing": {"balancers": [{"tag": "auto", "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}`})
	assertLibXrayOK(t, libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	defer libxray.StopXray()
	observer := health.Current()

	if raw := healthSetProviderHeaders(observer, "fresh", `{"X-A": "v"}`); string(raw) != `{"error":"no provider fresh"}` {
		t.Fatalf("set headers: %s", raw)
	}
	if raw := healthProviderSet(observer, "fresh", 0); string(raw) != `{"error":"no provider fresh"}` {
		t.Fatalf("provider set: %s", raw)
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func assertLibXrayOK(t *testing.T, response string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(response)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || !decoded.Success {
		t.Fatalf("libXray call failed: %s", raw)
	}
}
