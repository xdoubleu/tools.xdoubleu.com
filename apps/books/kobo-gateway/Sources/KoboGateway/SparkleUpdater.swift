import Foundation
import KoboGatewayCore
import Sparkle

final class SparkleUpdater {
    private let controller: SPUStandardUpdaterController
    private let keyStore: UpdateKeyStoring

    init(keyStore: UpdateKeyStoring) {
        self.keyStore = keyStore
        controller = SPUStandardUpdaterController(
            startingUpdater: false,
            updaterDelegate: nil,
            userDriverDelegate: nil
        )
        refresh()
        controller.startUpdater()
    }

    func refresh() {
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            if let key = self.keyStore.readKey(), !key.isEmpty {
                self.controller.updater.httpHeaders = ["Authorization": "Bearer \(key)"]
                self.controller.updater.automaticallyChecksForUpdates = true
            } else {
                self.controller.updater.httpHeaders = nil
                self.controller.updater.automaticallyChecksForUpdates = false
            }
        }
    }

    func checkForUpdates() {
        guard keyStore.hasKey() else {
            showAlert(
                "Set up helper updates first",
                "Open Books settings on this Mac and choose Set up helper updates, then try again."
            )
            return
        }
        controller.checkForUpdates(nil)
    }
}
