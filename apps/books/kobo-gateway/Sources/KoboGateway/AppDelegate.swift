import AppKit
import Foundation
import KoboGatewayCore

final class AppDelegate: NSObject, NSApplicationDelegate {
    private let config: GatewayConfig
    private let keyStore: UpdateKeyStoring
    private let notifier = Notifier()
    private var server: GatewayServer?
    private var httpServer: HTTPServer?
    private var updater: SparkleUpdater?
    private var menuBar: MenuBarController?
    private var watcherTimer: DispatchSourceTimer?
    private var currentKobo: Kobo?
    private var firstLaunch = false

    init(config: GatewayConfig) {
        self.config = config
        self.keyStore = KeychainUpdateKeyStore()
        super.init()
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)

        let server = GatewayServer(config: config, keyStore: keyStore) { [weak self] _ in
            self?.updater?.refresh()
            DispatchQueue.main.async {
                self?.menuBar?.refreshUpdateState()
            }
        }
        self.server = server

        let updater = SparkleUpdater(keyStore: keyStore)
        self.updater = updater

        let actions = MenuActions(
            checkForUpdates: { [weak updater] in updater?.checkForUpdates() },
            forgetUpdateKey: { [weak self] in self?.forgetUpdateKey() },
            toggleLoginItem: { [weak self] in self?.toggleLoginItem() },
            hasUpdateKey: { [weak self] in self?.keyStore.hasKey() ?? false }
        )
        menuBar = MenuBarController(actions: actions, release: config.release)

        let certDir = defaultCertDirectory()
        firstLaunch = !FileManager.default.fileExists(
            atPath: (certDir as NSString).appendingPathComponent(".trusted")
        )
        do {
            let tls = try ensureCertIdentity(directory: certDir)
            do {
                try ensureTrusted(tls)
            } catch {
                showAlert(
                    "Kobo Gateway couldn’t trust its certificate",
                    "Open Keychain Access and trust \(tls.certPath), or Safari can’t reach the helper. \(error.localizedDescription)"
                )
            }
            let httpServer = HTTPServer(server: server, identity: tls.identity)
            try httpServer.start()
            self.httpServer = httpServer
        } catch {
            showAlert("Kobo Gateway couldn’t start", error.localizedDescription)
        }

        notifier.requestAuth()
        if firstLaunch {
            notifier.post(
                "Kobo Gateway",
                "Look for the Kobo icon in the menu bar. Enable Notifications in System Settings to see connect and update alerts."
            )
        }

        try? FileManager.default.createDirectory(
            atPath: certDir,
            withIntermediateDirectories: true,
            attributes: [.posixPermissions: 0o700]
        )
        if !FileManager.default.fileExists(atPath: (certDir as NSString).appendingPathComponent(".login-item-initialized")) {
            _ = LoginItem.set(true)
            try? Data("initialized\n".utf8).write(
                to: URL(fileURLWithPath: (certDir as NSString).appendingPathComponent(".login-item-initialized"))
            )
        }

        startWatcher()
    }

    func applicationWillTerminate(_ notification: Notification) {
        watcherTimer?.cancel()
        httpServer?.stop()
    }

    private func startWatcher() {
        let timer = DispatchSource.makeTimerSource(queue: DispatchQueue.global(qos: .utility))
        timer.schedule(deadline: .now(), repeating: .seconds(2))
        timer.setEventHandler { [weak self] in
            guard let self = self else { return }
            let devices = KoboDeviceStore(volumesRoot: self.config.volumesRoot)
            let kobos = (try? devices.findKobos()) ?? []
            let next = kobos.first
            let previousPath = self.currentKobo?.volumePath
            let nextPath = next?.volumePath
            if previousPath != nextPath {
                self.currentKobo = next
                DispatchQueue.main.async {
                    self.menuBar?.setKobo(
                        KoboEvent(kobo: next),
                        release: self.config.release,
                        notify: true,
                        notifier: self.notifier
                    )
                }
            }
        }
        timer.resume()
        watcherTimer = timer
    }

    private func forgetUpdateKey() {
        do {
            try keyStore.clearKey()
            updater?.refresh()
        } catch {
            showAlert("Could not forget the update key", error.localizedDescription)
        }
    }

    private func toggleLoginItem() {
        let error = LoginItem.set(!LoginItem.isEnabled)
        if let error = error {
            showAlert("Could not change Start at Login", error.localizedDescription)
        }
    }
}
