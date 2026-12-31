// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "KoboGateway",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "kobo-gateway", targets: ["KoboGateway"]),
        .library(name: "KoboGatewayCore", targets: ["KoboGatewayCore"]),
    ],
    targets: [
        .binaryTarget(
            name: "Sparkle",
            path: "Vendor/Sparkle.xcframework"
        ),
        .target(
            name: "KoboGatewayCore",
            linkerSettings: [
                .linkedFramework("Network"),
                .linkedFramework("Security"),
            ]
        ),
        .executableTarget(
            name: "KoboGateway",
            dependencies: [
                "KoboGatewayCore",
                "Sparkle",
            ],
            linkerSettings: [
                .linkedFramework("AppKit"),
                .linkedFramework("ServiceManagement"),
                .linkedFramework("UserNotifications"),
            ]
        ),
        .testTarget(
            name: "KoboGatewayCoreTests",
            dependencies: ["KoboGatewayCore"]
        ),
    ]
)
