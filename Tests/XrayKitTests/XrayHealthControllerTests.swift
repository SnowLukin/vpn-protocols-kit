import Foundation
import XCTest
import XrayKit

/// Runs the real core: every call crosses into Go and its answer comes back
/// as a Swift string.
final class XrayHealthControllerTests: XCTestCase {
    private static let config = """
    {"log": {"loglevel": "none"},
     "outbounds": [{"tag": "a1", "protocol": "freedom", "path": {"balancer": "auto", "cost": 1}}, {"tag": "block", "protocol": "blackhole"}],
     "healthObservatory": {},
     "routing": {"balancers": [{"tag": "auto",
                                "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}
    """

    func testCallsAnswerNothingWithoutACore() {
        let health = XrayHealthController()

        XCTAssertNil(health.takeReport(final: true))
        XCTAssertNil(health.report())
        XCTAssertNil(health.requestProbe(balancer: "auto", outbounds: []))
        XCTAssertNil(health.probeResult(id: 1))
        XCTAssertNil(health.setProviderHeaders(provider: "fresh", headers: ["X-A": "v"]))
        XCTAssertNil(health.providerSet(provider: "fresh", after: 0))
    }

    func testUserPresentIsTakenOnlyByARunningCore() async throws {
        let health = XrayHealthController()
        XCTAssertFalse(health.userPresent())

        let xray = XrayProvider()
        try await xray.start(config: Self.config, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        XCTAssertTrue(health.userPresent())

        try await xray.stop()
        XCTAssertFalse(health.userPresent())
    }

    /// The provider never makes a request: its triggers are off.
    private static let providerConfig = """
    {"log": {"loglevel": "none"},
     "outbounds": [{"tag": "direct", "protocol": "freedom"}, {"tag": "p-old", "protocol": "blackhole", "path": {"balancer": "auto", "cost": 1}}],
     "routing": {"balancers": [{"tag": "auto", "strategy": {"type": "leastCost", "settings": {}}}]},
     "healthObservatory": {"providers": [{
       "tag": "fresh", "url": "http://127.0.0.1:9/set", "isPlainHttpAllowed": true, "via": ["direct"],
       "triggers": {"interval": "1h", "minHealthyOutbounds": 0, "shouldRefreshWhenExhausted": false, "maxAge": "0s", "networkChangeMode": "never"},
       "apply": {"balancer": "auto", "tagPrefix": "p-", "allowedProtocols": ["freedom"]},
       "initialAnswer": {"protocol": 1, "version": "v1", "outbounds": [{"tag": "x1", "path": {"balancer": "auto", "cost": 1}, "protocol": "freedom"}],
                         "headers": {"Authorization": "Bearer saved"}}}]}}
    """

    private struct KeptSet: Decodable {
        let seq: UInt64
        let set: String

        var headers: [String: String] {
            let object = try? JSONSerialization.jsonObject(with: Data(set.utf8)) as? [String: Any]
            return object?["headers"] as? [String: String] ?? [:]
        }
    }

    private func keptSet(_ json: String?, file: StaticString = #filePath, line: UInt = #line) throws -> KeptSet {
        let json = try XCTUnwrap(json, file: file, line: line)
        return try JSONDecoder().decode(KeptSet.self, from: Data(json.utf8))
    }

    func testRunningCoreTakesProviderHeadersAndHandsOutTheSet() async throws {
        let xray = XrayProvider()
        try await xray.start(config: Self.providerConfig, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()

        let started = try keptSet(health.providerSet(provider: "fresh", after: 0))
        XCTAssertEqual(started.headers, ["Authorization": "Bearer saved"])
        XCTAssertGreaterThan(started.seq, 0)
        XCTAssertNil(health.providerSet(provider: "fresh", after: started.seq))

        // Slashes and non-ASCII letters of a token cross the boundary as they are.
        let token = "Bearer ü/é=="
        let accepted = try XCTUnwrap(health.setProviderHeaders(provider: "fresh", headers: ["Authorization": token]))
        XCTAssertEqual(accepted, #"{"ok":true}"#)
        let rotated = try keptSet(health.providerSet(provider: "fresh", after: started.seq))
        XCTAssertGreaterThan(rotated.seq, started.seq)
        XCTAssertEqual(rotated.headers, ["Authorization": token])

        XCTAssertEqual(health.setProviderHeaders(provider: "fresh", headers: ["Authorization": ""]), #"{"ok":true}"#)
        let removed = try keptSet(health.providerSet(provider: "fresh", after: rotated.seq))
        XCTAssertEqual(removed.headers, [:])
    }

    func testProviderCallsOfARunningCoreAnswerErrors() async throws {
        let xray = XrayProvider()
        try await xray.start(config: Self.providerConfig, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()

        let unknown = try XCTUnwrap(health.setProviderHeaders(provider: "nope", headers: ["X-A": "v"]))
        let transport = try XCTUnwrap(health.setProviderHeaders(provider: "fresh", headers: ["Host": "s3cr3t"]))
        let lineBreak = try XCTUnwrap(health.setProviderHeaders(provider: "fresh", headers: ["X-A": "s3cr3t\nX-B: 1"]))
        let noSet = try XCTUnwrap(health.providerSet(provider: "nope", after: 0))

        XCTAssertTrue(unknown.contains("no provider nope"), unknown)
        XCTAssertTrue(transport.contains("Host cannot be set"), transport)
        XCTAssertTrue(lineBreak.contains("X-A"), lineBreak)
        XCTAssertTrue(noSet.contains("no provider nope"), noSet)
        XCTAssertFalse((transport + lineBreak).contains("s3cr3t"), "an error quotes a value")
    }

    func testRunningCoreAnswersReportAndProbeCalls() async throws {
        let xray = XrayProvider()
        try await xray.start(config: Self.config, datDir: NSTemporaryDirectory())
        addTeardownBlock { try? await xray.stop() }
        let health = XrayHealthController()

        let unknown = try XCTUnwrap(health.requestProbe(balancer: "nope", outbounds: ["a1"]))
        let unused = try XCTUnwrap(health.requestProbe(balancer: "auto", outbounds: []))

        XCTAssertTrue(unknown.contains("no such balancer"), unknown)
        XCTAssertTrue(unused.contains("no candidates yet"), unused)
        XCTAssertNil(health.probeResult(id: 1))
        XCTAssertNil(health.takeReport(final: false))
        XCTAssertNil(health.report())
        XCTAssertNil(health.takeReport(final: true))
        XCTAssertNotNil(health.status())
    }
}
