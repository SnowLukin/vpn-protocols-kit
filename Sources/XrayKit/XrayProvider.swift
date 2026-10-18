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

/// Results from health observatory commands, including errors when the core is stopped.
public struct XrayHealthCommandError: Decodable, Equatable {
    public let code: String
    public let message: String
}

public struct XrayHealthResult<Payload: Decodable>: Decodable {
    public let success: Bool
    public let run: String?
    public let data: Payload?
    public let error: XrayHealthCommandError?
}

/// A typed JSON value for extensible diagnostics and complete provider sets.
public indirect enum XrayHealthJSON: Codable, Equatable {
    case object([String: XrayHealthJSON]), array([XrayHealthJSON]), string(String), number(Decimal), bool(Bool), null
    public init(from decoder: Decoder) throws {
        let value = try decoder.singleValueContainer()
        if value.decodeNil() { self = .null }
        else if let x = try? value.decode(Bool.self) { self = .bool(x) }
        else if let x = try? value.decode(String.self) { self = .string(x) }
        else if let x = try? value.decode(Decimal.self) { self = .number(x) }
        else if let x = try? value.decode([String: XrayHealthJSON].self) { self = .object(x) }
        else { self = .array(try value.decode([XrayHealthJSON].self)) }
    }
    public func encode(to encoder: Encoder) throws {
        var value = encoder.singleValueContainer()
        switch self {
        case .object(let x): try value.encode(x)
        case .array(let x): try value.encode(x)
        case .string(let x): try value.encode(x)
        case .number(let x): try value.encode(x)
        case .bool(let x): try value.encode(x)
        case .null: try value.encodeNil()
        }
    }
}

public struct XrayHealthProbeRequest: Encodable, Equatable {
    public let balancer: String
    public let outbounds: [String]
    public let isUdp: Bool
    public init(balancer: String, outbounds: [String] = [], isUdp: Bool = false) {
        self.balancer = balancer
        self.outbounds = outbounds
        self.isUdp = isUdp
    }
}
public struct XrayHealthProbeTicket: Decodable {
    public let id: UInt64
    public let run: String
    public let outbounds: [String]
}
public struct XrayHealthProbeOutbound: Decodable {
    public let outbound: String
    public let result: String
    public let source: String?
    public let rttMs: Int64?
    public let udp: XrayHealthJSON?
    enum CodingKeys: String, CodingKey { case outbound, result, source, udp; case rttMs = "rtt_ms" }
}
public struct XrayHealthProbeResult: Decodable {
    public let id: UInt64
    public let run: String
    public let balancer: String
    public let isUdp: Bool
    public let isDone: Bool
    public let ageMs: Int64
    public let end: String?
    public let outbounds: [XrayHealthProbeOutbound]
    enum CodingKeys: String, CodingKey {
        case id, run, balancer, end, outbounds
        case isUdp = "is_udp", isDone = "is_done", ageMs = "age_ms"
    }
}
public struct XrayHealthProviderSet: Decodable {
    public let seq: UInt64
    /// Complete object valid as providers[].initialAnswer, including credentials.
    /// Store only in protected local storage. Never send to analytics.
    public let set: XrayHealthJSON
}
public struct XrayHealthEvent: Decodable {
    public let seq: UInt64
    public let ts: Int64
    public let type: String
    public let fields: [String: XrayHealthJSON]?
}
public struct XrayHealthEvents: Decodable {
    public let events: [XrayHealthEvent]
    public let dropped: UInt64
}
public struct XrayHealthAdaptiveHeader: Decodable {
    public let name: String
    public let value: String
}

public struct XrayHealthEmpty: Decodable {}

public protocol XrayHealthControlling: Sendable {
    func adaptiveHeader() -> XrayHealthResult<XrayHealthAdaptiveHeader>?
    func networkChanged(networkId: String) -> Bool
    func networkChangedWithLabels(networkId: String, labels: String) -> Bool
    func networkLost() -> Bool
    func userPresent() -> Bool
    func setMemoryLow(_ low: Bool) -> Bool
    func pin(balancer: String, outbound: String, run: String) -> Bool
    func release(balancer: String, run: String) -> Bool
    func requestProviderRefresh(provider: String) -> Bool
    func drainEvents() -> XrayHealthResult<XrayHealthEvents>?
    /// Local diagnostics only: addresses and network identity may be present.
    func status() -> XrayHealthResult<XrayHealthJSON>?
    func peekReport() -> XrayHealthResult<XrayHealthJSON>?
    func takeReport(isFinal: Bool) -> XrayHealthResult<XrayHealthJSON>?
    func requestProbe(_ request: XrayHealthProbeRequest) -> XrayHealthResult<XrayHealthProbeTicket>?
    func probeResult(run: String, id: UInt64) -> XrayHealthResult<XrayHealthProbeResult>?
    func setProviderHeaders(provider: String, headers: [String: String]) -> XrayHealthResult<XrayHealthEmpty>?
    func setProviderURLs(provider: String, urls: [String]) -> XrayHealthResult<XrayHealthEmpty>?
    /// Raw evidence for a separate local trace log. Never send to analytics.
    func exportTrace(after: UInt64) -> XrayHealthResult<XrayHealthJSON>?
    func exportProviderSet(provider: String, after: UInt64) -> XrayHealthResult<XrayHealthProviderSet>?
}

public extension XrayHealthControlling {
    func adaptiveHeader() -> XrayHealthResult<XrayHealthAdaptiveHeader>? { nil }
    func exportTrace(after: UInt64) -> XrayHealthResult<XrayHealthJSON>? { nil }
}

public struct XrayHealthController: XrayHealthControlling {
    private let traceCommand: @Sendable (UInt64) -> String?
    private let providerURLsCommand: @Sendable (String, String) -> String?
    public init() {
        self.traceCommand = { after in takeGoString(LibXrayHealthExportTrace(after)) }
        self.providerURLsCommand = { provider, json in takeGoString(LibXrayHealthSetProviderURLs(provider, json)) }
    }
    init(providerURLsCommand: @escaping @Sendable (String, String) -> String?) {
        self.traceCommand = { after in takeGoString(LibXrayHealthExportTrace(after)) }
        self.providerURLsCommand = providerURLsCommand
    }
    init(traceCommand: @escaping @Sendable (UInt64) -> String?) {
        self.traceCommand = traceCommand
        self.providerURLsCommand = { provider, json in takeGoString(LibXrayHealthSetProviderURLs(provider, json)) }
    }
    public func exportTrace(after: UInt64) -> XrayHealthResult<XrayHealthJSON>? {
        guard let response = traceCommand(after) else { return nil }
        return try? JSONDecoder().decode(XrayHealthResult<XrayHealthJSON>.self, from: Data(response.utf8))
    }
    public func setProviderURLs(provider: String, urls: [String]) -> XrayHealthResult<XrayHealthEmpty>? {
        guard let bytes = try? JSONEncoder().encode(urls),
              let response = providerURLsCommand(provider, String(decoding: bytes, as: UTF8.self)) else { return nil }
        return try? JSONDecoder().decode(XrayHealthResult<XrayHealthEmpty>.self, from: Data(response.utf8))
    }
    public func adaptiveHeader() -> XrayHealthResult<XrayHealthAdaptiveHeader>? { decodeHealth(LibXrayHealthAdaptiveHeader()) }
    public func networkChanged(networkId: String) -> Bool { LibXrayHealthNetworkChanged(networkId) != 0 }
    public func networkChangedWithLabels(networkId: String, labels: String) -> Bool { LibXrayHealthNetworkChangedWithLabels(networkId, labels) != 0 }
    public func networkLost() -> Bool { LibXrayHealthNetworkLost() != 0 }
    public func userPresent() -> Bool { LibXrayHealthUserPresent() != 0 }
    public func setMemoryLow(_ low: Bool) -> Bool { LibXrayHealthSetMemoryLow(low ? 1 : 0) != 0 }
    public func pin(balancer: String, outbound: String, run: String) -> Bool { LibXrayHealthPin(balancer, outbound, run) != 0 }
    public func release(balancer: String, run: String) -> Bool { LibXrayHealthRelease(balancer, run) != 0 }
    public func requestProviderRefresh(provider: String) -> Bool { LibXrayHealthRequestProviderRefresh(provider) != 0 }
    public func drainEvents() -> XrayHealthResult<XrayHealthEvents>? { decodeHealth(LibXrayHealthDrainEvents()) }
    public func status() -> XrayHealthResult<XrayHealthJSON>? { decodeHealth(LibXrayHealthStatus()) }
    public func peekReport() -> XrayHealthResult<XrayHealthJSON>? { decodeHealth(LibXrayHealthPeekReport()) }
    public func takeReport(isFinal: Bool) -> XrayHealthResult<XrayHealthJSON>? { decodeHealth(LibXrayHealthTakeReport(isFinal ? 1 : 0)) }
    public func requestProbe(_ request: XrayHealthProbeRequest) -> XrayHealthResult<XrayHealthProbeTicket>? {
        guard let bytes = try? JSONEncoder().encode(request) else { return nil }
        return decodeHealth(LibXrayHealthRequestProbe(String(decoding: bytes, as: UTF8.self)))
    }
    public func probeResult(run: String, id: UInt64) -> XrayHealthResult<XrayHealthProbeResult>? { decodeHealth(LibXrayHealthProbeResult(run, id)) }
    public func setProviderHeaders(provider: String, headers: [String: String]) -> XrayHealthResult<XrayHealthEmpty>? {
        guard let bytes = try? JSONEncoder().encode(headers) else { return nil }
        return decodeHealth(LibXrayHealthSetProviderHeaders(provider, String(decoding: bytes, as: UTF8.self)))
    }
    public func exportProviderSet(provider: String, after: UInt64) -> XrayHealthResult<XrayHealthProviderSet>? { decodeHealth(LibXrayHealthExportProviderSet(provider, after)) }
}

private func decodeHealth<Payload: Decodable>(_ response: UnsafeMutablePointer<CChar>?) -> XrayHealthResult<Payload>? {
    guard let response else { return nil }
    defer { free(response) }
    return try? JSONDecoder().decode(XrayHealthResult<Payload>.self, from: Data(String(cString: response).utf8))
}

private func takeGoString(_ response: UnsafeMutablePointer<CChar>?) -> String? {
 guard let response else {return nil};defer {free(response)};return String(cString:response)
}
