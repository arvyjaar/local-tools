import Foundation

// Runs the server ($2) with the settings in the project's .env ($1), as `make run` does. Standard input
// is a pipe from the app. It closes when the app ends, even by a crash or force quit, and then the
// server is stopped, so that none is left behind.
private let script = """
    set -a; [ ! -f "$1/.env" ] || source "$1/.env"; set +a
    exec 3<&0
    "$2" 3<&- & server=$!
    { cat <&3; kill -TERM $server; } >/dev/null 2>&1 & watcher=$!
    wait $server; status=$?
    kill $watcher 2>/dev/null
    exit $status
    """

final class Server {
    static let logFile = FileManager.default.homeDirectoryForCurrentUser.appending(path: "Library/Logs/Local Tools.log")

    var onAddress: (URL) -> Void = { _ in } // of this server, or of the one that already runs
    var onFailure: (String) -> Void = { _ in }

    private let process = Process()
    private let input = Pipe()
    private let output = Pipe()
    private var log: FileHandle?
    private var recent = "" // latest output, for the message on failure
    private var address: URL?
    private var othersAddress = false
    private var stopped: (() -> Void)?

    var isRunning: Bool { process.isRunning }

    func start() {
        FileManager.default.createFile(atPath: Self.logFile.path, contents: nil)
        log = try? FileHandle(forWritingTo: Self.logFile)

        let project = Bundle.main.object(forInfoDictionaryKey: "LocalToolsProject") as? String ?? ""
        let binary = Bundle.main.bundleURL.appending(path: "Contents/MacOS/local-tools").path

        process.executableURL = URL(filePath: "/bin/bash")
        process.arguments = ["-c", script, "local-tools", project, binary]
        process.currentDirectoryURL = FileManager.default.homeDirectoryForCurrentUser
        process.standardInput = input
        process.standardOutput = output
        process.standardError = output
        process.terminationHandler = { _ in DispatchQueue.main.async { self.ended() } }

        output.fileHandleForReading.readabilityHandler = { handle in
            let data = handle.availableData
            if data.isEmpty { handle.readabilityHandler = nil } // the end
            DispatchQueue.main.async { self.received(data) }
        }

        do { try process.run() } catch { onFailure(error.localizedDescription) }
    }

    // Lets the server finish its running requests, for which it takes 10 seconds at most.
    func stop(_ done: @escaping () -> Void) {
        stopped = done
        try? input.fileHandleForWriting.close()
    }

    private func received(_ data: Data) {
        try? log?.write(contentsOf: data)
        recent = String((recent + String(decoding: data, as: UTF8.self)).suffix(4000))

        guard address == nil else { return }

        for line in recent.split(separator: "\n") {
            guard let event = try? JSONDecoder().decode(StartupEvent.self, from: Data(line.utf8)),
                  event.message == "listening" || event.message == "already running",
                  event.url.wholeMatch(of: #/http://localhost:\d+/#) != nil,
                  let url = URL(string: event.url) else { continue }

            othersAddress = event.message == "already running"
            address = url
            onAddress(url)
            return
        }
    }

    private struct StartupEvent: Decodable {
        let message: String
        let url: String
    }

    private func ended() {
        if let stopped { return stopped() }

        // A moment later, so that its last output has arrived.
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
            if self.address != nil && self.othersAddress { return }
            self.onFailure(self.recent.split(separator: "\n").suffix(3).joined(separator: "\n"))
        }
    }
}
