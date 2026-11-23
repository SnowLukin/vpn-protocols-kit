import Foundation
import VpnFoundation.VpnFoundationCore

// TEST BUILD: memory composition of the Go side for device runs; not committed.
public enum XrayRuntimeStats {
    public static func json() -> String? {
        guard let response = LibXrayRuntimeStats() else { return nil }
        defer { free(response) }
        return String(cString: response)
    }
}
