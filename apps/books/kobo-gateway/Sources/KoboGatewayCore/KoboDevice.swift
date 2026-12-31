import Foundation

public struct KoboDeviceStore {
    public let volumesRoot: String

    public init(volumesRoot: String) {
        self.volumesRoot = volumesRoot
    }

    public func findKobos() throws -> [Kobo] {
        let entries: [String]
        do {
            entries = try FileManager.default.contentsOfDirectory(atPath: volumesRoot)
        } catch {
            throw GatewayError.internalError("could not read volumes root: \(error.localizedDescription)")
        }
        var found: [Kobo] = []
        for name in entries.sorted() {
            let volumePath = (volumesRoot as NSString).appendingPathComponent(name)
            guard let conf = try? readConf(volumePath: volumePath) else { continue }
            found.append(Kobo(
                volumePath: volumePath,
                serial: readSerial(volumePath: volumePath),
                currentEndpoint: conf.apiEndpoint()
            ))
        }
        return found
    }

    public func readSerial(volumePath: String) -> String {
        let path = (volumePath as NSString).appendingPathComponent(".kobo/version")
        guard let raw = try? String(contentsOfFile: path, encoding: .utf8) else { return "" }
        let first = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            .split(separator: ",", maxSplits: 1, omittingEmptySubsequences: false).first ?? ""
        return first.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public func readConf(volumePath: String) throws -> KoboConf {
        let path = confPath(volumePath)
        guard let raw = try? String(contentsOfFile: path, encoding: .utf8) else {
            throw GatewayError.internalError("could not read Kobo eReader.conf")
        }
        return KoboConf(parsing: raw)
    }

    public func writeConf(volumePath: String, conf: KoboConf) throws {
        let path = confPath(volumePath)
        let attrs: [FileAttributeKey: Any]
        do {
            attrs = try FileManager.default.attributesOfItem(atPath: path)
        } catch {
            throw GatewayError.internalError("could not stat Kobo eReader.conf: \(error.localizedDescription)")
        }
        let permissions = (attrs[.posixPermissions] as? NSNumber)?.intValue ?? 0o644
        let tmpPath = path + ".tmp"
        do {
            try Data(conf.serialized().utf8).write(to: URL(fileURLWithPath: tmpPath))
            try FileManager.default.setAttributes([.posixPermissions: permissions], ofItemAtPath: tmpPath)
            _ = try FileManager.default.replaceItemAt(
                URL(fileURLWithPath: path),
                withItemAt: URL(fileURLWithPath: tmpPath)
            )
        } catch {
            try? FileManager.default.removeItem(atPath: tmpPath)
            throw GatewayError.internalError("could not replace Kobo eReader.conf: \(error.localizedDescription)")
        }
    }

    public func configure(kobo: Kobo, endpoint: String) throws -> String {
        var conf = try readConf(volumePath: kobo.volumePath)
        let original = conf.configure(endpoint: endpoint)
        try writeConf(volumePath: kobo.volumePath, conf: conf)
        return original
    }

    public func revert(kobo: Kobo, endpoint: String) throws -> String {
        var conf = try readConf(volumePath: kobo.volumePath)
        let original = conf.revert(endpoint: endpoint)
        try writeConf(volumePath: kobo.volumePath, conf: conf)
        return original
    }

    public func resolveKobo(volumePath: String?) throws -> Kobo {
        let kobos = try findKobos()
        if let wanted = volumePath, !wanted.isEmpty {
            guard let match = kobos.first(where: { $0.volumePath == wanted }) else {
                throw GatewayError.notFound("no Kobo found at that volume path")
            }
            return match
        }
        switch kobos.count {
        case 0:
            throw GatewayError.notFound("no Kobo volume found")
        case 1:
            return kobos[0]
        default:
            throw GatewayError.conflict("multiple Kobo volumes found, pass volumePath")
        }
    }

    private func confPath(_ volumePath: String) -> String {
        (volumePath as NSString).appendingPathComponent(".kobo/Kobo/Kobo eReader.conf")
    }
}

public enum GatewayError: Error, Equatable {
    case badRequest(String)
    case notFound(String)
    case conflict(String)
    case internalError(String)
    case gone(String)

    public var status: Int {
        switch self {
        case .badRequest: return 400
        case .notFound: return 404
        case .conflict: return 409
        case .internalError: return 500
        case .gone: return 410
        }
    }

    public var message: String {
        switch self {
        case .badRequest(let message),
             .notFound(let message),
             .conflict(let message),
             .internalError(let message),
             .gone(let message):
            return message
        }
    }
}
