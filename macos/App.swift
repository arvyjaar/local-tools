import AppKit

final class App: NSObject, NSApplicationDelegate {
    private let server = Server()
    private var address: URL?
    private var activity: NSObjectProtocol?

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Without this, macOS slows down apps that have no visible window.
        activity = ProcessInfo.processInfo.beginActivity(options: .userInitiatedAllowingIdleSystemSleep, reason: "Serving the UI")

        NSApp.mainMenu = menuBar()
        server.onAddress = { url in
            self.address = url
            self.openInBrowser()
        }
        server.onFailure = fail
        server.start()
    }

    private func fail(_ reason: String) {
        let alert = NSAlert()
        alert.alertStyle = .critical
        alert.messageText = "Local Tools has stopped"
        alert.informativeText = reason
        alert.addButton(withTitle: "Quit")
        alert.addButton(withTitle: "Show Log")
        NSApp.activate()
        if alert.runModal() == .alertSecondButtonReturn { showLog() }
        NSApp.terminate(nil)
    }

    // A click on the Dock icon, or opening the app again.
    func applicationShouldHandleReopen(_ app: NSApplication, hasVisibleWindows: Bool) -> Bool {
        openInBrowser()
        return false
    }

    func applicationShouldTerminate(_ app: NSApplication) -> NSApplication.TerminateReply {
        guard server.isRunning else { return .terminateNow }
        server.stop { app.reply(toApplicationShouldTerminate: true) }
        return .terminateLater
    }

    @objc private func openInBrowser() { if let address { NSWorkspace.shared.open(address) } }
    @objc private func showLog() { NSWorkspace.shared.open(Server.logFile) }

    private func menuBar() -> NSMenu {
        let menu = NSMenu(title: "Local Tools")
        menu.addItem(withTitle: "Open in Browser", action: #selector(openInBrowser), keyEquivalent: "o").target = self
        menu.addItem(withTitle: "Show Log", action: #selector(showLog), keyEquivalent: "l").target = self
        menu.addItem(.separator())
        menu.addItem(withTitle: "Quit Local Tools", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")

        let entry = NSMenuItem()
        entry.submenu = menu
        let bar = NSMenu()
        bar.addItem(entry)
        return bar
    }
}
