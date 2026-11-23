#ifndef VPNFOUNDATION_H
#define VPNFOUNDATION_H

#include <stdbool.h>
#include <stdint.h>
#include <sys/types.h>

typedef void (*logger_fn_t)(void *context, int level, const char *msg);
extern void wgSetLogger(void *context, logger_fn_t logger_fn);
extern int wgTurnOn(const char *settings, int32_t tun_fd);
extern void wgTurnOff(int handle);
extern int64_t wgSetConfig(int handle, const char *settings);
extern char *wgGetConfig(int handle);
extern void wgBumpSockets(int handle);
extern void wgDisableSomeRoamingForBrokenMobileSemantics(int handle);
extern const char *wgVersion();

extern char *LibXrayRunXray(const char *datDir, const char *configPath, int64_t maxMemory);
extern char *LibXrayRunXrayFromJSON(const char *datDir, const char *configPath);
extern char *LibXrayStopXray();
extern char *LibXrayXrayVersion();
extern int LibXrayGetXrayState();
extern char *LibXrayTestXray(const char *datDir, const char *configPath);
extern char *LibXrayPing(const char *datDir, const char *configPath, int timeout, const char *url, const char *proxy);
extern char *LibXrayCountGeoData(const char *datDir, const char *name, const char *geoType);
extern char *LibXrayReadGeoFiles(const char *data);
extern int LibXrayConfigureLogHistory(const char *configJSON);
extern char *LibXraySetCrashOutput(const char *path);
extern char *LibXrayGetLogHistoryState(void);

extern int LibXrayHealthNetworkChanged(const char *networkId);
extern int LibXrayHealthNetworkChangedWithLabels(const char *networkId, const char *labels);
extern int LibXrayHealthNetworkLost(void);
extern int LibXrayHealthUserPresent(void);
extern char *LibXrayHealthDrainEvents(void);
extern char *LibXrayHealthStatus(void);
extern char *LibXrayHealthAdaptiveHeader(void);
extern int LibXrayHealthPin(const char *balancer, const char *outbound, const char *run);
extern int LibXrayHealthRelease(const char *balancer, const char *run);
extern int LibXrayHealthRequestProviderRefresh(const char *provider);
extern int LibXrayHealthSetMemoryLow(int low);
extern char *LibXrayHealthTakeReport(int final);
extern char *LibXrayHealthPeekReport(void);
extern char *LibXrayHealthRequestProbe(const char *requestJSON);
extern char *LibXrayHealthProbeResult(const char *run, uint64_t id);
extern char *LibXrayHealthSetProviderURLs(const char *provider, const char *urlsJSON);
extern char *LibXrayHealthSetProviderHeaders(const char *provider, const char *headersJSON);
extern char *LibXrayHealthExportProviderSet(const char *provider, uint64_t after);
extern char *LibXrayHealthExportTrace(uint64_t after);
extern char *LibXrayRuntimeStats(void);

#endif
