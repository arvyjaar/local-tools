// The Mac app: runs the server and opens its pages in the default browser.
import AppKit

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
