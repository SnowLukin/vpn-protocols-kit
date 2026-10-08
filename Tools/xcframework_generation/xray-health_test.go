package main

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	libxray "github.com/xtls/libxray"
	"github.com/xtls/xray-core/app/observatory/health"
)

func TestHealthObserverOfCoreStartedThroughLibXray(t *testing.T) {
	config := `{"log": {"loglevel": "none"},
		"outbounds": [{"tag": "a1", "protocol": "freedom"}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {"subjectSelector": ["a"]},
		"routing": {"balancers": [{"tag": "auto", "selector": ["a"],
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
