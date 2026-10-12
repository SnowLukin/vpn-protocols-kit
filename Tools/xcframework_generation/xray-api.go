package main

import "C"
import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"unicode/utf8"

	"github.com/SnowLukin/vpn_protocols-kit/internal/loghistory"
	libxray "github.com/xtls/libxray"
	"github.com/xtls/xray-core/app/observatory/health"
)

var xrayLogHistory loghistory.Manager

func init() {
	if err := xrayLogHistory.Register(); err != nil {
		panic(err)
	}
}

//export LibXrayConfigureLogHistory
func LibXrayConfigureLogHistory(configJSON *C.char) C.int {
	raw := C.GoString(configJSON)
	if raw == "" {
		if xrayLogHistory.Configure(nil) != nil {
			return -1
		}
		return 0
	}
	if len(raw) > 8192 {
		return -1
	}
	var config loghistory.Config
	if json.Unmarshal([]byte(raw), &config) != nil || xrayLogHistory.Configure(&config) != nil {
		return -1
	}
	return 0
}

//export LibXrayGetLogHistoryState
func LibXrayGetLogHistoryState() *C.char {
	state := xrayLogHistory.State()
	if state == nil {
		return nil
	}
	data, err := json.Marshal(state)
	if err != nil {
		return nil
	}
	return C.CString(string(data))
}

// Run Xray instance.
// datDir means the dir which geosite.dat and geoip.dat are in.
// configPath means the config.json file path.
// maxMemory means the soft memory limit of golang, see SetMemoryLimit to find more information.
//
//export LibXrayRunXray
func LibXrayRunXray(datDir, configPath *C.char, maxMemory int64) *C.char {
	request := libxray.RunXrayRequest{
		DatDir:     C.GoString(datDir),
		ConfigPath: C.GoString(configPath),
	}
	requestBytes, err := json.Marshal(&request)
	if err != nil {
		return C.CString(err.Error())
	}
	base64Text := base64.StdEncoding.EncodeToString(requestBytes)
	result := libxray.RunXray(base64Text)
	return C.CString(result)
}

// Run Xray instance with JSON configuration
//
//export LibXrayRunXrayFromJSON
func LibXrayRunXrayFromJSON(datDir, configJSON *C.char) *C.char {
	request := libxray.RunXrayFromJSONRequest{
		DatDir:     C.GoString(datDir),
		ConfigJSON: C.GoString(configJSON),
	}
	requestBytes, err := json.Marshal(&request)
	if err != nil {
		return C.CString(err.Error())
	}
	base64Text := base64.StdEncoding.EncodeToString(requestBytes)
	result := libxray.RunXrayFromJSON(base64Text)
	return C.CString(result)
}

// Stop Xray instance.
//
//export LibXrayStopXray
func LibXrayStopXray() *C.char {
	result := libxray.StopXray()
	return C.CString(result)
}

// Xray's version
//
//export LibXrayXrayVersion
func LibXrayXrayVersion() *C.char {
	result := libxray.XrayVersion()
	return C.CString(result)
}

// Get Xray State
//
//export LibXrayGetXrayState
func LibXrayGetXrayState() C.int {
	if libxray.GetXrayState() {
		return 1
	}
	return 0
}

// Test Xray Config
//
//export LibXrayTestXray
func LibXrayTestXray(datDir, configPath *C.char) *C.char {
	request := libxray.RunXrayRequest{
		DatDir:     C.GoString(datDir),
		ConfigPath: C.GoString(configPath),
	}
	requestBytes, err := json.Marshal(&request)
	if err != nil {
		return C.CString(err.Error())
	}
	base64Text := base64.StdEncoding.EncodeToString(requestBytes)
	result := libxray.TestXray(base64Text)
	return C.CString(result)
}

// Ping Xray config
//
//export LibXrayPing
func LibXrayPing(datDir, configPath *C.char, timeout C.int, url, proxy *C.char) *C.char {
	// Create a simple JSON for ping request
	request := map[string]interface{}{
		"datDir":     C.GoString(datDir),
		"configPath": C.GoString(configPath),
		"timeout":    int(timeout),
		"url":        C.GoString(url),
		"proxy":      C.GoString(proxy),
	}
	requestBytes, err := json.Marshal(&request)
	if err != nil {
		return C.CString("")
	}
	base64Text := base64.StdEncoding.EncodeToString(requestBytes)
	result := libxray.Ping(base64Text)
	return C.CString(result)
}

// Count geo data
//
//export LibXrayCountGeoData
func LibXrayCountGeoData(datDir, name, geoType *C.char) *C.char {
	request := libxray.CountGeoDataRequest{
		DatDir:  C.GoString(datDir),
		Name:    C.GoString(name),
		GeoType: C.GoString(geoType),
	}
	requestBytes, err := json.Marshal(&request)
	if err != nil {
		return C.CString(err.Error())
	}
	base64Text := base64.StdEncoding.EncodeToString(requestBytes)
	result := libxray.CountGeoData(base64Text)
	return C.CString(result)
}

// Read geo files
//
//export LibXrayReadGeoFiles
func LibXrayReadGeoFiles(data *C.char) *C.char {
	base64Text := base64.StdEncoding.EncodeToString([]byte(C.GoString(data)))
	result := libxray.ReadGeoFiles(base64Text)
	return C.CString(result)
}

// The LibXrayHealth* calls reach the health observatory of the running core.
// Calls that return int give 1 when it was done and 0 when no core with a
// health observatory runs or the observatory refused it; calls that return a
// string give NULL when no such core runs, and the caller frees the string.

//export LibXrayHealthNetworkChanged
func LibXrayHealthNetworkChanged(id *C.char) C.int {
	observer := health.Current()
	if observer == nil {
		return 0
	}
	observer.NetworkChanged(C.GoString(id))
	return 1
}

//export LibXrayHealthNetworkLost
func LibXrayHealthNetworkLost() C.int {
	observer := health.Current()
	if observer == nil {
		return 0
	}
	observer.NetworkLost()
	return 1
}

// LibXrayHealthUserPresent tells that the user unlocked the device, so the core
// may check selected outbounds it has no fresh proof for. It returns at once,
// before any check ends.
//
//export LibXrayHealthUserPresent
func LibXrayHealthUserPresent() C.int {
	observer := health.Current()
	if observer == nil {
		return 0
	}
	observer.UserPresent()
	return 1
}

// LibXrayHealthDrainEvents returns {"dropped": n, "events": [...]}: events since
// the previous drain and how many were lost to the full buffer.
//
//export LibXrayHealthDrainEvents
func LibXrayHealthDrainEvents() *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return C.CString(string(healthDrainEnvelope(observer.DrainEvents())))
}

func healthDrainEnvelope(events []byte, dropped uint64) []byte {
	if len(events) == 0 {
		events = []byte("[]")
	}
	out := make([]byte, 0, len(events)+48)
	out = append(out, `{"dropped":`...)
	out = strconv.AppendUint(out, dropped, 10)
	out = append(out, `,"events":`...)
	out = append(out, events...)
	return append(out, '}')
}

//export LibXrayHealthStatus
func LibXrayHealthStatus() *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return C.CString(string(observer.Status()))
}

//export LibXrayHealthPin
func LibXrayHealthPin(balancer, outbound, run *C.char) C.int {
	observer := health.Current()
	if observer == nil || !observer.Pin(C.GoString(balancer), C.GoString(outbound), C.GoString(run)) {
		return 0
	}
	return 1
}

//export LibXrayHealthRelease
func LibXrayHealthRelease(balancer, run *C.char) C.int {
	observer := health.Current()
	if observer == nil || !observer.Release(C.GoString(balancer), C.GoString(run)) {
		return 0
	}
	return 1
}

//export LibXrayHealthRequestRefresh
func LibXrayHealthRequestRefresh(provider *C.char) C.int {
	observer := health.Current()
	if observer == nil || !observer.RequestRefresh(C.GoString(provider)) {
		return 0
	}
	return 1
}

//export LibXrayHealthSetMemoryLow
func LibXrayHealthSetMemoryLow(low C.int) C.int {
	observer := health.Current()
	if observer == nil {
		return 0
	}
	observer.SetMemoryLow(low != 0)
	return 1
}

// LibXrayHealthTakeReport returns the report when one is due and starts a new
// window; NULL when none is due. final asks for the last report of the run
// before the host stops the core.
//
//export LibXrayHealthTakeReport
func LibXrayHealthTakeReport(final C.int) *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return healthCString(observer.TakeReport(final != 0))
}

// LibXrayHealthReport returns the report a stop would bring now without
// closing its window; NULL when it would bring none.
//
//export LibXrayHealthReport
func LibXrayHealthReport() *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return healthCString(observer.Report())
}

// LibXrayHealthRequestProbe asks to probe outbounds of a leastCost balancer
// now. outboundsJSON is a JSON array of tags; empty leaves the choice to the
// core. The answer is the ticket {"id", "run", "outbounds"} or {"error"}.
//
//export LibXrayHealthRequestProbe
func LibXrayHealthRequestProbe(balancer, outboundsJSON *C.char) *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return C.CString(string(healthProbeTicket(observer, C.GoString(balancer), C.GoString(outboundsJSON))))
}

// LibXrayHealthProbeResult returns the request with the id as Status shows
// it, "is_done" included; NULL when the core no longer keeps it.
//
//export LibXrayHealthProbeResult
func LibXrayHealthProbeResult(id uint64) *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	result, _ := observer.ProbeResult(id)
	return healthCString(result)
}

// LibXrayHealthSetProviderHeaders puts headers over those of the config for
// the requests of a provider, such as a new token. headersJSON is a JSON
// object of strings; an empty value removes a header. The answer is {"ok":true}
// or {"error"}, which names a header and never its value.
//
//export LibXrayHealthSetProviderHeaders
func LibXrayHealthSetProviderHeaders(provider, headersJSON *C.char) *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return C.CString(string(healthSetProviderHeaders(observer, C.GoString(provider), C.GoString(headersJSON))))
}

// LibXrayHealthProviderSet returns the last set the provider applied, with
// the headers it holds, as {"seq", "set"}: set is a string with the JSON the
// host keeps as is and passes as the initial set of the next start. NULL when
// no core runs, nothing was applied or nothing changed since the sequence
// number after; {"error"} for an unknown provider. The set holds the token.
//
//export LibXrayHealthProviderSet
func LibXrayHealthProviderSet(provider *C.char, after uint64) *C.char {
	observer := health.Current()
	if observer == nil {
		return nil
	}
	return healthCString(healthProviderSet(observer, C.GoString(provider), after))
}

func healthCString(data []byte) *C.char {
	if data == nil {
		return nil
	}
	return C.CString(string(data))
}

func healthProbeTicket(observer *health.Observer, balancer, outboundsJSON string) []byte {
	request := health.ProbeRequest{Balancer: balancer}
	if outboundsJSON != "" {
		if err := json.Unmarshal([]byte(outboundsJSON), &request.Outbounds); err != nil {
			return healthError(err)
		}
	}
	ticket, err := observer.RequestProbe(request)
	if err != nil {
		return healthError(err)
	}
	out, _ := json.Marshal(ticket)
	return out
}

func healthSetProviderHeaders(observer *health.Observer, provider, headersJSON string) []byte {
	var headers map[string]string
	// The text of a JSON error may quote a character of the input, a token.
	if !utf8.ValidString(headersJSON) || json.Unmarshal([]byte(headersJSON), &headers) != nil || headers == nil {
		return healthError(errors.New("headers must be a JSON object of strings in UTF-8"))
	}
	if err := observer.SetProviderHeaders(provider, headers); err != nil {
		return healthError(err)
	}
	return []byte(`{"ok":true}`)
}

func healthProviderSet(observer *health.Observer, provider string, after uint64) []byte {
	set, seq, err := observer.ProviderSet(provider, after)
	if err != nil {
		return healthError(err)
	}
	if set == nil {
		return nil
	}
	out, _ := json.Marshal(struct {
		Seq uint64 `json:"seq"`
		Set string `json:"set"`
	}{seq, string(set)})
	return out
}

func healthError(err error) []byte {
	out, _ := json.Marshal(map[string]string{"error": err.Error()})
	return out
}
