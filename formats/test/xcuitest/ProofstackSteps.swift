// Written by `proofstack emit --to xcuitest`. Add it to your UI test target.
//
// It lets a UI test say which step of the plan it is on and what it saw:
//
//     @MainActor
//     final class SendTests: XCTestCase {
//         func testSend() {
//             let app = XCUIApplication()
//             step("SC-1.1", "Open the app") { app.launch() }
//             step("SC-1.2", "The message shows as sent") {
//                 app.buttons["Send"].click()
//                 see("Status", app.staticTexts["status"], becomes: "Sent")
//             }
//         }
//     }
//
// The plan holds what was seen to what it expects, so the test doesn't
// repeat it. Everything is kept as attachments of the test, which
// export-results.sh takes out of the result bundle.

import Foundation
import XCTest

@MainActor
extension XCTestCase {
    /// Runs one step of the plan, then takes a picture of the app.
    @discardableResult
    func step<T>(_ id: String, _ name: String, _ body: () throws -> T) rethrows -> T {
        try XCTContext.runActivity(named: "\(id): \(name)") { _ in
            let outer = ProofstackSteps.current
            ProofstackSteps.current = id
            defer { ProofstackSteps.current = outer }
            let failedBefore = testRun?.totalFailureCount ?? 0
            record(.init(type: "start", step: id, name: name, failures: failedBefore))
            do {
                let out = try body()
                picture()
                record(.init(type: "end", step: id, failures: (testRun?.totalFailureCount ?? 0) - failedBefore))
                return out
            } catch let skip as XCTSkip {
                record(.init(type: "skip", step: id, error: skip.message))
                throw skip
            } catch {
                picture()
                record(.init(type: "end", step: id, failures: 1, error: "\(error)"))
                throw error
            }
        }
    }

    /// Records a value the step saw, for the plan to check by this name.
    func see(_ check: String, _ value: some Encodable) {
        record(.init(type: "saw", step: ProofstackSteps.current, check: check, value: AnyValue(value)))
    }

    /// Records an element's text, waiting for the element to appear and,
    /// with becomes, for its text to be that. An element that never appears
    /// is recorded as nothing seen.
    func see(_ check: String, _ element: XCUIElement, becomes want: String? = nil, within seconds: TimeInterval = 5) {
        let end = Date().addingTimeInterval(seconds)
        var text: String?
        repeat {
            text = element.exists ? ProofstackSteps.text(of: element) : nil
            if text != nil && (want == nil || text == want) { break }
            RunLoop.current.run(until: Date().addingTimeInterval(0.1))
        } while Date() < end
        see(check, text)
    }

    /// Takes a picture of the app now. Each step takes one as it ends.
    func picture() {
        let app = XCUIApplication()
        let running = app.state == .runningForeground || app.state == .runningBackground
        let shot = running && app.windows.firstMatch.exists ? app.windows.firstMatch.screenshot() : XCUIScreen.main.screenshot()
        let name = "proofstack-picture-\(UUID().uuidString)"
        let file = XCTAttachment(data: shot.pngRepresentation, uniformTypeIdentifier: "public.png")
        file.name = name
        file.lifetime = .keepAlways
        add(file)
        record(.init(type: "picture", step: ProofstackSteps.current, picture: name))
    }

    private func record(_ r: ProofstackSteps.Record) {
        var r = r
        ProofstackSteps.count += 1
        r.n = ProofstackSteps.count
        guard let data = try? JSONEncoder().encode(r) else {
            XCTFail("Proofstack couldn't record \(r.check ?? r.type) in \(r.step)")
            return
        }
        let file = XCTAttachment(data: data, uniformTypeIdentifier: "public.json")
        file.name = "proofstack-record"
        file.lifetime = .keepAlways
        add(file)
    }
}

@MainActor
enum ProofstackSteps {
    static var current = ""
    static var count = 0

    struct Record: Encodable {
        var proofstack = "app-step/v1"
        var n = 0
        var type: String
        var step: String
        var name: String?
        var check: String?
        var value: AnyValue?
        var picture: String?
        var failures: Int?
        var error: String?
        var at_ms = Int64(Date().timeIntervalSince1970 * 1000)

        init(type: String, step: String, name: String? = nil, check: String? = nil, value: AnyValue? = nil,
             picture: String? = nil, failures: Int? = nil, error: String? = nil) {
            (self.type, self.step, self.name, self.check) = (type, step, name, check)
            (self.value, self.picture, self.failures, self.error) = (value, picture, failures, error)
        }
    }

    /// Elements a person types in, which can truly be empty.
    static let typed: [XCUIElement.ElementType] = [.textField, .secureTextField, .searchField, .textView]

    /// An element's own text: its value where it has one, as text on a Mac
    /// does, else its label or title.
    static func text(of element: XCUIElement) -> String {
        if let value = element.value as? String, !value.isEmpty || typed.contains(element.elementType) { return value }
        if let value = element.value as? NSNumber { return value.stringValue }
        return element.label.isEmpty ? element.title : element.label
    }
}

/// Any value that can be written as JSON.
struct AnyValue: Encodable {
    private let write: (Encoder) throws -> Void
    init(_ value: some Encodable) { write = { try value.encode(to: $0) } }
    func encode(to encoder: Encoder) throws { try write(encoder) }
}
