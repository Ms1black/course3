import EventKit
import Foundation

struct ExportEvent: Decodable {
  let blockId, title, startAt, endAt, eventIdentifier: String
  let remove: Bool
}
struct CalendarManifest: Decodable { let events: [ExportEvent] }

@MainActor
func exportCalendar(_ api: API, revision: String) async throws {
  let store = EKEventStore()
  guard try await store.requestFullAccessToEvents() else {
    throw APIError(
      status: 0,
      message:
        "Разрешите полный доступ к календарям в настройках iPhone для записи и обновления событий.")
  }
  let manifest: CalendarManifest = try await api.request(
    "calendar-exports", "POST", body: ["revision_id": revision])
  for row in manifest.events {
    try await applyCalendarEvent(row, store: store) { status, event in
      let result = [
        "block_id": row.blockId, "status": status,
        "event_identifier": event?.eventIdentifier ?? "",
        "calendar_identifier": event?.calendar.calendarIdentifier ?? "",
      ]
      let _: Empty = try await api.request(
        "calendar-sync-results", "POST",
        body: ["revision_id": revision, "results": [result]])
    }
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
