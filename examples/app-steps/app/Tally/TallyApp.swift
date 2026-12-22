import SwiftUI

// A tiny Mac app: a number, a button that adds one, and a reset.
@main
struct TallyApp: App {
    init() {
        // The UI tests start from a clean count.
        if CommandLine.arguments.contains("-fresh") { UserDefaults.standard.removeObject(forKey: "count") }
    }

    var body: some Scene {
        Window("Tally", id: "tally") { TallyView() }
            .windowResizability(.contentSize)
    }
}

struct TallyView: View {
    @AppStorage("count") private var count = 0

    var body: some View {
        VStack(spacing: 16) {
            Text("\(count)")
                .font(.system(size: 64, weight: .semibold, design: .rounded))
                .accessibilityIdentifier("count")
            HStack {
                Button("Add one") { count += 1 }
                    .keyboardShortcut(.defaultAction)
                Button("Reset") { count = 0 }
                    .disabled(count == 0)
            }
        }
        .padding(32)
        .frame(width: 280)
        .navigationTitle(count == 0 ? "Tally" : "Tally: \(count)")
    }
}
