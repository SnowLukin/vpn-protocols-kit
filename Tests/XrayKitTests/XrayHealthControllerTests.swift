import Foundation
import XCTest
import XrayKit

/// Runs the real core: every call crosses into Go and its answer comes back
/// as a Swift string.
final class XrayHealthControllerTests: XCTestCase {
    private static let config = """
    {"log": {"loglevel": "none"},
     "outbounds": [{"tag": "a1", "protocol": "freedom"}, {"tag": "block", "protocol": "blackhole"}],
     "healthObservatory": {"subjectSelector": ["a"]},
     "routing": {"balancers": [{"tag": "auto", "selector": ["a"],
                                "strategy": {"type": "leastCost"}, "fallbackTag": "block"}]}}
    """

    func testCallsAnswerNothingWithoutACore() {
        let health = XrayHealthController()

        XCTAssertNil(health.takeReport(final: true))
        XCTAssertNil(health.report())
        XCTAssertNil(health.requestProbe(balancer: "auto", outbounds: []))
        XCTAssertNil(health.probeResult(id: 1))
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
