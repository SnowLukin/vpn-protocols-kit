import Foundation
import XCTest
@testable import XrayKit

final class XrayHealthControllerTests: XCTestCase {
    func testTraceExportPreservesCursorAndPayload() throws {
        let health = XrayHealthController(traceCommand: { after in
            XCTAssertEqual(after, 42)
            return #"{"success":true,"run":"r","data":{"started":123,"seq":44,"dropped":2,"records":[{"seq":44,"kind":"event"}]}}"#
        })
        let result = try XCTUnwrap(health.exportTrace(after: 42))
        XCTAssertTrue(result.success)
        XCTAssertEqual(result.run, "r")
        guard case .object(let payload)? = result.data else { return XCTFail("missing trace payload") }
        XCTAssertEqual(payload["seq"], .number(44))
        XCTAssertEqual(payload["dropped"], .number(2))
        XCTAssertEqual(payload["records"], .array([.object(["seq": .number(44), "kind": .string("event")])]))
    }
    func testTraceExportStopped() {
        let health = XrayHealthController()
        XCTAssertEqual(health.exportTrace(after: 0)?.error?.code, "not_running")
    }

    func testTraceExportReachesRunningCore() async throws {
        let xray = XrayProvider()
        try await xray.start(config: #"{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{"telemetry":{"trace":{}}}}"#, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()
        let result = try XCTUnwrap(health.exportTrace(after: 0))
        XCTAssertTrue(result.success)
        guard case .object(let payload)? = result.data else { return XCTFail("missing trace payload") }
        XCTAssertNotNil(payload["started"])
        XCTAssertNotNil(payload["seq"])
        XCTAssertNotNil(payload["records"])
        XCTAssertEqual(health.exportTrace(after: UInt64.max)?.error?.code, "invalid_argument")
    }
    func testProviderURLsEncodesOrderedURLsAndDecodesResult() throws {
        let urls = ["https://first.example/provider?q=1", "https://second.example/provider?q=1"]
        let health = XrayHealthController(providerURLsCommand: { provider, json in
            XCTAssertEqual(provider, "fresh")
            XCTAssertEqual(try? JSONDecoder().decode([String].self, from: Data(json.utf8)), urls)
            return #"{"success":false,"error":{"code":"unknown_provider","message":"unknown"}}"#
        })
        let result = try XCTUnwrap(health.setProviderURLs(provider: "fresh", urls: urls))
        XCTAssertFalse(result.success)
        XCTAssertEqual(result.error?.code, "unknown_provider")
    }

    func testProviderURLsMissingCoreReturnsStructuredResult() {
        XCTAssertEqual(XrayHealthController().setProviderURLs(provider: "fresh", urls: ["https://api.example/provider"])?.error?.code, "not_running")
    }

    func testAdaptiveHeaderComesFromCoreBeforeStart() throws {
        let result = try XCTUnwrap(XrayHealthController().adaptiveHeader())
        XCTAssertTrue(result.success)
        let header = try XCTUnwrap(result.data)
        XCTAssertEqual(header.name, "Xray-Adaptive")
        XCTAssertTrue(header.value.contains("xray=\""))
        XCTAssertTrue(header.value.contains("api="))
        XCTAssertTrue(header.value.contains("provider="))
    }

    func testTypedProbeEncodingPreservesUDP() throws {
        let request = XrayHealthProbeRequest(balancer: "auto", outbounds: ["a"], isUdp: true)
        let object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(request)) as? [String: Any]
        XCTAssertEqual(object?["balancer"] as? String, "auto")
        XCTAssertEqual(object?["outbounds"] as? [String], ["a"])
        XCTAssertEqual(object?["isUdp"] as? Bool, true)
    }
    func testStructuredResultDecodingAndObjectSet() throws {
        let result = try JSONDecoder().decode(XrayHealthResult<XrayHealthProviderSet>.self, from: Data(#"{"success":true,"run":"r","data":{"seq":7,"set":{"protocol":1,"headers":{"Authorization":"Bearer saved"}}}}"#.utf8))
        XCTAssertTrue(result.success)
        XCTAssertEqual(result.data?.seq, 7)
        guard case .object(let set)? = result.data?.set else { return XCTFail("set must be an object") }
        XCTAssertEqual(set["headers"], .object(["Authorization": .string("Bearer saved")]))
        let refusal = try JSONDecoder().decode(XrayHealthResult<XrayHealthProbeTicket>.self, from: Data(#"{"success":false,"error":{"code":"feature_disabled","message":"UDP probes are disabled"}}"#.utf8))
        XCTAssertEqual(refusal.error?.code, "feature_disabled")
        XCTAssertNil(refusal.data)
    }
    func testMissingCoreReturnsStructuredErrors() {
        let health = XrayHealthController()
        XCTAssertEqual(health.status()?.error?.code, "not_running")
        XCTAssertEqual(health.takeReport(isFinal: true)?.error?.code, "not_running")
        XCTAssertEqual(health.peekReport()?.error?.code, "not_running")
        XCTAssertEqual(health.requestProbe(.init(balancer: "auto", isUdp: true))?.error?.code, "not_running")
        XCTAssertEqual(health.probeResult(run: "previous", id: 1)?.error?.code, "not_running")
        XCTAssertFalse(health.networkChangedWithLabels(networkId: "net", labels: "{broken"))
        XCTAssertFalse(health.userPresent())
        XCTAssertFalse(health.setMemoryLow(true))
    }
    func testNetworkLabelsOffAcceptsMalformedMetadata() async throws {
        let xray = XrayProvider()
        try await xray.start(config: #"{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{}}"#, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()
        for labels in [#"{"type":"wifi"}"#, "{broken", "null", String(repeating: "x", count: 9000)] {
            XCTAssertTrue(health.networkChangedWithLabels(networkId: "off", labels: labels))
            guard case .object(let state)? = health.status()?.data else { return XCTFail("missing status") }
            XCTAssertEqual(state["network_id"], .string("off"))
            XCTAssertNil(state["network"])
        }
        XCTAssertTrue(health.networkChanged(networkId: "old-abi"))
    }
    func testNetworkLabelsOnRejectsMalformedMetadataAtomically() async throws {
        let xray = XrayProvider()
        try await xray.start(config: #"{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{"network":{"hostLabels":{}},"telemetry":{"report":{"quietSampleFraction":1}}}}"#, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()
        XCTAssertTrue(health.networkChangedWithLabels(networkId: "home", labels: #"{"type":"wifi"}"#))
        guard case .object(let before)? = health.status()?.data else { return XCTFail("missing status") }
        XCTAssertEqual(before["network_id"], .string("home"))
        XCTAssertEqual(before["network"], .object(["host": .object(["type": .string("wifi")])]))
        let networks = try XCTUnwrap(reportNetworks(health))
        XCTAssertFalse(networks.isEmpty)
        for labels in ["{broken", "null", "[]", #"{"type":3}"#, String(repeating: "x", count: 9000)] {
            XCTAssertFalse(health.networkChangedWithLabels(networkId: "must-not-apply", labels: labels))
            guard case .object(let after)? = health.status()?.data else { return XCTFail("missing status") }
            XCTAssertEqual(after["network_id"], before["network_id"])
            XCTAssertEqual(after["generation"], before["generation"])
            XCTAssertEqual(after["network"], before["network"])
            XCTAssertEqual(reportNetworks(health), networks)
        }
        XCTAssertTrue(health.networkChanged(networkId: "next"))
        guard case .object(let final)? = health.status()?.data else { return XCTFail("missing status") }
        XCTAssertEqual(final["network_id"], .string("next"))
        XCTAssertNil(final["network"])
    }
    private func reportNetworks(_ health: XrayHealthController) -> [XrayHealthJSON]? {
        guard case .object(let report)? = health.peekReport()?.data,
              case .array(let segments)? = report["quality"] else { return nil }
        return segments.compactMap { segment in
            guard case .object(let object) = segment else { return nil }
            return object["network"]
        }
    }
    func testTypedUDPRequestReachesTheRunningCore() async throws {
        let config = #"{"log":{"loglevel":"none"},"outbounds":[{"tag":"direct","protocol":"freedom"}],"healthObservatory":{"probes":{"requests":{}}}}"#
        let xray = XrayProvider()
        try await xray.start(config: config, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()
        XCTAssertTrue(health.status()?.success == true)
        XCTAssertEqual(health.requestProbe(.init(balancer: "auto", isUdp: true))?.error?.code, "feature_disabled")
        XCTAssertEqual(health.requestProbe(.init(balancer: "auto", isUdp: false))?.error?.code, "unknown_balancer")
        XCTAssertEqual(health.probeResult(run: "previous", id: 1)?.error?.code, "stale_run")
        XCTAssertFalse(health.userPresent())
        XCTAssertFalse(health.setMemoryLow(true))
    }
}
