import EventKit
import Foundation

struct ExportEvent: Decodable {
  let blockId, title, startAt, endAt, eventIdentifier: String
  let remove: Bool
}
struct CalendarManifest: Decodable { let events: [ExportEvent] }

@MainActor
func exportCalendar(_ api: API, revision: String?, tasks: [TaskInfo]) async throws -> Int {
  let store = EKEventStore()
  guard try await store.requestFullAccessToEvents() else {
    throw APIError(
      status: 0,
      message:
        "Разрешите полный доступ к календарям в настройках iPhone для записи и обновления событий.")
  }
  var count = 0
  if let revision {
    let manifest: CalendarManifest = try await api.request(
      "calendar-exports", "POST", body: ["revision_id": revision])
    for row in manifest.events {
      try await syncPlanEvent(row, api: api, revision: revision, store: store)
      if !row.remove { count += 1 }
    }
  }
  let today = Calendar.current.startOfDay(for: Date())
  let formatter = ISO8601DateFormatter()
  for task in tasks {
    guard let due = task.dueAt.flatMap(instant), due >= today else { continue }
    let detail: TaskInfo = try await api.request("tasks/\(task.id)")
    if detail.isFinishedForCalendar {
      try removeDeadline(task.id, store: store)
      continue
    }
    let key = "calendar.deadline." + task.id
    let row = ExportEvent(blockId: "deadline/" + task.id, title: task.title,
                          startAt: formatter.string(from: due), endAt: formatter.string(from: due.addingTimeInterval(60)),
                          eventIdentifier: UserDefaults.standard.string(forKey: key) ?? "", remove: false)
    try await applyCalendarEvent(row, store: store) { status, event in
      if status == "synced", let identifier = event?.eventIdentifier {
        UserDefaults.standard.set(identifier, forKey: key)
      }
    }
    count += 1
  }
  return count
}
extension TaskInfo {
  var isFinishedForCalendar: Bool {
    if status == "done" || status == "cancelled" { return true }
    guard let subtasks, !subtasks.isEmpty else { return false }
    return subtasks.allSatisfy { $0.status == "done" || $0.status == "cancelled" }
  }
}

@MainActor
private func removeDeadline(_ id: String, store: EKEventStore) throws {
  let key = "calendar.deadline." + id
  if let identifier = UserDefaults.standard.string(forKey: key),
     let event = store.event(withIdentifier: identifier),
     event.url?.absoluteString == "yplanner://schedule/deadline/" + id {
    try store.remove(event, span: .thisEvent)
  }
  UserDefaults.standard.removeObject(forKey: key)
}

@MainActor
func removeFinishedCalendarEvents(_ api: API, taskID: String? = nil) async {
  guard EKEventStore.authorizationStatus(for: .event) == .fullAccess else { return }
  let store = EKEventStore()
  if let taskID { try? removeDeadline(taskID, store: store) }

  do {
    let plan: Plan = try await api.request("plans/current")
    let manifest: CalendarManifest = try await api.request(
      "calendar-exports", "POST", body: ["revision_id": plan.id])
    for row in manifest.events where row.remove {
      try? await syncPlanEvent(row, api: api, revision: plan.id, store: store)
    }
  } catch {
    // The server retains links for the next export if cleanup cannot finish.
  }
}

@MainActor
private func syncPlanEvent(_ row: ExportEvent, api: API, revision: String, store: EKEventStore) async throws {
  try await applyCalendarEvent(row, store: store) { status, event in
    let result = [
      "block_id": row.blockId, "status": status,
      "event_identifier": event?.eventIdentifier ?? "",
      "calendar_identifier": event?.calendar.calendarIdentifier ?? "",
    ]
    let _: Empty = try await api.request(
      "calendar-sync-results", "POST", body: ["revision_id": revision, "results": [result]])
  }
}

@MainActor
func applyCalendarEvent(
  _ row: ExportEvent, store: EKEventStore, report: (String, EKEvent?) async throws -> Void
) async throws {
  guard let start = instant(row.startAt), let end = instant(row.endAt),
    let marker = URL(string: "yplanner://schedule/" + row.blockId)
  else { throw APIError(status: 0, message: "Сервер вернул некорректный блок.") }
  // A committed event can outlive a failed HTTP acknowledgement.
  let known = row.eventIdentifier.isEmpty ? nil : store.event(withIdentifier: row.eventIdentifier)
  let event =
    known?.url == marker
    ? known
    : store.events(matching: store.predicateForEvents(withStart: start, end: end, calendars: nil))
      .first { $0.url == marker }
  if row.remove {
    if let event { try store.remove(event, span: .thisEvent) }
    try await report("removed", nil)
  } else {
    try await report("pending", event)
    let target = event ?? EKEvent(eventStore: store)
    if event == nil {
      guard let calendar = store.defaultCalendarForNewEvents else {
        throw APIError(status: 0, message: "Выберите доступный календарь для записи.")
      }
      target.calendar = calendar
    }
    target.url = marker
    target.title = row.title
    target.startDate = start
    target.endDate = end
    do { try store.save(target, span: .thisEvent) } catch {
      try? await report("failed", event)
      throw error
    }
    try await report("synced", target)
  }

}
