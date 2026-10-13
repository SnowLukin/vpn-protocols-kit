// Created by Denis Mandych on 04.11.2025

import Foundation
import VpnFoundation.VpnFoundationCore

public protocol XrayProviding: Actor {
    nonisolated var isRunning: Bool { get }
    nonisolated var version: String { get }

    func start(config: Data, datDir: String) throws
    func start(config: String, datDir: String) throws
    func stop() throws
    func configureLogHistory(directory: String?, connectionId: String?, maxSegmentBytes: Int, maxSourceBytes: Int, maxSegments: Int, maxPendingBytes: Int) throws
    nonisolated func logHistoryState() -> String?
}

public extension XrayProviding {
    func start(config: Data) throws {
        try start(config: config, datDir: NSTemporaryDirectory())
    }

    func start(config: String) throws {
        try start(config: config, datDir: NSTemporaryDirectory())
    }
}

public enum XrayError: LocalizedError {
    case callFailed(message: String)
    case invalidResponse

    public var errorDescription: String? {
        switch self {
        case .callFailed(let msg): return msg
        case .invalidResponse: return "Invalid response from LibXray"
        }
    }
}

public actor XrayProvider: XrayProviding {
    public init() {}

    public nonisolated var isRunning: Bool {
        LibXrayGetXrayState() != 0
    }

    public nonisolated var version: String {
        takeGoString(LibXrayXrayVersion()) ?? ""
    }

    public func start(config: Data, datDir: String) throws {
        guard let jsonString = String(data: config, encoding: .utf8) else {
            throw XrayError.callFailed(message: "Config is not UTF-8 JSON")
        }

        try start(config: jsonString, datDir: datDir)
    }

    public func start(config: String, datDir: String) throws {
        try unwrapBase64Response(takeGoString(LibXrayRunXrayFromJSON(datDir, config)))
    }

    public func stop() throws {
        try unwrapBase64Response(takeGoString(LibXrayStopXray()))
    }

    public func configureLogHistory(
        directory: String?, connectionId: String?, maxSegmentBytes: Int,
        maxSourceBytes: Int, maxSegments: Int, maxPendingBytes: Int
    ) throws {
        guard maxSegmentBytes >= 512, maxSourceBytes >= maxSegmentBytes,
              maxSegments >= 1, maxSegments <= maxSourceBytes / maxSegmentBytes,
              maxPendingBytes > 0 else {
            throw XrayError.callFailed(message: "invalid_log_history_policy")
        }
        let payload: String
        if let directory, !directory.isEmpty {
            let object: [String: Any] = [
                "directory": directory, "connectionId": connectionId ?? "",
                "policy": ["maxSegmentBytes": maxSegmentBytes, "maxSourceBytes": maxSourceBytes,
                           "maxSegments": maxSegments, "maxPendingBytes": maxPendingBytes]
            ]
            payload = String(decoding: try JSONSerialization.data(withJSONObject: object), as: UTF8.self)
        } else {
            payload = ""
        }
        guard LibXrayConfigureLogHistory(payload) == 0 else {
            throw XrayError.callFailed(message: "log_history_configuration_failed")
        }
    }

    public nonisolated func logHistoryState() -> String? {
        takeGoString(LibXrayGetLogHistoryState())
    }

    private func unwrapBase64Response(_ str: String?) throws(XrayError) {
        guard let str = str,
              let data = Data(base64Encoded: str) else {
            throw XrayError.invalidResponse
        }
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw XrayError.invalidResponse
        }
        if let errMsg = obj["error"] as? String, !errMsg.isEmpty {
            throw XrayError.callFailed(message: errMsg)
        }
    }
}

/// Host calls of the health observatory of the running core. Every call
/// answers false or nil when no core with a `healthObservatory` section runs,
/// so the caller does not have to know whether the config enabled it.
public protocol XrayHealthControlling: Sendable {
    /// The device moved to another network. `networkId` lets the core
    /// remember working outbounds per network; empty when networks cannot
    /// be told apart.
    func networkChanged(networkId: String) -> Bool
    /// No network; the core pauses its decisions until `networkChanged`.
    func networkLost() -> Bool
    /// The user unlocked the device; the core may check selected outbounds it
    /// has no fresh proof for. Returns at once: true means a core took the
    /// call, not that a check ran or passed.
    func userPresent() -> Bool
    /// `{"dropped": n, "events": [...]}`: events since the previous drain and
    /// how many were lost to the full buffer.
    func drainEvents() -> String?
    /// Local diagnostics only; includes network identity, server_name and last_error.
    /// Send report() or takeReport(final:) to analytics.
    func status() -> String?
    /// `run` comes from `status()`; a request for an earlier run of the core
    /// is ignored. Empty skips the check.
    func pin(balancer: String, outbound: String, run: String) -> Bool
    func release(balancer: String, run: String) -> Bool
    /// Empty `provider` asks every provider.
    func requestRefresh(provider: String) -> Bool
    /// The process is close to the memory limit the system kills it at, so the
    /// core puts off work that can wait; false when memory is fine again.
    func setMemoryLow(_ low: Bool) -> Bool
    /// The report of the window as JSON when the core says one is due, and a
    /// new window; nil when none is due. `final` asks for the last report of
    /// the run before the core stops.
    func takeReport(final: Bool) -> String?
    /// The report a stop would bring now, without closing its window; nil
    /// when it would bring none. A host keeps it in case it is killed.
    func report() -> String?
    /// Probes outbounds of a `leastCost` balancer now; empty `outbounds`
    /// leaves the choice to the core. JSON of the ticket
    /// `{"id", "run", "outbounds"}` or `{"error"}`.
    func requestProbe(balancer: String, outbounds: [String]) -> String?
    /// The request with the ticket id as JSON, with `is_done`; nil when the core
    /// no longer keeps it.
    func probeResult(id: UInt64) -> String?
    /// Puts `headers` over those of the config for the requests of a provider,
    /// such as a new token; an empty value removes one. JSON `{"ok":true}` or
    /// `{"error"}`, which names a header and never its value.
    func setProviderHeaders(provider: String, headers: [String: String]) -> String?
    /// The last set the provider applied, with the headers it holds, as JSON
    /// `{"seq", "set"}`. `set` is a string the host keeps as it is and passes
    /// as `initialAnswer` when it starts the core without a fresh answer. nil when
    /// nothing was applied or nothing changed since `after`, the `seq` the
    /// host kept; 0 asks for the set whatever its number. `{"error"}` for an
    /// unknown provider. The set holds the token: keep it in safe storage.
    func providerSet(provider: String, after: UInt64) -> String?
}

public struct XrayHealthController: XrayHealthControlling {
    public init() {}

    public func networkChanged(networkId: String) -> Bool {
        LibXrayHealthNetworkChanged(networkId) != 0
    }

    public func networkLost() -> Bool {
        LibXrayHealthNetworkLost() != 0
    }

    public func userPresent() -> Bool {
        LibXrayHealthUserPresent() != 0
    }

    public func drainEvents() -> String? {
        takeGoString(LibXrayHealthDrainEvents())
    }

    public func status() -> String? {
        takeGoString(LibXrayHealthStatus())
    }

    public func pin(balancer: String, outbound: String, run: String) -> Bool {
        LibXrayHealthPin(balancer, outbound, run) != 0
    }

    public func release(balancer: String, run: String) -> Bool {
        LibXrayHealthRelease(balancer, run) != 0
    }

    public func requestRefresh(provider: String) -> Bool {
        LibXrayHealthRequestRefresh(provider) != 0
    }

    public func setMemoryLow(_ low: Bool) -> Bool {
        LibXrayHealthSetMemoryLow(low ? 1 : 0) != 0
    }

    public func takeReport(final: Bool) -> String? {
        takeGoString(LibXrayHealthTakeReport(final ? 1 : 0))
    }

    public func report() -> String? {
        takeGoString(LibXrayHealthReport())
    }

    public func requestProbe(balancer: String, outbounds: [String]) -> String? {
        let tags = outbounds.isEmpty
            ? ""
            : String(decoding: (try? JSONSerialization.data(withJSONObject: outbounds)) ?? Data(), as: UTF8.self)
        return takeGoString(LibXrayHealthRequestProbe(balancer, tags))
    }

    public func probeResult(id: UInt64) -> String? {
        takeGoString(LibXrayHealthProbeResult(id))
    }

    public func setProviderHeaders(provider: String, headers: [String: String]) -> String? {
        let object = String(decoding: (try? JSONSerialization.data(withJSONObject: headers)) ?? Data(), as: UTF8.self)
        return takeGoString(LibXrayHealthSetProviderHeaders(provider, object))
    }

    public func providerSet(provider: String, after: UInt64) -> String? {
        takeGoString(LibXrayHealthProviderSet(provider, after))
    }
}

/// The Go exports allocate their strings with C.CString and leave them to the
/// caller to free.
private func takeGoString(_ response: UnsafeMutablePointer<CChar>?) -> String? {
    guard let response else { return nil }
    defer { free(response) }
    return String(cString: response)
}
