import SwiftUI

struct WorkStreak: Decodable {
  let days: Int
  let week: [Bool]
  let today: String

  static func fetch(from api: API) async throws -> Self {
    struct Response: Decodable { let streak: WorkStreak }
    let response: Response = try await api.request("pet")
    return response.streak
  }
  static func caption(_ n: Int) -> String {
    (n % 10 == 1 && n % 100 != 11 ? "день" : (2...4).contains(n % 10) && !(12...14).contains(n % 100) ? "дня" : "дней") + " в ударе!"
  }

  var dates: [Date] {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .gmt
    let parts = today.split(separator: "-").compactMap { Int($0) }
    guard parts.count == 3, let end = calendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2])) else { return [] }
    return (-6...0).compactMap { calendar.date(byAdding: .day, value: $0, to: end) }
  }
}

struct WorkStreakCard: View {
  let api: API
  @State private var streak: WorkStreak?
  @State private var unavailable = false
  @Environment(\.scenePhase) private var scenePhase

  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  @Binding var selectedDay: Date
  let markedDays: Set<Date>
  private var calendar: Calendar {
    var cal = Calendar(identifier: .gregorian)
    cal.firstWeekday = 2
    return cal
  }
  private var dates: [Date] {
    let cal = calendar
    guard let month = cal.dateInterval(of: .month, for: selectedDay),
          let start = cal.dateInterval(of: .weekOfYear, for: month.start)?.start else { return [] }
    let count = cal.dateComponents([.day], from: start, to: month.end).day ?? 0
    return (0..<((count + 6) / 7 * 7)).compactMap { cal.date(byAdding: .day, value: $0, to: start) }
  }
  private func changeMonth(_ offset: Int) {
    if let date = calendar.date(byAdding: .month, value: offset, to: selectedDay) { selectedDay = date }
  }
  private func recorded(_ date: Date) -> Bool {
    guard let streak else { return false }
    var utc = calendar
    utc.timeZone = .gmt
    let day = calendar.dateComponents([.year, .month, .day], from: date)
    return zip(streak.dates, streak.week).contains { utc.dateComponents([.year,.month,.day], from: $0.0) == day && $0.1 }
  }
  var body: some View {
    VStack(spacing: 20) {
      HStack {
        VStack(alignment: .leading, spacing: 2) {
          if let streak {
            let n = streak.days
            Text(String(n)).font(.brand(48).weight(.bold)).monospacedDigit()
            Text(WorkStreak.caption(n))
              .font(.brand(20)).bold()
          } else if unavailable {
            Button("Обновить серию") { Task { await load() } }
          } else { ProgressView() }
        }
        Spacer()
        Image(systemName: "flame.fill").font(.system(size: 48)).symbolRenderingMode(.palette)
          .foregroundStyle(.orange, .yellow).padding(.trailing, 6).accessibilityHidden(true)
      }.foregroundStyle(Color(red: 0.90, green: 0.37, blue: 0.05)).padding(.horizontal, 18)
        .padding(.vertical, 8)
      VStack(spacing: 12) {
        HStack {
          Text(selectedDay.formatted(.dateTime.locale(Locale(identifier: "ru_RU")).month(.wide).year()).capitalized)
            .font(.brand(21)).bold().accessibilityAddTraits(.isHeader)
          Spacer()
          ForEach([-1, 1], id: \.self) { step in
            Button { changeMonth(step) } label: {
              Image(systemName: step < 0 ? "chevron.left" : "chevron.right").font(.system(size: 14, weight: .semibold))
                .frame(width: 32, height: 32).background(Color.white.opacity(0.9), in: Circle()).padding(4)
            }.accessibilityLabel(step < 0 ? "Предыдущий месяц" : "Следующий месяц")
          }
        }
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 0), count: 7), spacing: 3) {
          ForEach(["Пн","Вт","Ср","Чт","Пт","Сб","Вс"], id: \.self) { Text($0).font(.brand(13)).foregroundStyle(.secondary) }
          ForEach(dates, id: \.self) { date in
            let selected = calendar.isDate(date, inSameDayAs: selectedDay)
            Button { selectedDay = date } label: {
              Text(String(calendar.component(.day, from: date))).font(.brand(17).weight(selected ? .bold : .regular))
                .foregroundStyle(selected ? Color.white : calendar.isDate(date, equalTo: selectedDay, toGranularity: .month) ? .primary : .secondary)
                .frame(width: 36, height: 36)
                .background(selected ? PlannerPalette.forest : recorded(date) ? PlannerPalette.lime : .clear, in: Circle())
                .overlay(alignment: .bottom) {
                  if markedDays.contains(calendar.startOfDay(for: date)) {
                    Circle().fill(selected ? .white : PlannerPalette.forest).frame(width: 4, height: 4).padding(.bottom, 3)
                  }
                }
                .overlay { if calendar.isDateInToday(date) && !selected { Circle().stroke(PlannerPalette.forest.opacity(0.55), lineWidth: 1) } }
                .frame(maxWidth: .infinity).contentShape(Rectangle())
            }.accessibilityLabel(date.formatted(date: .complete,time: .omitted)).accessibilityAddTraits(selected ? .isSelected : [])
          }
        }
      }.padding(16).background(.white, in: RoundedRectangle(cornerRadius: 24)).shadow(color: PlannerPalette.forest.opacity(0.10), radius: 0, y: 4)
    }.buttonStyle(.plain).sensoryFeedback(.selection, trigger: selectedDay)
      .animation(reducedMotion ? nil : .smooth(duration: 0.23), value: selectedDay)
      .task(id: scenePhase) {
        guard scenePhase == .active else { return }
        while !Task.isCancelled {
          await load()
          do { try await Task.sleep(for: .seconds(60)) } catch { return }
        }
      }
  }

  private func load() async {
    do {
      streak = try await WorkStreak.fetch(from: api)
      unavailable = false
    } catch {
      if !Task.isCancelled { unavailable = true }
    }
  }
}

struct StreakMoment: Identifiable {
  let id = UUID()
  let previous, current: Int
}

private struct StreakAnimation: View {
  // Align the face across frames while keeping a smooth rise and landing.
  // Offsets are measured in points at the animation's 248-point display width.
  private static let frames: [(image: UIImage, offset: CGSize)] = [
    (-10, 0), (-5, -2), (3, -2), (8, -1), (-5, -1),
    (0, 0), (6, 3), (12, 4), (5, 6), (0, 0), (6, -2), (2, -1),
  ].enumerated().compactMap { index, offset in
    UIImage(named: "StreakFrame\(index + 1)").map {
      ($0, CGSize(width: CGFloat(offset.0), height: CGFloat(offset.1)))
    }
  }

  private func sprite(_ frame: (image: UIImage, offset: CGSize)) -> some View {
    Image(uiImage: frame.image).resizable().scaledToFit()
      .offset(frame.offset)
      .transaction { $0.animation = nil }
  }
  private let frameDuration = 1.0 / 18
  @Environment(\.accessibilityReduceMotion) private var reduced
  @State private var started: Date?
  @State private var finished = false

  var body: some View {
    if let last = Self.frames.last {
      Group {
        if reduced || finished {
          sprite(last)
        } else {
          TimelineView(.animation(minimumInterval: 1.0 / 60)) { context in
            let elapsed = started.map { max(0, context.date.timeIntervalSince($0)) } ?? 0
            let index = min(Self.frames.count - 1, Int(elapsed / frameDuration))
            sprite(Self.frames[index])
          }
        }
      }
      .accessibilityHidden(true)
      .task {
        guard !reduced else { return }
        started = .now
        do {
          try await Task.sleep(for: .seconds(Double(Self.frames.count - 1) * frameDuration))
        } catch { return }
        finished = true
      }
    }
  }
}

struct StreakCelebration: View {
  let moment: StreakMoment
  @Environment(\.dismiss) private var dismiss
  @Environment(\.accessibilityReduceMotion) private var reduced
  @State private var advanced = false

  var body: some View {
    let count = advanced || reduced ? moment.current : moment.previous
    ZStack {
      RadialGradient(colors: [.white, Color(red: 1, green: 0.94, blue: 0.81)], center: .center, startRadius: 10, endRadius: 440).ignoresSafeArea()
      VStack(spacing: 12) {
        StreakAnimation().frame(width: 248, height: 245)
        Text(String(count)).font(.brand(66).weight(.bold)).monospacedDigit()
          .foregroundStyle(Color(red: 0.83, green: 0.34, blue: 0.07))
          .contentTransition(reduced ? .identity : .numericText(countsDown: false))
        Text(WorkStreak.caption(count)).font(.brand(28)).bold()
      }.accessibilityElement(children: .ignore).accessibilityLabel(String(moment.current) + " " + WorkStreak.caption(moment.current))
    }.safeAreaInset(edge: .bottom) {
      Button("Продолжить") { dismiss() }.buttonStyle(PlannerAction()).padding(24)
    }.task {
      guard !reduced else { return }
      do { try await Task.sleep(for: .milliseconds(350)) } catch { return }
      withAnimation(.spring(duration: 0.55, bounce: 0.22)) { advanced = true }
    }
  }
}
