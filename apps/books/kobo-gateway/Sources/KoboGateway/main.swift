import AppKit
import Foundation
import KoboGatewayCore

func parseArguments() -> GatewayConfig {
    var port = defaultPort
    var volumesRoot = defaultVolumesRoot
    var extraOrigins: [String] = []
    let args = CommandLine.arguments
    var index = 1
    while index < args.count {
        switch args[index] {
        case "--port" where index + 1 < args.count:
            port = Int(args[index + 1]) ?? port
            index += 2
        case "--volumes-root" where index + 1 < args.count:
            volumesRoot = args[index + 1]
            index += 2
        case "--allow-origin" where index + 1 < args.count:
            extraOrigins.append(args[index + 1])
            index += 2
        default:
            index += 1
        }
    }
    let release = bundleRelease()
    let origins = defaultAllowedOrigins(release: release) + extraOrigins
    return GatewayConfig(port: port, volumesRoot: volumesRoot, release: release, allowedOrigins: origins)
}

let application = NSApplication.shared
let delegate = AppDelegate(config: parseArguments())
application.delegate = delegate
application.run()
