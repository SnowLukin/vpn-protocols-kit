package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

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
		"outbounds": [{"tag": "a1", "protocol": "freedom"}, {"tag": "block", "protocol": "blackhole"}],
		"healthObservatory": {"subjectSelector": ["a"]},
		"routing": {"rules": [{"inboundTag": ["in"], "balancerTag": "auto"}],
			"balancers": [{"tag": "auto", "selector": ["a"], "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}`,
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
