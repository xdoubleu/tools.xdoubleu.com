import Foundation
import Security

public enum TLSError: Error, LocalizedError {
    case opensslFailed(String)
    case identityMissing
    case trustFailed(String)

    public var errorDescription: String? {
        switch self {
        case .opensslFailed(let message):
            return "openssl failed: \(message)"
        case .identityMissing:
            return "could not load the loopback TLS identity"
        case .trustFailed(let message):
            return "could not trust the loopback certificate: \(message)"
        }
    }
}

public struct TLSIdentity {
    public let identity: SecIdentity
    public let certPath: String
    public let directory: String
}

public func defaultCertDirectory() -> String {
    let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
        ?? URL(fileURLWithPath: NSHomeDirectory()).appendingPathComponent("Library/Application Support")
    return base.appendingPathComponent("kobo-gateway").path
}

public func ensureCertIdentity(directory: String) throws -> TLSIdentity {
    let certPath = (directory as NSString).appendingPathComponent("cert.pem")
    let keyPath = (directory as NSString).appendingPathComponent("key.pem")
    let fm = FileManager.default

    if !(fm.fileExists(atPath: certPath) && fm.fileExists(atPath: keyPath)) {
        try? fm.removeItem(atPath: (directory as NSString).appendingPathComponent(".trusted"))
        try fm.createDirectory(atPath: directory, withIntermediateDirectories: true,
                               attributes: [.posixPermissions: 0o700])
        try generateCert(certPath: certPath, keyPath: keyPath)
    }

    let identity = try importIdentity(certPath: certPath, keyPath: keyPath)
    return TLSIdentity(identity: identity, certPath: certPath, directory: directory)
}

public func ensureTrusted(_ tls: TLSIdentity) throws {
    let marker = (tls.directory as NSString).appendingPathComponent(".trusted")
    if FileManager.default.fileExists(atPath: marker) {
        return
    }
    let result = try runProcess(
        "/usr/bin/security",
        ["add-trusted-cert", "-r", "trustRoot", "-p", "ssl", tls.certPath]
    )
    guard result.status == 0 else {
        throw TLSError.trustFailed(result.output)
    }
    try Data("trusted\n".utf8).write(to: URL(fileURLWithPath: marker))
    try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: marker)
}

private func generateCert(certPath: String, keyPath: String) throws {
    let dir = (certPath as NSString).deletingLastPathComponent
    let configPath = (dir as NSString).appendingPathComponent("openssl.cnf")
    let config = """
    [req]
    distinguished_name = dn
    x509_extensions = v3
    prompt = no
    [dn]
    O = kobo-gateway (self-signed, local only)
    [v3]
    basicConstraints = critical, CA:TRUE
    keyUsage = critical, digitalSignature, keyCertSign
    extendedKeyUsage = serverAuth
    subjectAltName = DNS:localhost, IP:127.0.0.1
    nameConstraints = critical, permitted;DNS:localhost, permitted;IP:127.0.0.1/255.255.255.255
    """
    try Data(config.utf8).write(to: URL(fileURLWithPath: configPath))
    defer { try? FileManager.default.removeItem(atPath: configPath) }
    let result = try runProcess(
        "/usr/bin/openssl",
        [
            "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
            "-nodes", "-keyout", keyPath, "-out", certPath, "-days", "3650",
            "-config", configPath,
        ]
    )
    guard result.status == 0 else {
        throw TLSError.opensslFailed(result.output)
    }
    try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: certPath)
    try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: keyPath)
}

private func importIdentity(certPath: String, keyPath: String) throws -> SecIdentity {
    let dir = (certPath as NSString).deletingLastPathComponent
    let p12Path = (dir as NSString).appendingPathComponent("identity.p12")
    defer { try? FileManager.default.removeItem(atPath: p12Path) }
    let export = try runProcess(
        "/usr/bin/openssl",
        [
            "pkcs12", "-export", "-out", p12Path,
            "-inkey", keyPath, "-in", certPath, "-passout", "pass:",
        ]
    )
    guard export.status == 0 else {
        throw TLSError.opensslFailed(export.output)
    }
    guard let data = try? Data(contentsOf: URL(fileURLWithPath: p12Path)) else {
        throw TLSError.identityMissing
    }
    var items: CFArray?
    let options = [kSecImportExportPassphrase as String: ""] as CFDictionary
    let status = SecPKCS12Import(data as CFData, options, &items)
    guard status == errSecSuccess,
          let array = items as? [[String: Any]],
          let first = array.first,
          let identity = first[kSecImportItemIdentity as String] else {
        throw TLSError.identityMissing
    }
    return identity as! SecIdentity
}

public struct ProcessResult {
    public let status: Int32
    public let output: String
}

public func runProcess(_ path: String, _ arguments: [String]) throws -> ProcessResult {
    let process = Process()
    process.executableURL = URL(fileURLWithPath: path)
    process.arguments = arguments
    let pipe = Pipe()
    process.standardOutput = pipe
    process.standardError = pipe
    try process.run()
    process.waitUntilExit()
    let data = pipe.fileHandleForReading.readDataToEndOfFile()
    return ProcessResult(
        status: process.terminationStatus,
        output: String(data: data, encoding: .utf8) ?? ""
    )
}
