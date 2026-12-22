import XCTest

@MainActor
final class TallyTests: XCTestCase {
    private let app = XCUIApplication()
    private var count: XCUIElement { app.staticTexts["count"] }

    override func setUp() async throws {
        continueAfterFailure = false
        app.launchArguments = ["-fresh"]
    }

    func testCounting() {
        step("T-1.1", "A new count starts at 0, with nothing to reset") {
            app.launch()
            see("Count", count)
            see("Reset can be pressed", app.buttons["Reset"].isEnabled)
        }
        step("T-1.2", "Three presses count to 3") {
            for _ in 1...3 { app.buttons["Add one"].click() }
            see("Count", count, becomes: "3")
            see("Window title", app.windows.firstMatch.title)
        }
        step("T-1.3", "Reset goes back to 0") {
            app.buttons["Reset"].click()
            see("Count", count, becomes: "0")
        }
    }

    func testRestart() {
        step("T-2.1", "Count to 2") {
            app.launch()
            for _ in 1...2 { app.buttons["Add one"].click() }
            see("Count", count, becomes: "2")
        }
        step("T-2.2", "Quit and open it again") {
            app.terminate()
            app.launchArguments = []
            app.launch()
            see("Count", count)
        }
    }
}
