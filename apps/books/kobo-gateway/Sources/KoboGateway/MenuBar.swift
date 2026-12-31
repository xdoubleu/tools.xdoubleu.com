import AppKit
import Foundation
import KoboGatewayCore

final class MenuBarController: NSObject {
    private let statusItem: NSStatusItem
    private let statusLine: NSMenuItem
    private let updateLine: NSMenuItem
    private let statusText: String
    private let actions: MenuActions

    init(actions: MenuActions, release: String) {
        self.actions = actions
        statusText = "Kobo Gateway \(bundleDisplayVersion()) — for books.xdoubleu.com"
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        statusLine = NSMenuItem(title: "No Kobo connected", action: nil, keyEquivalent: "")
        updateLine = NSMenuItem(title: "Updates not set up", action: nil, keyEquivalent: "")
        super.init()
        buildMenu(release: release)
    }

    func rebuild(release: String) {
        buildMenu(release: release)
    }

    private func buildMenu(release: String) {
        if let button = statusItem.button {
            if let path = Bundle.main.path(forResource: "menubar-template", ofType: "png"),
               let image = NSImage(contentsOfFile: path) {
                image.isTemplate = true
                image.size = NSSize(width: 18, height: 18)
                button.image = image
            } else {
                button.title = "Kobo"
            }
            button.toolTip = "Kobo Gateway \(shortRelease(release)) — no Kobo connected"
        }

        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.addItem(disabledItem(statusText))
        menu.addItem(.separator())
        menu.addItem(disabledItem("No Kobo connected"))
        statusLine.isEnabled = false
        menu.addItem(statusLine)
        updateLine.isEnabled = false
        menu.addItem(updateLine)
        menu.addItem(.separator())
        menu.addItem(menuItem("Check for Updates…", #selector(checkForUpdates)))
        menu.addItem(menuItem("Set up Updates in Books…", #selector(openBooksSettings)))
        menu.addItem(menuItem("Forget Update Key", #selector(forgetUpdateKey)))
        let login = menuItem("Start at Login", #selector(toggleLoginItem))
        login.state = LoginItem.isEnabled ? .on : .off
        menu.addItem(login)
        menu.addItem(.separator())
        let quit = NSMenuItem(title: "Quit", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        quit.target = NSApp
        menu.addItem(quit)
        statusItem.menu = menu
        refreshUpdateState()
    }

    func refreshUpdateState() {
        updateLine.title = actions.hasUpdateKey() ? "Updates signed in" : "Updates not set up"
    }

    func setKobo(_ event: KoboEvent, release: String, notify: Bool, notifier: Notifier) {
        let connected = event.kobo
        if let kobo = connected {
            statusLine.title = "Kobo connected: \(kobo.serial)"
            statusItem.button?.toolTip = "Kobo Gateway \(shortRelease(release)) — Kobo connected (\(kobo.serial))"
            statusItem.button?.image?.isTemplate = true
            if notify {
                notifier.post("Kobo connected", "Serial \(kobo.serial)")
            }
        } else {
            statusLine.title = "No Kobo connected"
            statusItem.button?.toolTip = "Kobo Gateway \(shortRelease(release)) — no Kobo connected"
            if notify {
                notifier.post("Kobo disconnected", "")
            }
        }
    }

    private func disabledItem(_ title: String) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        item.isEnabled = false
        return item
    }

    private func menuItem(_ title: String, _ action: Selector) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: action, keyEquivalent: "")
        item.target = self
        return item
    }

    @objc private func checkForUpdates() {
        actions.checkForUpdates()
    }

    @objc private func openBooksSettings() {
        openURL(booksWebOrigin + "/settings")
    }

    @objc private func forgetUpdateKey() {
        actions.forgetUpdateKey()
        refreshUpdateState()
    }

    @objc private func toggleLoginItem() {
        actions.toggleLoginItem()
        if let menu = statusItem.menu,
           let item = menu.items.first(where: { $0.title == "Start at Login" }) {
            item.state = LoginItem.isEnabled ? .on : .off
        }
    }
}

struct KoboEvent {
    let kobo: Kobo?
}

struct MenuActions {
    let checkForUpdates: () -> Void
    let forgetUpdateKey: () -> Void
    let toggleLoginItem: () -> Void
    let hasUpdateKey: () -> Bool
}
