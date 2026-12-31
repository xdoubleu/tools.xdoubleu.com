import Foundation
import Testing
@testable import KoboGatewayCore

@Suite("KoboConf")
struct KoboConfTests {
    @Test func parseAndSerializeRoundTrip() {
        let raw = """
        [OneStoreServices]
        api_endpoint=https://storeapi.kobo.com
        other=one

        [FeatureSettings]
        ShowBookCover=true
        """
        let conf = KoboConf(parsing: raw)
        #expect(conf.apiEndpoint() == "https://storeapi.kobo.com")
        #expect(conf.featureSetting("ShowBookCover") == "true")
        #expect(conf.serialized() == raw)
    }

    @Test func configureSetsEndpointAndSleepCover() {
        var conf = KoboConf(parsing: "[OneStoreServices]\napi_endpoint=https://storeapi.kobo.com")
        let original = conf.configure(endpoint: "https://books.example/books/kobo/token")
        #expect(original == "https://storeapi.kobo.com")
        #expect(conf.apiEndpoint() == "https://books.example/books/kobo/token")
        #expect(conf.featureSetting("ShowBookCover") == "true")
        #expect(conf.featureSetting("FullscreenCoverStretch") == "true")
    }

    @Test func revertClearsSleepCover() {
        var conf = KoboConf(parsing: "[FeatureSettings]\nShowBookCover=true\nOther=x")
        let original = conf.revert(endpoint: defaultKoboEndpoint)
        #expect(original == "")
        #expect(conf.apiEndpoint() == defaultKoboEndpoint)
        #expect(conf.featureSetting("ShowBookCover") == "")
        #expect(conf.featureSetting("Other") == "x")
        conf.removeFeatureSetting("Other")
        #expect(conf.sections.first?.name == "OneStoreServices")
    }

    @Test func repeatedSectionsMerge() {
        let conf = KoboConf(parsing: "[A]\nx=1\n[A]\nx=2\ny=3")
        #expect(conf.sections.count == 1)
        #expect(conf.sections[0].keys.map(\.value) == ["2", "3"])
    }
}

@Suite("KoboDeviceStore")
struct KoboDeviceStoreTests {
    private func makeKobo(root: String, name: String = "KOBOeReader", serial: String = "N1234") throws -> String {
        let volume = (root as NSString).appendingPathComponent(name)
        let confDir = (volume as NSString).appendingPathComponent(".kobo/Kobo")
        try FileManager.default.createDirectory(atPath: confDir, withIntermediateDirectories: true)
        try "[OneStoreServices]\napi_endpoint=https://storeapi.kobo.com".write(
            toFile: (confDir as NSString).appendingPathComponent("Kobo eReader.conf"),
            atomically: true,
            encoding: .utf8
        )
        try "\(serial),3.0".write(
            toFile: (volume as NSString).appendingPathComponent(".kobo/version"),
            atomically: true,
            encoding: .utf8
        )
        return volume
    }

    @Test func findsAndConfiguresKobo() throws {
        let root = NSTemporaryDirectory() + "/kobo-test-\(UUID().uuidString)"
        defer { try? FileManager.default.removeItem(atPath: root) }
        try FileManager.default.createDirectory(atPath: root, withIntermediateDirectories: true)
        let volume = try makeKobo(root: root)
        let store = KoboDeviceStore(volumesRoot: root)
        let kobos = try store.findKobos()
        #expect(kobos.count == 1)
        #expect(kobos[0].serial == "N1234")
        #expect(kobos[0].volumePath == volume)
        #expect(kobos[0].currentEndpoint == defaultKoboEndpoint)

        let resolved = try store.resolveKobo(volumePath: nil)
        #expect(resolved.volumePath == volume)
        let original = try store.configure(kobo: resolved, endpoint: "https://books.example/books/kobo/key")
        #expect(original == defaultKoboEndpoint)
        #expect(try store.findKobos()[0].currentEndpoint == "https://books.example/books/kobo/key")

        #expect(throws: GatewayError.self) {
            try store.resolveKobo(volumePath: "/Volumes/other")
        }
    }

    @Test func multipleKobosNeedVolumePath() throws {
        let root = NSTemporaryDirectory() + "/kobo-test-\(UUID().uuidString)"
        defer { try? FileManager.default.removeItem(atPath: root) }
        try FileManager.default.createDirectory(atPath: root, withIntermediateDirectories: true)
        let one = try makeKobo(root: root, name: "One", serial: "A")
        _ = try makeKobo(root: root, name: "Two", serial: "B")
        let store = KoboDeviceStore(volumesRoot: root)
        do {
            _ = try store.resolveKobo(volumePath: nil)
            Issue.record("expected multiple volumes to conflict")
        } catch let error as GatewayError {
            #expect(error.status == 409)
        }
        #expect(try store.resolveKobo(volumePath: one).serial == "A")
        #expect(KoboDeviceStore(volumesRoot: "/missing").readSerial(volumePath: "/missing") == "")
    }
}

@Suite("GatewayServer")
struct GatewayServerTests {
    private func server(keyStore: UpdateKeyStoring = MemoryUpdateKeyStore()) -> (GatewayServer, String) {
        let root = NSTemporaryDirectory() + "/kobo-server-test-\(UUID().uuidString)"
        try? FileManager.default.createDirectory(atPath: root, withIntermediateDirectories: true)
        let config = GatewayConfig(
            port: 41132,
            volumesRoot: root,
            release: "testsha",
            allowedOrigins: defaultAllowedOrigins(release: "dev")
        )
        return (GatewayServer(config: config, keyStore: keyStore), root)
    }

    private func request(
        _ method: String,
        _ path: String,
        origin: String? = "https://books.xdoubleu.com",
        body: String = ""
    ) -> HTTPRequest {
        var headers = ["Host": "127.0.0.1:41132"]
        if let origin = origin { headers["Origin"] = origin }
        if method == "POST" { headers["Content-Type"] = "application/json" }
        return HTTPRequest(method: method, path: path, headers: headers, body: Data(body.utf8))
    }

    @Test func rejectsMissingAndUnknownOriginAndForeignHost() {
        let (server, root) = self.server()
        defer { try? FileManager.default.removeItem(atPath: root) }
        #expect(server.handle(request("GET", "/status", origin: nil)).status == 403)
        #expect(server.handle(request("GET", "/status", origin: "https://evil.example")).status == 403)
        let foreign = HTTPRequest(method: "GET", path: "/status", headers: [
            "Host": "rebind.evil.example:41132", "Origin": "https://books.xdoubleu.com",
        ])
        #expect(server.handle(foreign).status == 403)
    }

    @Test func allowsLocalhostHostAndPreflight() {
        let (server, root) = self.server()
        defer { try? FileManager.default.removeItem(atPath: root) }
        let local = HTTPRequest(method: "GET", path: "/status", headers: [
            "Host": "localhost:41132", "Origin": "http://localhost:3000",
        ])
        let ok = server.handle(local)
        #expect(ok.status == 200)
        #expect(ok.headers["Access-Control-Allow-Origin"] == "http://localhost:3000")

        let preflight = HTTPRequest(method: "OPTIONS", path: "/configure", headers: [
            "Host": "127.0.0.1:41132",
            "Origin": "https://books.xdoubleu.com",
            "Access-Control-Request-Private-Network": "true",
        ])
        let options = server.handle(preflight)
        #expect(options.status == 204)
        #expect(options.headers["Access-Control-Allow-Methods"] == "GET, POST, DELETE")
        #expect(options.headers["Access-Control-Allow-Private-Network"] == "true")
    }

    @Test func requiresJSONForPost() {
        let (server, root) = self.server()
        defer { try? FileManager.default.removeItem(atPath: root) }
        let req = HTTPRequest(method: "POST", path: "/configure", headers: [
            "Host": "127.0.0.1:41132",
            "Origin": "https://books.xdoubleu.com",
            "Content-Type": "text/plain",
        ], body: Data("{}".utf8))
        #expect(server.handle(req).status == 400)
    }

    @Test func statusAndConfigureAndRevert() throws {
        let root = NSTemporaryDirectory() + "/kobo-server-test-\(UUID().uuidString)"
        defer { try? FileManager.default.removeItem(atPath: root) }
        let volume = (root as NSString).appendingPathComponent("KOBO")
        let confDir = (volume as NSString).appendingPathComponent(".kobo/Kobo")
        try FileManager.default.createDirectory(atPath: confDir, withIntermediateDirectories: true)
        try "[OneStoreServices]\napi_endpoint=https://storeapi.kobo.com".write(
            toFile: (confDir as NSString).appendingPathComponent("Kobo eReader.conf"),
            atomically: true, encoding: .utf8
        )
        try "N1234,3.0".write(
            toFile: (volume as NSString).appendingPathComponent(".kobo/version"),
            atomically: true, encoding: .utf8
        )
        let keyStore = MemoryUpdateKeyStore(token: "secret")
        let server = GatewayServer(
            config: GatewayConfig(port: 41132, volumesRoot: root, release: "testsha",
                                  allowedOrigins: defaultAllowedOrigins(release: "testsha")),
            keyStore: keyStore
        )

        let status = server.handle(request("GET", "/status", origin: "https://books.xdoubleu.com"))
        #expect(status.status == 200)
        let decoded = try JSONDecoder().decode(StatusResponse.self, from: status.body)
        #expect(decoded.version == gatewayVersion)
        #expect(decoded.release == "testsha")
        #expect(decoded.kobos.count == 1)
        #expect(decoded.updateKey)

        let configure = server.handle(request(
            "POST", "/configure", origin: "https://books.xdoubleu.com",
            body: "{\"syncUrl\":\"https://books.example/books/kobo/key\"}"
        ))
        #expect(configure.status == 200)
        let configured = try JSONDecoder().decode(ConfigureResponse.self, from: configure.body)
        #expect(configured.serial == "N1234")
        #expect(configured.originalEndpoint == defaultKoboEndpoint)

        let revert = server.handle(request(
            "POST", "/revert", origin: "https://books.xdoubleu.com",
            body: "{\"targetEndpoint\":\"https://storeapi.kobo.com\"}"
        ))
        #expect(revert.status == 200)
        #expect(try JSONDecoder().decode(RevertResponse.self, from: revert.body).serial == "N1234")

        #expect(server.handle(request(
            "POST", "/configure", origin: "https://books.xdoubleu.com",
            body: "{\"syncUrl\":\"not-a-url\"}"
        )).status == 400)
        #expect(server.handle(request(
            "POST", "/configure", origin: "https://books.xdoubleu.com", body: "{"
        )).status == 400)
        #expect(server.handle(request(
            "POST", "/revert", origin: "https://books.xdoubleu.com",
            body: "{\"targetEndpoint\":\"nope\"}"
        )).status == 400)
        #expect(server.handle(request("POST", "/update", origin: "https://books.xdoubleu.com")).status == 410)
        #expect(server.handle(request("GET", "/nope", origin: "https://books.xdoubleu.com")).status == 404)
    }

    @Test func keySaveAndClear() throws {
        let keyStore = MemoryUpdateKeyStore()
        let (server, root) = self.server(keyStore: keyStore)
        defer { try? FileManager.default.removeItem(atPath: root) }
        var changes: [Bool] = []
        server.onKeyChanged = { changes.append($0) }

        #expect(server.handle(request("POST", "/key", body: "{}")).status == 400)
        let saved = server.handle(request("POST", "/key", body: "{\"token\":\"key-123\"}"))
        #expect(saved.status == 200)
        #expect(try JSONDecoder().decode(KeyResponse.self, from: saved.body).updateKey == true)
        #expect(keyStore.readKey() == "key-123")

        let cleared = server.handle(request("DELETE", "/key"))
        #expect(cleared.status == 200)
        #expect(try JSONDecoder().decode(KeyResponse.self, from: cleared.body).updateKey == false)
        #expect(keyStore.readKey() == nil)
        #expect(changes == [true, false])
    }

    @Test func requestParserAndSerializer() {
        let raw = Data("POST /key HTTP/1.1\r\nHost: 127.0.0.1:41132\r\nContent-Length: 2\r\n\r\n{}".utf8)
        let parsed = parseRequest(raw)
        #expect(parsed?.method == "POST")
        #expect(parsed?.path == "/key")
        #expect(parsed?.header("content-length") == "2")
        #expect(parsed?.body == Data("{}".utf8))
        #expect(parseRequest(Data("garbage".utf8)) == nil)
        #expect(parseRequest(Data("GET /status?x=1 HTTP/1.1\r\nHost: x\r\n\r\n".utf8)) != nil)

        let out = String(data: serialize(HTTPResponse(status: 204, headers: ["A": "b"])), encoding: .utf8)
        #expect(out?.hasPrefix("HTTP/1.1 204 No Content\r\n") ?? false)
        #expect(out?.contains("Content-Length: 0") ?? false)
        #expect(String(data: serialize(HTTPResponse(status: 403)), encoding: .utf8)?.contains("Forbidden") ?? false)
    }
}

@Suite("Release")
struct ReleaseTests {
    @Test func shortReleaseAndURLs() {
        #expect(shortRelease("dev") == "dev")
        #expect(shortRelease("1234567890") == "1234567")
        #expect(isAbsoluteHTTPURL("https://books.example/books/kobo/key"))
        #expect(!isAbsoluteHTTPURL("ftp://example"))
        #expect(!isAbsoluteHTTPURL("nope"))
        #expect(defaultAllowedOrigins(release: "dev").count == 3)
        #expect(defaultAllowedOrigins(release: "abc").count == 2)
    }
}
