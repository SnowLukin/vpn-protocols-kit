package main

import (
	"encoding/base64"
	"encoding/json"
	libxray "github.com/xtls/libxray"
	"github.com/xtls/xray-core/app/observatory/health"
	"testing"
)

func decodeHealth(t *testing.T, encoded string) health.Result[json.RawMessage] {
	t.Helper()
	raw := healthDecodedBytes(encoded)
	var result health.Result[json.RawMessage]
	if json.Unmarshal(raw, &result) != nil {
		t.Fatal(string(raw))
	}
	return result
}
func TestHealthCBridgeSharedResult(t *testing.T) {
	for _, encoded := range []string{libxray.HealthStatus(), libxray.HealthPeekReport(), libxray.HealthTakeReport(true), libxray.HealthRequestProbe(`{"balancer":"auto","outbounds":[],"isUdp":true}`), libxray.HealthProbeResult("previous-run", 1), libxray.HealthExportProviderSet("fresh", 0), libxray.HealthSetProviderURLs("fresh", `["https://api.example/provider"]`)} {
		r := decodeHealth(t, encoded)
		if r.Success || r.Error == nil || r.Error.Code != "not_running" {
			t.Fatalf("unexpected Result %+v", r)
		}
	}
	if LibXrayHealthUserPresent() != 0 || LibXrayHealthNetworkLost() != 0 || LibXrayHealthNetworkChangedWithLabels(nil, nil) != 0 || LibXrayHealthSetMemoryLow(1) != 0 {
		t.Fatal("signal accepted without a core")
	}
}
func TestHealthCBridgeTypedUDPAndDisabledSignals(t *testing.T) {
	config := `{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{"probes":{"requests":{}}}}`
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: config})
	var start struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	raw, _ := base64.StdEncoding.DecodeString(libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	if json.Unmarshal(raw, &start) != nil || !start.Success {
		t.Fatal(string(raw))
	}
	defer libxray.StopXray()
	if LibXrayHealthUserPresent() != 0 || LibXrayHealthSetMemoryLow(1) != 0 {
		t.Fatal("disabled signal was accepted")
	}
	udp := decodeHealth(t, libxray.HealthRequestProbe(`{"balancer":"auto","outbounds":[],"isUdp":true}`))
	if udp.Error == nil || udp.Error.Code != "feature_disabled" {
		t.Fatalf("UDP flag was lost: %+v", udp)
	}
	tcp := decodeHealth(t, libxray.HealthRequestProbe(`{"balancer":"auto","outbounds":[],"isUdp":false}`))
	if tcp.Error == nil || tcp.Error.Code != "unknown_balancer" {
		t.Fatalf("TCP request was not typed: %+v", tcp)
	}
	status := decodeHealth(t, libxray.HealthStatus())
	if !status.Success || status.Run == "" {
		t.Fatalf("status %+v", status)
	}
}

func TestAdaptiveHeaderAvailableBeforeCoreStarts(t *testing.T) {
	ptr := LibXrayHealthAdaptiveHeader()
	if ptr == nil {
		t.Fatal("missing adaptive header")
	}
}

func TestHealthTraceCBridge(t *testing.T) {
	for _, tt := range []struct {
		after uint64
		code  string
	}{{0, "not_running"}, {^uint64(0), "not_running"}} {
		var result health.Result[json.RawMessage]
		raw := healthExportTrace(tt.after)
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		if result.Success || result.Error == nil || result.Error.Code != tt.code {
			t.Fatalf("after %d: %s", tt.after, raw)
		}
	}
	if LibXrayHealthExportTrace(0) == nil {
		t.Fatal("missing C trace response")
	}
}

func TestHealthTraceCBridgeRunningCore(t *testing.T) {
	config := `{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{"telemetry":{"trace":{}}}}`
	request, _ := json.Marshal(libxray.RunXrayFromJSONRequest{DatDir: t.TempDir(), ConfigJSON: config})
	var start struct {
		Success bool `json:"success"`
	}
	raw, _ := base64.StdEncoding.DecodeString(libxray.RunXrayFromJSON(base64.StdEncoding.EncodeToString(request)))
	if json.Unmarshal(raw, &start) != nil || !start.Success {
		t.Fatal(string(raw))
	}
	defer libxray.StopXray()
	if !libxray.HealthNetworkChanged("trace-test") {
		t.Fatal("network signal rejected")
	}
	var result health.Result[health.TraceData]
	raw = healthExportTrace(0)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Success || result.Data.Started.IsZero() || !json.Valid(result.Data.Records) {
		t.Fatalf("trace response: %s", raw)
	}
	if result.Data.Seq == 0 {
		t.Fatalf("network event missing: %s", raw)
	}
	cursor := result.Data.Seq
	raw = healthExportTrace(cursor)
	if json.Unmarshal(raw, &result) != nil || !result.Success || string(result.Data.Records) != "[]" {
		t.Fatalf("cursor response: %s", raw)
	}
	raw = healthExportTrace(^uint64(0))
	if json.Unmarshal(raw, &result) != nil || result.Error == nil || result.Error.Code != "invalid_argument" {
		t.Fatalf("range response: %s", raw)
	}
}
