import Foundation
import UserNotifications

final class PlanReminders: NSObject, UNUserNotificationCenterDelegate {
  static let shared = PlanReminders()
  private let center = UNUserNotificationCenter.current()
  private let prefix = "plan-start."

  func userNotificationCenter(_ center: UNUserNotificationCenter,
    willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
    [.banner, .sound]
  }

  func clear() {
    // All local notifications currently belong to the signed-in planner.
    center.removeAllPendingNotificationRequests()
    center.removeAllDeliveredNotifications()
  }

  func cancel(subtask: String) async {
    let requests = await center.pendingNotificationRequests()
    center.removePendingNotificationRequests(withIdentifiers: requests.map(\.identifier).filter {
      $0.hasPrefix(prefix + subtask + ".")
    })
  }

  func update(blocks: [Block], names: [String: String], inactive: Set<String>) async throws {
    let now = Date()
    let upcoming = blocks.compactMap { block -> (Block, Date)? in
      guard !inactive.contains(block.subtaskId), let start = instant(block.startAt) else { return nil }
      let fire = start.addingTimeInterval(-15 * 60)
      return fire > now ? (block, fire) : nil
    }.sorted { $0.1 < $1.1 }.prefix(64)

    let pending = await center.pendingNotificationRequests()
    let ids = Set(upcoming.map { prefix + $0.0.subtaskId + "." + $0.0.startAt })
    let obsolete = pending.map(\.identifier).filter { $0.hasPrefix(prefix) && !ids.contains($0) }
    center.removePendingNotificationRequests(withIdentifiers: obsolete)
    guard !upcoming.isEmpty else { return }
    let settings = await center.notificationSettings()
    if settings.authorizationStatus == .notDetermined {
      guard try await center.requestAuthorization(options: [.alert, .sound]) else { return }
    } else if settings.authorizationStatus == .denied { return }

    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .gmt
    for (block, fire) in upcoming where fire > Date() {
      let id = prefix + block.subtaskId + "." + block.startAt
      let body = names[block.subtaskId] ?? "Запланированная задача"
      if pending.contains(where: { $0.identifier == id && $0.content.body == body }) { continue }
      let content = UNMutableNotificationContent()
      content.title = "Через 15 минут начало задачи"
      content.body = body
      content.sound = .default
      let components = calendar.dateComponents([.calendar, .timeZone, .year, .month, .day, .hour, .minute, .second], from: fire)
      let trigger = UNCalendarNotificationTrigger(dateMatching: components, repeats: false)
      try await center.add(UNNotificationRequest(identifier: id, content: content, trigger: trigger))
    }
  }
}
