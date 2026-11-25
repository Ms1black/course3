import SwiftUI

private struct PetState: Decodable {
  let earned, fed, version: Int
  let outfit: String
}
struct PetPage: View {
  let api: API
  @EnvironmentObject private var session: Session
  @State private var pet: PetState?
  @State private var feedback = ""
  private let clothes = [
    ("scarf", "Шарф", "🧣", 3), ("cap", "Кепка", "🧢", 6), ("crown", "Корона", "👑", 10),
  ]
  private func load() async throws { pet = try await api.request("pet") }
  private func act(_ action: String, outfit: String = "") async throws {
    guard let pet else { return }
    do {
      self.pet = try await api.request(
        "pet/actions", "POST", body: ["action": action, "outfit": outfit, "version": pet.version])
      feedback = action == "feed" ? "Кот поел." : "Наряд изменён."
    } catch let e as APIError where e.status == 409 {
      try await load()
      feedback = "Запасы обновились. Проверьте их и повторите действие."
    }
  }
  var body: some View {
    NavigationStack {
      List {
        if let pet {
          let worn = clothes.first { $0.0 == pet.outfit }
          Section("Ваш кот") {
            Text("🐈" + (worn?.2 ?? "")).font(.largeTitle).accessibilityLabel(
              "Кот. " + (worn?.1 ?? "Без одежды"))
            Text("Завершено подзадач: \(pet.earned)")
            Text("Порций еды: \(pet.earned-pet.fed)")
            Button("Покормить") { Task { await session.perform { try await act("feed") } } }
              .disabled(pet.fed >= pet.earned)
            if !feedback.isEmpty { Text(feedback) }
          }
          Section("Гардероб") {
            ForEach(clothes, id: \.0) { item in
              Button {
                Task { await session.perform { try await act("wear", outfit: item.0) } }
              } label: {
                HStack {
                  Text(item.2 + " " + item.1)
                  Spacer()
                  Text(
                    pet.earned < item.3
                      ? "\(pet.earned)/\(item.3)" : pet.outfit == item.0 ? "Надето" : "Надеть")
                }
              }
              .disabled(pet.earned < item.3 || pet.outfit == item.0)
            }
            if pet.outfit != "none" {
              Button("Снять одежду") {
                Task { await session.perform { try await act("wear", outfit: "none") } }
              }
            }
          }
          Text(
            "Каждая впервые завершённая подзадача приносит порцию еды. Одежда открывается за 3, 6 и 10 завершений."
          )
        } else {
          Button("Загрузить питомца") { Task { await session.perform { try await load() } } }
        }
      }.navigationTitle("Питомец").task { await session.perform { try await load() } }.refreshable {
        await session.perform { try await load() }
      }
    }
  }
}
