import Foundation
import Network
import Security

public final class HTTPServer {
    private let server: GatewayServer
    private let identity: SecIdentity
    private let queue = DispatchQueue(label: "com.xdoubleu.tools.kobo-gateway.http")
    private var listener: NWListener?

    public init(server: GatewayServer, identity: SecIdentity) {
        self.server = server
        self.identity = identity
    }

    public func start() throws {
        guard let secIdentity = sec_identity_create(identity) else {
            throw TLSError.identityMissing
        }
        let tlsOptions = NWProtocolTLS.Options()
        sec_protocol_options_set_local_identity(tlsOptions.securityProtocolOptions, secIdentity)
        sec_protocol_options_set_min_tls_protocol_version(tlsOptions.securityProtocolOptions, .TLSv12)
        let parameters = NWParameters(tls: tlsOptions)
        parameters.allowLocalEndpointReuse = true
        guard let port = NWEndpoint.Port(rawValue: UInt16(server.config.port)) else {
            throw GatewayError.badRequest("invalid port")
        }
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: port)
        let listener = try NWListener(using: parameters)
        self.listener = listener
        listener.newConnectionHandler = { [weak self] connection in
            self?.accept(connection)
        }
        listener.start(queue: queue)
    }

    public func stop() {
        listener?.cancel()
        listener = nil
    }

    private func accept(_ connection: NWConnection) {
        connection.start(queue: queue)
        receive(connection, buffer: Data())
    }

    private func receive(_ connection: NWConnection, buffer: Data) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 64 * 1024) {
            [weak self] data, _, isComplete, error in
            guard let self = self else { return }
            var current = buffer
            if let data = data {
                current.append(data)
            }
            if error != nil {
                connection.cancel()
                return
            }
            if let request = parseRequest(current) {
                let response = self.server.handle(request)
                self.send(response, over: connection)
                return
            }
            if isComplete {
                connection.cancel()
                return
            }
            self.receive(connection, buffer: current)
        }
    }

    private func send(_ response: HTTPResponse, over connection: NWConnection) {
        let data = serialize(response)
        connection.send(content: data, completion: .contentProcessed { _ in
            connection.cancel()
        })
    }
}

private let maxBodyBytes = 1 * 1024 * 1024
private let maxHeaderBytes = 64 * 1024

public func parseRequest(_ data: Data) -> HTTPRequest? {
    guard data.count <= maxHeaderBytes + maxBodyBytes + 4 else { return nil }
    let separator = Data("\r\n\r\n".utf8)
    guard let range = data.range(of: separator) else { return nil }
    guard let headerText = String(data: data[..<range.lowerBound], encoding: .utf8) else {
        return nil
    }
    let lines = headerText.components(separatedBy: "\r\n")
    guard let requestLine = lines.first else { return nil }
    let parts = requestLine.split(separator: " ")
    guard parts.count >= 2 else { return nil }
    let method = String(parts[0]).uppercased()
    let target = String(parts[1])
    let path = target.split(separator: "?", maxSplits: 1).first.map(String.init) ?? target
    var headers: [String: String] = [:]
    for line in lines.dropFirst() {
        guard let colon = line.firstIndex(of: ":") else { continue }
        let name = String(line[..<colon]).trimmingCharacters(in: .whitespaces).lowercased()
        let value = String(line[line.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
        headers[name] = value
    }
    let bodyStart = range.upperBound
    let contentLength = Int(headers["content-length"] ?? "0") ?? 0
    guard contentLength >= 0, contentLength <= maxBodyBytes else { return nil }
    let available = data.count - bodyStart
    guard available >= contentLength else { return nil }
    let body = data.subdata(in: bodyStart..<(bodyStart + contentLength))
    return HTTPRequest(method: method, path: path, headers: headers, body: body)
}

public func serialize(_ response: HTTPResponse) -> Data {
    let reason: String
    switch response.status {
    case 200: reason = "OK"
    case 204: reason = "No Content"
    case 400: reason = "Bad Request"
    case 403: reason = "Forbidden"
    case 404: reason = "Not Found"
    case 409: reason = "Conflict"
    case 410: reason = "Gone"
    default: reason = "Internal Server Error"
    }
    var headers = response.headers
    headers["Content-Length"] = String(response.body.count)
    headers["Connection"] = "close"
    var head = "HTTP/1.1 \(response.status) \(reason)\r\n"
    for (name, value) in headers {
        head += "\(name): \(value)\r\n"
    }
    head += "\r\n"
    var data = Data(head.utf8)
    data.append(response.body)
    return data
}
