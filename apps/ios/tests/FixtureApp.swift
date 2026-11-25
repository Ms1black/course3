import EventKit
import SwiftUI

@main struct FixtureApp: App {
  var body: some Scene {
    WindowGroup {
      Text("Fixture").task {
        do {
          try await check()
          finish("PASS")
        } catch { finish("FAIL " + error.localizedDescription) }
      }
    }
  }
  func finish(_ message: String) {
    let dir = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
    try? message.write(to: dir.appendingPathComponent("result"), atomically: true, encoding: .utf8)
  }
  @MainActor func check() async throws {
    let request = ScheduleRequest.disruption(
      start: Date(timeIntervalSince1970: 0), end: Date(timeIntervalSince1970: 3600))
    guard request.route == "replans/proposals",
      request.body == [
        "disruption": ["start_at": "1970-01-01T00:00:00Z", "end_at": "1970-01-01T01:00:00Z"]
      ],
      ScheduleRequest.plan.route == "plans/proposals", ScheduleRequest.plan.body == nil
    else {
      throw APIError(status: 0, message: "schedule request contract mismatch")
    }
    let api = try API("https://fixture.invalid")
    try api.vault.save(UUID().uuidString)
    defer {
      api.clearPlan()
      try? api.vault.clear()
    }
    let plan = Plan(
      id: "fixture", status: "approved", blocks: [], added: [], removed: [], deficitMinutes: 0)
    try api.savePlan(OfflinePlan(plan: plan, names: [:], savedAt: Date()))
    guard api.cachedPlan()?.plan.id == plan.id, offlineError(URLError(.notConnectedToInternet)),
      !offlineError(URLError(.serverCertificateUntrusted))
    else { throw APIError(status: 0, message: "cache verification failed") }
    api.clearPlan()
    guard api.cachedPlan() == nil else { throw APIError(status: 0, message: "cache clear failed") }
    let store = EKEventStore()
    guard try await store.requestFullAccessToEvents() else {
      throw APIError(status: 0, message: "calendar permission")
    }
    let id = UUID().uuidString
    let start = Date().addingTimeInterval(3600)
    let end = start.addingTimeInterval(600)
    let formatter = ISO8601DateFormatter()
    func row(_ remove: Bool) -> ExportEvent {
      ExportEvent(
        blockId: id, title: "Fixture", startAt: formatter.string(from: start),
        endAt: formatter.string(from: end), eventIdentifier: "", remove: remove)
    }
    func matches() -> [EKEvent] {
      store.events(
        matching: store.predicateForEvents(
          withStart: start.addingTimeInterval(-1), end: end, calendars: nil)
      ).filter { $0.url?.lastPathComponent == id }
    }
    defer { for e in matches() { try? store.remove(e, span: .thisEvent) } }
    for _ in 0..<2 { try await applyCalendarEvent(row(false), store: store) { _, _ in } }
    guard matches().count == 1 else {
      throw APIError(status: 0, message: "calendar duplicate or missing event")
    }
    try await applyCalendarEvent(row(true), store: store) { _, _ in }
    guard matches().isEmpty else { throw APIError(status: 0, message: "removal failed") }
  }
}
