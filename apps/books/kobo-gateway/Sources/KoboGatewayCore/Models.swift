import Foundation

public let gatewayVersion = 3
public let defaultPort = 41132
public let defaultVolumesRoot = "/Volumes"
public let booksWebOrigin = "https://books.xdoubleu.com"
public let legacyWebOrigin = "https://tools.xdoubleu.com"
public let devWebOrigin = "http://localhost:3000"

public func defaultAllowedOrigins(release: String) -> [String] {
    if release == "dev" {
        return [legacyWebOrigin, booksWebOrigin, devWebOrigin]
    }
    return [legacyWebOrigin, booksWebOrigin]
}

public struct Kobo: Codable, Equatable {
    public let volumePath: String
    public let serial: String
    public let currentEndpoint: String

    public init(volumePath: String, serial: String, currentEndpoint: String) {
        self.volumePath = volumePath
        self.serial = serial
        self.currentEndpoint = currentEndpoint
    }
}

public struct StatusResponse: Codable, Equatable {
    public let version: Int
    public let release: String
    public let kobos: [Kobo]
    public let updateKey: Bool

    public init(version: Int, release: String, kobos: [Kobo], updateKey: Bool) {
        self.version = version
        self.release = release
        self.kobos = kobos
        self.updateKey = updateKey
    }
}

public struct ConfigureRequest: Codable {
    public let syncUrl: String
    public let volumePath: String?
}

public struct ConfigureResponse: Codable {
    public let serial: String
    public let originalEndpoint: String
}

public struct RevertRequest: Codable {
    public let targetEndpoint: String
    public let volumePath: String?
}

public struct RevertResponse: Codable {
    public let serial: String
}

public struct KeyRequest: Codable {
    public let token: String
}

public struct KeyResponse: Codable {
    public let updateKey: Bool
}

public struct ErrorResponse: Codable {
    public let error: String
}

public func isAbsoluteHTTPURL(_ raw: String) -> Bool {
    guard let url = URL(string: raw), let scheme = url.scheme?.lowercased() else {
        return false
    }
    return (scheme == "http" || scheme == "https") && url.host != nil && !(url.host ?? "").isEmpty
}

public func shortRelease(_ release: String) -> String {
    guard release.count > 7 else { return release }
    return String(release.prefix(7))
}
