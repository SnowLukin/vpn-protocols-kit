import Darwin
import VpnFoundation.HevSocks5Tunnel
import XCTest
@testable import Tun2SocksKit

/// Runs the real hev on one end of a socketpair instead of a utun device.
final class Socks5SessionGuardTests: XCTestCase {
    private static let guardedConfig = """
    tunnel:
      mtu: 1500
    socks5:
      port: 1080
      address: 127.0.0.1
      udp: 'udp'
    misc:
      log-level: error
      max-session-count: 128
      max-buffer-size: 4194304
      dns-priority-sessions: 16
      dns-priority-addresses: '1.1.1.1'
    """

    private var fds: [Int32] = [-1, -1]
    private var provider: Socks5TunnelProvider!

    override func setUp() {
        super.setUp()
        XCTAssertEqual(socketpair(AF_UNIX, SOCK_DGRAM, 0, &fds), 0)
        let fd = fds[0]
        provider = Socks5TunnelProvider(resolveTunnelFileDescriptor: { fd })
    }

    override func tearDown() async throws {
        _ = await provider.setMemoryProbe(nil)
        fds.forEach { close($0) }
        provider = nil
        try await super.tearDown()
    }

    func testRelieveWithoutRunningTunnelFails() async {
        let relieved = await provider.relieve(.udp)
        XCTAssertFalse(relieved)
    }

    func testRunningTunnelReportsLimitsFromConfigAndRelieves() async throws {
        try await provider.start(with: .string(content: Self.guardedConfig)) { _ in }
        try await Task.sleep(nanoseconds: 300_000_000)

        let runningStats = await provider.sessionStats()
        let stats = try XCTUnwrap(runningStats)
        XCTAssertEqual(stats.maxSessionCount, 128)
        XCTAssertEqual(stats.bufferLimit, 4_194_304)
        XCTAssertEqual(stats.admissionUdp, .open)
        XCTAssertEqual(stats.admissionTcp, .open)
        XCTAssertNil(stats.lastProbeKb)
        XCTAssertEqual(stats.dnsCap, 16)
        let relievedRunning = await provider.relieve([.udp, .tcp])
        XCTAssertTrue(relievedRunning)

        await provider.stop()
        let relievedStopped = await provider.relieve(.udp)
        let statsStopped = await provider.sessionStats()
        XCTAssertFalse(relievedStopped)
        XCTAssertNil(statsStopped)
    }

    func testMemoryProbeRejectsSwappedThresholds() async {
        let swapped = Socks5MemoryProbeConfig(
            probe: { _ in 0 },
            holdBelowKb: 8 * 1024,
            closeBelowKb: 12 * 1024,
            hysteresisKb: 0
        )
        let swappedAccepted = await provider.setMemoryProbe(swapped)
        XCTAssertFalse(swappedAccepted)

        let valid = Socks5MemoryProbeConfig(
            probe: { _ in 0 },
            holdBelowKb: 12 * 1024,
            closeBelowKb: 8 * 1024,
            hysteresisKb: 2 * 1024
        )
        let validAccepted = await provider.setMemoryProbe(valid)
        let offAccepted = await provider.setMemoryProbe(nil)
        XCTAssertTrue(validAccepted)
        XCTAssertTrue(offAccepted)
    }

    func testStatsMapEveryField() {
        var raw = HevSocks5TunnelSessionStats()
        raw.udp_live = 1
        raw.tcp_live = 2
        raw.dying = 3
        raw.udp_queued_frames = 4
        raw.admission_udp = 1
        raw.admission_tcp = 2
        raw.max_session_count = 5
        raw.protected_live = 6
        raw.last_probe_kb = 7
        raw.udp_created = 8
        raw.tcp_created = 9
        raw.udp_evicted = 10
        raw.tcp_evicted = 11
        raw.udp_refused = 12
        raw.tcp_refused = 13
        raw.udp_relieved = 14
        raw.tcp_relieved = 15
        raw.udp_refused_adm = 16
        raw.tcp_refused_adm = 17
        raw.udp_queue_dropped = 18
        raw.probe_hold_ms = 19
        raw.probe_closed_ms = 20
        raw.dns_live = 21
        raw.dns_cap = 22
        raw.dns_created = 23
        raw.dns_evicted = 24
        raw.dns_refused = 25
        raw.dns_overflow = 26
        raw.buffer_limit = 27
        raw.buffer_used = 28
        raw.buffer_reclaimed = 29

        let stats = Socks5SessionStats(raw)

        XCTAssertEqual(
            [
                stats.udpLive, stats.tcpLive, stats.dying, stats.udpQueuedFrames,
                stats.maxSessionCount, stats.protectedLive, stats.lastProbeKb ?? -1,
                stats.udpCreated, stats.tcpCreated, stats.udpEvicted, stats.tcpEvicted,
                stats.udpRefused, stats.tcpRefused, stats.udpRelieved, stats.tcpRelieved,
                stats.udpRefusedByAdmission, stats.tcpRefusedByAdmission, stats.udpQueueDropped,
                stats.probeHoldMs, stats.probeClosedMs,
                stats.dnsLive, stats.dnsCap, stats.dnsCreated, stats.dnsEvicted, stats.dnsRefused, stats.dnsOverflow,
                stats.bufferLimit, stats.bufferUsed, stats.bufferReclaimed,
            ],
            Array(1...29)
        )
        XCTAssertEqual(stats.admissionUdp, .hold)
        XCTAssertEqual(stats.admissionTcp, .closed)
    }

    func testUnknownProbeResultIsNil() {
        var raw = HevSocks5TunnelSessionStats()
        raw.last_probe_kb = -1
        XCTAssertNil(Socks5SessionStats(raw).lastProbeKb)
    }
}
