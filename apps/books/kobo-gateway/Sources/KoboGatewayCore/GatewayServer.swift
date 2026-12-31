import Foundation

public struct HTTPRequest {
    public let method: String
    public let path: String
    public let headers: [String: String]
    public let body: Data

    public init(method: String, path: String, headers: [String: String] = [:], body: Data = Data()) {
        self.method = method
        self.path = path
        var lowered: [String: String] = [:]
        for (key, value) in headers {
            lowered[key.lowercased()] = value
        }
        self.headers = lowered
        self.body = body
    }

    public func header(_ name: String) -> String? {
        headers[name.lowercased()]
    }
}

public struct HTTPResponse {
    public var status: Int
    public var headers: [String: String]
    public var body: Data

    public init(status: Int, headers: [String: String] = [:], body: Data = Data()) {
        self.status = status
        self.headers = headers
        self.body = body
    }
}

public final class GatewayServer {
    public let config: GatewayConfig
    private let devices: KoboDeviceStore
    private let keyStore: UpdateKeyStoring
    private let encoder = JSONEncoder()
    private let decoder = JSONDecoder()
    public var onKeyChanged: ((Bool) -> Void)?

    public init(
        config: GatewayConfig,
        keyStore: UpdateKeyStoring,
        onKeyChanged: ((Bool) -> Void)? = nil
    ) {
        self.config = config
        self.devices = KoboDeviceStore(volumesRoot: config.volumesRoot)
        self.keyStore = keyStore
        self.onKeyChanged = onKeyChanged
    }

    public func handle(_ request: HTTPRequest) -> HTTPResponse {
        guard hostAllowed(request.header("host")) else {
            return errorResponse(403, "forbidden host")
        }
        guard let origin = matchedOrigin(request.header("origin")) else {
            return errorResponse(403, "origin not allowed")
        }

        if request.method == "OPTIONS" {
            var headers = corsHeaders(origin)
            headers["Access-Control-Allow-Methods"] = "GET, POST, DELETE"
            headers["Access-Control-Allow-Headers"] = "Content-Type"
            headers["Access-Control-Max-Age"] = "600"
            if request.header("access-control-request-private-network") == "true" {
                headers["Access-Control-Allow-Private-Network"] = "true"
            }
            return HTTPResponse(status: 204, headers: headers)
        }

        if request.method == "POST",
           !(request.header("content-type")?.hasPrefix("application/json") ?? false) {
            return withCORS(errorResponse(400, "Content-Type must be application/json"), origin)
        }

        let response = route(request)
        return withCORS(response, origin)
    }

    private func route(_ request: HTTPRequest) -> HTTPResponse {
        switch (request.method, request.path) {
        case ("GET", "/status"):
            return status()
        case ("POST", "/configure"):
            return configure(request)
        case ("POST", "/revert"):
            return revert(request)
        case ("POST", "/key"):
            return saveKey(request)
        case ("DELETE", "/key"):
            return clearKey()
        case ("POST", "/update"):
            return errorResponse(410, "updates come from Sparkle")
        default:
            return errorResponse(404, "not found")
        }
    }

    private func status() -> HTTPResponse {
        do {
            let kobos = try devices.findKobos()
            let response = StatusResponse(
                version: gatewayVersion,
                release: config.release,
                kobos: kobos,
                updateKey: keyStore.hasKey()
            )
            return jsonResponse(200, response)
        } catch let error as GatewayError {
            return errorResponse(error.status, error.message)
        } catch {
            return errorResponse(500, error.localizedDescription)
        }
    }

    private func configure(_ request: HTTPRequest) -> HTTPResponse {
        guard let body = try? decoder.decode(ConfigureRequest.self, from: request.body) else {
            return errorResponse(400, "invalid JSON body")
        }
        guard isAbsoluteHTTPURL(body.syncUrl) else {
            return errorResponse(400, "syncUrl must be an absolute http(s) URL")
        }
        do {
            let kobo = try devices.resolveKobo(volumePath: body.volumePath)
            let original = try devices.configure(kobo: kobo, endpoint: body.syncUrl)
            return jsonResponse(200, ConfigureResponse(serial: kobo.serial, originalEndpoint: original))
        } catch let error as GatewayError {
            return errorResponse(error.status, error.message)
        } catch {
            return errorResponse(500, error.localizedDescription)
        }
    }

    private func revert(_ request: HTTPRequest) -> HTTPResponse {
        guard let body = try? decoder.decode(RevertRequest.self, from: request.body) else {
            return errorResponse(400, "invalid JSON body")
        }
        guard isAbsoluteHTTPURL(body.targetEndpoint) else {
            return errorResponse(400, "targetEndpoint must be an absolute http(s) URL")
        }
        do {
            let kobo = try devices.resolveKobo(volumePath: body.volumePath)
            _ = try devices.revert(kobo: kobo, endpoint: body.targetEndpoint)
            return jsonResponse(200, RevertResponse(serial: kobo.serial))
        } catch let error as GatewayError {
            return errorResponse(error.status, error.message)
        } catch {
            return errorResponse(500, error.localizedDescription)
        }
    }

    private func saveKey(_ request: HTTPRequest) -> HTTPResponse {
        guard let body = try? decoder.decode(KeyRequest.self, from: request.body),
              !body.token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return errorResponse(400, "token is required")
        }
        do {
            try keyStore.saveKey(body.token.trimmingCharacters(in: .whitespacesAndNewlines))
            onKeyChanged?(true)
            return jsonResponse(200, KeyResponse(updateKey: true))
        } catch {
            return errorResponse(500, "could not save the update key")
        }
    }

    private func clearKey() -> HTTPResponse {
        do {
            try keyStore.clearKey()
            onKeyChanged?(false)
            return jsonResponse(200, KeyResponse(updateKey: false))
        } catch {
            return errorResponse(500, "could not clear the update key")
        }
    }

    private func hostAllowed(_ host: String?) -> Bool {
        guard let host = host?.lowercased() else { return false }
        return host == "127.0.0.1:\(config.port)" || host == "localhost:\(config.port)"
    }

    private func matchedOrigin(_ origin: String?) -> String? {
        guard let origin = origin else { return nil }
        return config.allowedOrigins.first { $0 == origin }
    }

    private func corsHeaders(_ origin: String) -> [String: String] {
        [
            "Access-Control-Allow-Origin": origin,
            "Vary": "Origin",
            "Cache-Control": "no-store",
        ]
    }

    private func withCORS(_ response: HTTPResponse, _ origin: String) -> HTTPResponse {
        var copy = response
        for (key, value) in corsHeaders(origin) {
            copy.headers[key] = value
        }
        return copy
    }

    private func jsonResponse<T: Encodable>(_ status: Int, _ value: T) -> HTTPResponse {
        let data = (try? encoder.encode(value)) ?? Data()
        return HTTPResponse(
            status: status,
            headers: ["Content-Type": "application/json"],
            body: data
        )
    }

    private func errorResponse(_ status: Int, _ message: String) -> HTTPResponse {
        jsonResponse(status, ErrorResponse(error: message))
    }
}

public struct GatewayConfig {
    public let port: Int
    public let volumesRoot: String
    public let release: String
    public let allowedOrigins: [String]

    public init(port: Int, volumesRoot: String, release: String, allowedOrigins: [String]) {
        self.port = port
        self.volumesRoot = volumesRoot
        self.release = release
        self.allowedOrigins = allowedOrigins
    }
}
