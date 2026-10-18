package main

import "C"
import (
	"encoding/base64"
	"encoding/json"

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

// Signal ABI stays int; JSON calls return the same Result as Go and libXray.

//export LibXrayHealthNetworkChanged
func LibXrayHealthNetworkChanged(id *C.char) C.int {
	if libxray.HealthNetworkChanged(C.GoString(id)) {
		return 1
	}
	return 0
}

//export LibXrayHealthNetworkChangedWithLabels
func LibXrayHealthNetworkChangedWithLabels(id, labels *C.char) C.int {
	if libxray.HealthNetworkChangedWithLabels(C.GoString(id), C.GoString(labels)) {
		return 1
	}
	return 0
}

//export LibXrayHealthNetworkLost
func LibXrayHealthNetworkLost() C.int {
	if libxray.HealthNetworkLost() {
		return 1
	}
	return 0
}

//export LibXrayHealthUserPresent
func LibXrayHealthUserPresent() C.int {
	if libxray.HealthUserPresent() {
		return 1
	}
	return 0
}

//export LibXrayHealthPin
func LibXrayHealthPin(balancer, outbound, run *C.char) C.int {
	if libxray.HealthPin(C.GoString(balancer), C.GoString(outbound), C.GoString(run)) {
		return 1
	}
	return 0
}

//export LibXrayHealthRelease
func LibXrayHealthRelease(balancer, run *C.char) C.int {
	if libxray.HealthRelease(C.GoString(balancer), C.GoString(run)) {
		return 1
	}
	return 0
}

//export LibXrayHealthRequestProviderRefresh
func LibXrayHealthRequestProviderRefresh(provider *C.char) C.int {
	if libxray.HealthRequestProviderRefresh(C.GoString(provider)) {
		return 1
	}
	return 0
}

//export LibXrayHealthSetMemoryLow
func LibXrayHealthSetMemoryLow(low C.int) C.int {
	if libxray.HealthSetMemoryLow(low != 0) {
		return 1
	}
	return 0
}

func healthDecodedBytes(encoded string) []byte {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return health.MarshalResult[any](nil, nil, err)
	}
	return raw
}
func healthDecodedString(encoded string) *C.char {
	return C.CString(string(healthDecodedBytes(encoded)))
}

//export LibXrayHealthDrainEvents
func LibXrayHealthDrainEvents() *C.char { return healthDecodedString(libxray.HealthDrainEvents()) }

//export LibXrayHealthStatus
func LibXrayHealthStatus() *C.char { return healthDecodedString(libxray.HealthStatus()) }

//export LibXrayHealthPeekReport
func LibXrayHealthPeekReport() *C.char { return healthDecodedString(libxray.HealthPeekReport()) }

//export LibXrayHealthTakeReport
func LibXrayHealthTakeReport(isFinal C.int) *C.char {
	return healthDecodedString(libxray.HealthTakeReport(isFinal != 0))
}

//export LibXrayHealthRequestProbe
func LibXrayHealthRequestProbe(requestJSON *C.char) *C.char {
	return healthDecodedString(libxray.HealthRequestProbe(C.GoString(requestJSON)))
}

//export LibXrayHealthProbeResult
func LibXrayHealthProbeResult(run *C.char, id uint64) *C.char {
	if id > 1<<63-1 {
		return C.CString(string(health.MarshalResult[any](health.Current(), nil, health.NewCommandError("invalid_argument", "probe id is out of range"))))
	}
	return healthDecodedString(libxray.HealthProbeResult(C.GoString(run), int64(id)))
}

//export LibXrayHealthSetProviderHeaders
func LibXrayHealthSetProviderHeaders(provider, headersJSON *C.char) *C.char {
	return healthDecodedString(libxray.HealthSetProviderHeaders(C.GoString(provider), C.GoString(headersJSON)))
}

//export LibXrayHealthSetProviderURLs
func LibXrayHealthSetProviderURLs(provider, urlsJSON *C.char) *C.char {
	return healthDecodedString(libxray.HealthSetProviderURLs(C.GoString(provider), C.GoString(urlsJSON)))
}

//export LibXrayHealthExportProviderSet
func LibXrayHealthExportProviderSet(provider *C.char, after uint64) *C.char {
	if after > 1<<63-1 {
		return C.CString(string(health.MarshalResult[any](health.Current(), nil, health.NewCommandError("invalid_argument", "provider sequence is out of range"))))
	}
	return healthDecodedString(libxray.HealthExportProviderSet(C.GoString(provider), int64(after)))
}

//export LibXrayHealthAdaptiveHeader
func LibXrayHealthAdaptiveHeader() *C.char {
	return healthDecodedString(libxray.HealthAdaptiveHeader())
}

//export LibXrayHealthExportTrace
func LibXrayHealthExportTrace(after uint64) *C.char {
	return C.CString(string(healthExportTrace(after)))
}

func healthExportTrace(after uint64) []byte {
	if after > 1<<63-1 {
		return health.MarshalResult[any](health.Current(), nil, health.NewCommandError("invalid_argument", "trace sequence is out of range"))
	}
	return healthDecodedBytes(libxray.HealthExportTrace(int64(after)))
}
