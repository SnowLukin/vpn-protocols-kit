import Foundation
import VpnFoundation.HevSocks5Tunnel
#if os(iOS)
import os
#endif

/// Session kinds for `relieve` and the memory probe.
public struct Socks5SessionTypes: OptionSet, Sendable {
    public let rawValue: Int32

    public init(rawValue: Int32) {
        self.rawValue = rawValue
    }

    public static let udp = Socks5SessionTypes(rawValue: Int32(HEV_SOCKS5_TUNNEL_SESSION_UDP))
    public static let tcp = Socks5SessionTypes(rawValue: Int32(HEV_SOCKS5_TUNNEL_SESSION_TCP))
}

/// Whether hev lets new sessions in.
public enum Socks5Admission: Int32, Sendable {
    /// New sessions are limited only by `misc.max-session-count`.
    case open = 0
    /// No growth: a new session only takes the place of a silent one of the same kind.
    case hold = 1
    /// No new sessions, live ones keep working.
    case closed = 2
}

/// Bytes the process can still allocate before its limit, negative if unknown.
/// hev calls it on its own thread at most once per
/// `Socks5MemoryProbeConfig.intervalMs`, so it must be fast and must not block.
public typealias Socks5MemoryProbe = @convention(c) (UnsafeMutableRawPointer?) -> Int64

/// Lets hev switch admission by itself from the memory the process has left.
/// Thresholds are in KiB of memory left, not of memory used. Unchecked
/// Sendable: the probe is a C function pointer and cannot capture state.
public struct Socks5MemoryProbeConfig: @unchecked Sendable {
    public var probe: Socks5MemoryProbe
    /// The last probe result is reused for this long.
    public var intervalMs: Int
    /// Less than this left: `.hold`.
    public var holdBelowKb: Int
    /// Less than this left: `.closed`. Must not be above `holdBelowKb`.
    public var closeBelowKb: Int
    /// A state is left only this far above its threshold.
    public var hysteresisKb: Int
    /// A session younger than this has not taken its memory yet,
    public var youngMs: Int
    /// so this much is reserved for each one that grew the live count.
    public var youngReserveKb: Int
    /// Session kinds the probe may put in `.hold`.
    public var holdTypes: Socks5SessionTypes
    /// Session kinds the probe may put in `.closed`; the others get `.hold`
    /// if `holdTypes` has them.
    public var closeTypes: Socks5SessionTypes

    public init(
        probe: Socks5MemoryProbe,
        intervalMs: Int = 50,
        holdBelowKb: Int,
        closeBelowKb: Int,
        hysteresisKb: Int,
        youngMs: Int = 1_000,
        youngReserveKb: Int = 0,
        holdTypes: Socks5SessionTypes = [.udp, .tcp],
        closeTypes: Socks5SessionTypes = [.udp, .tcp]
    ) {
        self.probe = probe
        self.intervalMs = intervalMs
        self.holdBelowKb = holdBelowKb
        self.closeBelowKb = closeBelowKb
        self.hysteresisKb = hysteresisKb
        self.youngMs = youngMs
        self.youngReserveKb = youngReserveKb
        self.holdTypes = holdTypes
        self.closeTypes = closeTypes
    }
}

#if os(iOS)
public extension Socks5MemoryProbeConfig {
    /// Memory left before iOS kills this process. `os_proc_available_memory`
    /// also returns 0 where no limit applies (an iOS app on a Mac), so set this
    /// probe only in a process that has the limit: there 0 means the process
    /// is at it and new sessions must be refused.
    static let processAvailableMemory: Socks5MemoryProbe = { _ in
        Int64(os_proc_available_memory())
    }
}
#endif

/// Session counters of hev. Counters restart with every tunnel start.
public struct Socks5SessionStats: Sendable, Equatable {
    public let udpLive: Int
    public let tcpLive: Int
    /// Closed sessions that have not released their memory yet.
    public let dying: Int
    /// Datagrams waiting in all UDP session queues.
    public let udpQueuedFrames: Int
    public let admissionUdp: Socks5Admission?
    public let admissionTcp: Socks5Admission?
    /// Last memory probe result, nil before the first probe of this start.
    public let lastProbeKb: Int?
    public let udpCreated: Int
    public let tcpCreated: Int
    /// Silent sessions closed to make room for a new one, at
    /// `misc.max-session-count` or in `.hold`.
    public let udpEvicted: Int
    public let tcpEvicted: Int
    /// New sessions refused by `.closed` admission.
    public let udpRefused: Int
    public let tcpRefused: Int
    /// Same as the refused ones: only admission refuses now.
    public let udpRefusedByAdmission: Int
    public let tcpRefusedByAdmission: Int
    /// Sessions closed by `relieve`.
    public let udpRelieved: Int
    public let tcpRelieved: Int
    /// Datagrams dropped because a UDP queue was full or the buffer budget
    /// was used up.
    public let udpQueueDropped: Int
    /// Time the memory probe has kept `.hold` and `.closed`.
    public let probeHoldMs: Int
    public let probeClosedMs: Int
    /// Live sessions in the DNS pool and its size, 0 if the pool is off.
    public let dnsLive: Int
    public let dnsCap: Int
    public let dnsCreated: Int
    /// Pool sessions closed to make room for a new query.
    public let dnsEvicted: Int
    /// Queries that found the pool full of young unanswered sessions.
    public let dnsRefused: Int
    /// Part of `dnsRefused` that started as an ordinary UDP session.
    public let dnsOverflow: Int
    /// `misc.max-session-count`, 0 for none.
    public let maxSessionCount: Int
    /// Sessions kept by `misc.evict-protect-idle` the last time room was made.
    public let protectedLive: Int
    /// `misc.max-buffer-size` (0: unlimited) and the bytes charged to it.
    public let bufferLimit: Int
    public let bufferUsed: Int
    /// Sessions closed because they held buffers without progress while the
    /// budget was overcommitted.
    public let bufferReclaimed: Int

    init(_ s: HevSocks5TunnelSessionStats) {
        udpLive = Int(s.udp_live)
        tcpLive = Int(s.tcp_live)
        dying = Int(s.dying)
        udpQueuedFrames = Int(s.udp_queued_frames)
        admissionUdp = Socks5Admission(rawValue: s.admission_udp)
        admissionTcp = Socks5Admission(rawValue: s.admission_tcp)
        lastProbeKb = s.last_probe_kb < 0 ? nil : Int(s.last_probe_kb)
        udpCreated = Int(clamping: s.udp_created)
        tcpCreated = Int(clamping: s.tcp_created)
        udpEvicted = Int(clamping: s.udp_evicted)
        tcpEvicted = Int(clamping: s.tcp_evicted)
        udpRefused = Int(clamping: s.udp_refused)
        tcpRefused = Int(clamping: s.tcp_refused)
        udpRefusedByAdmission = Int(clamping: s.udp_refused_adm)
        tcpRefusedByAdmission = Int(clamping: s.tcp_refused_adm)
        udpRelieved = Int(clamping: s.udp_relieved)
        tcpRelieved = Int(clamping: s.tcp_relieved)
        udpQueueDropped = Int(clamping: s.udp_queue_dropped)
        probeHoldMs = Int(clamping: s.probe_hold_ms)
        probeClosedMs = Int(clamping: s.probe_closed_ms)
        dnsLive = Int(s.dns_live)
        dnsCap = Int(s.dns_cap)
        dnsCreated = Int(clamping: s.dns_created)
        dnsEvicted = Int(clamping: s.dns_evicted)
        dnsRefused = Int(clamping: s.dns_refused)
        dnsOverflow = Int(clamping: s.dns_overflow)
        maxSessionCount = Int(s.max_session_count)
        protectedLive = Int(s.protected_live)
        bufferLimit = Int(clamping: s.buffer_limit)
        bufferUsed = Int(clamping: s.buffer_used)
        bufferReclaimed = Int(clamping: s.buffer_reclaimed)
    }
}
