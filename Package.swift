// swift-tools-version: 5.5
// The swift-tools-version declares the minimum version of Swift required to build this package.

import PackageDescription

let package = Package(
    name: "VpnProtocolsKit",
    platforms: [
        .macOS(.v12),
        .iOS(.v15),
    ],
    products: [
        .library(name: "XrayKit", targets: ["XrayKit"]),
        .library(name: "WireGuardKit", targets: ["WireGuardKit"]),
        .library(name: "Tun2SocksKit", targets: ["Tun2SocksKit"]),
    ],
    dependencies: [],
    targets: [
        .target(
            name: "XrayKit",
            dependencies: ["VpnFoundation"],
            linkerSettings: [.linkedLibrary("resolv")]
        ),
        .target(
            name: "WireGuardKit",
            dependencies: ["VpnFoundation", "WireGuardKitC"]
        ),
        .target(
            name: "WireGuardKitC",
            dependencies: [],
            publicHeadersPath: "."
        ),
        .target(
            name: "Tun2SocksKit",
            dependencies: ["VpnFoundation", "WireGuardKitC"]
        ),
        .testTarget(
            name: "Tun2SocksKitTests",
            dependencies: ["Tun2SocksKit"]
        ),
        .testTarget(
            name: "XrayKitTests",
            dependencies: ["XrayKit"]
        ),
        // Remote usage
        // .binaryTarget(
        //    name: "VpnFoundation",
        //    url: "https://github.com/SnowLukin/vpn-protocols-kit/releases/download/2.3.0-beta.6/VpnFoundation.xcframework.zip",
        //    checksum: "e31e7ecab08c6497b73fc6802166034611325e31cb7c3094a308567ee2ac9166"
        // )

        // Local usage
        .binaryTarget(
            name: "VpnFoundation",
            path: "Tools/xcframework_generation/.build/VpnFoundation.xcframework"
        ),
    ]
)
