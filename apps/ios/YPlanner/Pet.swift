import SwiftUI

struct PetState: Decodable {
  let earned, fed, version: Int
  let outfit, name: String
}
private struct WavingPet: View {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var waving = false

  var body: some View {
    GeometryReader { geo in
      let width = geo.size.width * 0.88
      let height = width * 1774 / 2040
      let pawWidth = width * 0.49
      let pawHeight = pawWidth * 1252 / 990
      let pivot = UnitPoint(x: 0.16, y: 0.66)

      Image("PetWaveBody").resizable().scaledToFit()
        .frame(width: width, height: height)
        .position(x: geo.size.width * 0.45, y: geo.size.height * 0.53)
      Image("PetWavePaw").resizable().scaledToFit()
        .frame(width: pawWidth, height: pawHeight)
        .rotationEffect(.degrees(waving ? -26 : -3), anchor: pivot)
        .position(
          x: geo.size.width * 0.65 - 5 + pawWidth * (0.5 - pivot.x),
          y: geo.size.height * 0.53 + height * 0.14 + pawHeight * (0.5 - pivot.y)
        )
    }
    .accessibilityHidden(true)
    .task(id: reduceMotion) {
      waving = false
      guard !reduceMotion else { return }
      while !Task.isCancelled {
        withAnimation(.easeInOut(duration: 0.25)) { waving = true }
        do { try await Task.sleep(for: .milliseconds(250)) } catch { return }
        withAnimation(.easeInOut(duration: 0.25)) { waving = false }
        do { try await Task.sleep(for: .milliseconds(250)) } catch { return }
      }
    }
  }
}

struct PetPage: View {
  let api: API
  @EnvironmentObject private var session: Session
  @State private var pet: PetState?
  @State private var feedback = ""
  @State private var wardrobe = false
  @State private var renaming = false
  @State private var draftName = ""
  private let clothes = [
    ("scarf", "Шарф", "🧣", 3), ("cap", "Кепка", "🧢", 6), ("crown", "Корона", "👑", 10),
  ]
  private func load() async throws { let result: PetState = try await api.request("pet"); pet = result; session.updatePet(result, for: api) }
  private func act(_ action: String, outfit: String = "") async throws {
    guard let pet else { return }
    do {
      self.pet = try await api.request(
        "pet/actions", "POST", body: ["action": action, "outfit": outfit, "version": pet.version])
      session.savedAction += 1
      feedback = action == "feed" ? "Питомец поел." : "Наряд изменён."
    } catch let e as APIError where e.status == 409 {
      try await load()
      feedback = "Запасы обновились. Проверьте их и повторите действие."
    }
  }
  private let sage = Color(red: 0.92, green: 0.95, blue: 0.80)
  private func habitat(_ pet: PetState) -> some View {
    ZStack {
      RoundedRectangle(cornerRadius: 18).fill(LinearGradient(colors: [.white, sage], startPoint: .top, endPoint: .bottom))
      WavingPet()
      if let outfit = clothes.first(where: { $0.0 == pet.outfit && $0.0 != "scarf" }) {
        Text(outfit.2).font(.system(size: 44)).offset(y: -55).accessibilityLabel(outfit.1)
      }
    }.aspectRatio(1, contentMode: .fit)
  }
  private func closet(_ pet: PetState) -> some View {
    let locked = true
    return Button { wardrobe = true } label: {
      ZStack {
        LazyVGrid(columns: [GridItem(.flexible(), spacing: 6), GridItem(.flexible())], spacing: 6) {
          ForEach(["ClosetWestern", "ClosetWizard", "ClosetHelmet", "ClosetHat"], id: \.self) { icon in
            RoundedRectangle(cornerRadius: 14).fill(Color(white: 0.95)).aspectRatio(1, contentMode: .fit)
              .overlay {
                Image(icon).resizable().scaledToFit().padding(icon == "ClosetWestern" || icon == "ClosetHat" ? 29 : 34)
              }
          }
        }.padding(.horizontal, 34).blur(radius: locked ? 3 : 0)
        if locked {
          LinearGradient(stops: [.init(color: .clear, location: 0),
                                 .init(color: Color(white: 0.5).opacity(0.32), location: 0.25),
                                 .init(color: Color(red: 0.47, green: 0.49, blue: 0.39).opacity(0.70), location: 0.8)],
                         startPoint: .top, endPoint: .bottom)
            .padding(.top, -54)
            .background(alignment: .bottom) {
              Color(red: 0.47, green: 0.49, blue: 0.39).opacity(0.70).frame(height: 2000).offset(y: 2000)
            }
          VStack(spacing: 12) {
            Image("ClosetLock").resizable().frame(width: 49, height: 49)
            Text("Пока недоступно").font(.brand(21))
          }.foregroundStyle(.white)
        }
      }
    }.buttonStyle(.plain).disabled(locked).accessibilityLabel("Гардероб. Пока недоступно")
  }
  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: 16) {
          if let pet {
            habitat(pet).padding(.horizontal, 34)
            Button {
              draftName = pet.name
              renaming = true
            } label: {
              HStack { Text(pet.name).font(.brand(29)); Image(systemName: "square.and.pencil") }
            }.accessibilityLabel("Изменить имя питомца: " + pet.name)
            closet(pet).padding(.top, 28)
            if !feedback.isEmpty { Text(feedback).font(.brand(14)) }
          } else {
            Button("Загрузить питомца") { Task { await session.perform { try await load() } } }
          }
        }.padding(.top, 30)
      }.background(.white).tint(.black).task { await session.perform { try await load() } }
        .refreshable { await session.perform { try await load() } }
        .alert("Имя питомца", isPresented: $renaming) {
          TextField("Имя", text: $draftName)
          Button("Отмена", role: .cancel) {}
          Button("Сохранить") {
            guard let version = pet?.version else { return }
            let name = draftName.trimmingCharacters(in: .whitespacesAndNewlines)
            Task {
              await session.perform {
                do {
                  let result: PetState = try await api.request("pet/actions", "POST",
                    body: ["action": "rename", "name": name, "version": version])
                  pet = result
                  session.savedAction += 1
                  session.updatePet(result, for: api)
                } catch let error as APIError where error.status == 409 {
                  try await load()
                  feedback = "Питомец обновился. Попробуй изменить имя ещё раз."
                }
              }
            }
          }.disabled(draftName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ||
            draftName.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars.count > 24)
        } message: { Text("От 1 до 24 символов") }
        .sensoryFeedback(.selection, trigger: wardrobe) { _, open in open }
        .sheet(isPresented: $wardrobe) {
          if let pet {
            VStack(alignment: .leading, spacing: 14) {
              Text("Гардероб").font(.brand(29))
              ForEach(clothes, id: \.0) { item in
                let locked = pet.earned < item.3
                let worn = pet.outfit == item.0
                Button {
                  Task { await session.perform { try await act("wear", outfit: item.0) } }
                } label: {
                  HStack {
                    Text(item.2).font(.title)
                    Text(item.1)
                    Spacer()
                    Text(locked ? "\(pet.earned) из \(item.3)" : worn ? "Надето" : "Надеть")
                    Image(systemName: locked ? "lock.fill" : worn ? "checkmark" : "chevron.right")
                  }.padding(12).background(PlannerPalette.canvas, in: RoundedRectangle(cornerRadius: 14))
                }.disabled(locked || worn || session.busy)
              }
              if pet.outfit != "none" {
                Button("Снять одежду") { Task { await session.perform { try await act("wear", outfit: "none") } } }
              }
              Text("Одежда открывается за завершённые подзадачи.").font(.brand(14)).foregroundStyle(.secondary)
              Button("Готово") { wardrobe = false }.buttonStyle(PlannerAction())
            }.padding(22).font(.brand(16)).tint(.black).presentationDragIndicator(.visible)
              .presentationDetents([.medium, .large])
          }
        }
    }
  }
}
