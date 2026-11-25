import SwiftUI

private struct Account: Decodable { let email: String }
private struct Consent: Decodable { let allowed: Bool }
private struct Preferences: Decodable, Equatable {
  var timezone: String
  var dayMaxMinutes, bufferMinutes, defaultMinBlock, version: Int
  static var initial: Self {
    Self(
      timezone: TimeZone.current.identifier, dayMaxMinutes: 240, bufferMinutes: 30,
      defaultMinBlock: 5, version: 0)
  }
  var valid: Bool {
    TimeZone(identifier: timezone) != nil && (5...1440).contains(dayMaxMinutes)
      && bufferMinutes >= 0 && defaultMinBlock >= 5
      && defaultMinBlock <= dayMaxMinutes - bufferMinutes
  }
}

struct Profile: View {
  let api: API
  @EnvironmentObject private var session: Session
  @State private var email = ""
  @State private var consent: Bool?
  @State private var saved: Preferences?
  @State private var draft = Preferences.initial
  @State private var message = ""

  private func load() async throws {
    let account: Account = try await api.request("me")
    email = account.email
    let permission: Consent = try await api.request("consent/ai")
    consent = permission.allowed
    do { draft = try await api.request("preferences") } catch let e as APIError
      where e.status == 404
    { draft = .initial }
    saved = draft
    message = ""
  }

  var body: some View {
    NavigationStack {
      Form {
        Section("Аккаунт") {
          LabeledContent("Почта", value: email)
          LabeledContent("Сервер", value: api.origin.absoluteString)
        }
        Section("Конфиденциальность") {
          Toggle(
            "Разрешаю отправку текста задачи и документа в GigaChat",
            isOn: Binding(
              get: { consent == true },
              set: { enabled in
                Task {
                  await session.perform {
                    let result: Consent = try await api.request(
                      "consent/ai", "PUT", body: ["allowed": enabled])
                    consent = result.allowed
                  }
                }
              })
          ).disabled(consent == nil)
        }
        Section("Настройки расписания") {
          TextField("Часовой пояс", text: $draft.timezone)
            .textInputAutocapitalization(.never).autocorrectionDisabled()
          Stepper(
            "Дневной лимит: \(draft.dayMaxMinutes) мин", value: $draft.dayMaxMinutes, in: 5...1440)
          Stepper("Резерв: \(draft.bufferMinutes) мин", value: $draft.bufferMinutes, in: 0...1435)
          Stepper(
            "Минимальная сессия: \(draft.defaultMinBlock) мин", value: $draft.defaultMinBlock,
            in: 5...1440)
          if !draft.valid {
            Text(
              "Проверьте часовой пояс и оставьте в дневном лимите место для резерва и минимальной сессии."
            )
          }
          Button("Сохранить настройки") {
            Task {
              await session.perform {
                let result: Preferences = try await api.request(
                  "preferences", "PUT",
                  body: [
                    "timezone": draft.timezone, "day_max_minutes": draft.dayMaxMinutes,
                    "buffer_minutes": draft.bufferMinutes,
                    "default_min_block": draft.defaultMinBlock,
                    "version": draft.version,
                  ])
                draft = result
                saved = result
                message = "Настройки сохранены."
              }
            }
          }.disabled(!draft.valid || (draft.version > 0 && draft == saved))
          if !message.isEmpty && draft == saved { Text(message) }
        }.disabled(saved == nil)
        Button("Выйти", role: .destructive) {
          Task {
            await session.perform {
              let _: Empty = try await api.request("auth/logout", "POST")
              api.clearPlan()
              try api.vault.clear()
              session.client = nil
            }
          }
        }
      }.navigationTitle("Профиль")
        .task { await session.perform { try await load() } }
        .refreshable { await session.perform { try await load() } }
    }
  }
}
