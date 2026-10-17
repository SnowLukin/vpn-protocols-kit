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
