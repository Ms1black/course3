import SwiftUI

struct Account: Decodable { let email: String; let isOwner: Bool }
struct Consent: Decodable { let allowed: Bool }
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

private struct DurationSetting: View {
  let title: String
  @Binding var minutes: Int
  let range: ClosedRange<Int>

  var body: some View {
    DisclosureGroup {
      Stepper("Часы: \(minutes / 60)", value: Binding(
        get: { minutes / 60 },
        set: { minutes = min(range.upperBound, max(range.lowerBound, $0 * 60 + minutes % 60)) }
      ), in: 0...(range.upperBound / 60))
      Stepper("Минуты: \(minutes % 60)", value: $minutes, in: range)
    } label: {
      HStack { Text(title); Spacer(); Text(taskDuration(minutes)).foregroundStyle(.secondary) }
    }
  }
}

struct Profile: View {
  let api: API
  @EnvironmentObject private var session: Session
  @State private var isOwner = false
  @State private var memberEmail = ""
  @State private var memberPassword = ""
  @State private var accountMessage = ""
  @State private var email = ""
  @State private var consent: Bool?
  @State private var saved: Preferences?
  @State private var draft = Preferences.initial
  @AppStorage("localMoodCheckIn") private var mood = ""
  @State private var replayWelcome = false
  @State private var replayMood = false
  @State private var streakPreview: StreakMoment?
  @State private var message = ""

  @State private var choosingAvatar = true
  @State private var editingName = false
  @State private var draftName = ""
  @State private var displayName = ""
  private var avatar: String { session.profileAvatar }
  @State private var pet: PetState?
  private let portraits = (1...8).map { "SproutAvatar" + String($0) }
  private func portrait(_ index: Int) -> some View {
    Image(portraits[index]).resizable().scaledToFill().clipShape(Circle())
  }
  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  private func choose(_ value: String) {
    guard avatar != value else { return }
    UISelectionFeedbackGenerator().selectionChanged()
    withAnimation(reducedMotion ? nil : .smooth(duration: 0.18)) { session.profileAvatar = value }
    UserDefaults.standard.set(value, forKey: "profile.avatar." + email)
  }
  private var identity: some View {
    VStack(alignment: .leading, spacing: 0) {
      Text("Профиль").font(.brand(24).weight(.bold))
        .frame(maxWidth: .infinity).accessibilityAddTraits(.isHeader)
      HStack {
        VStack(alignment: .leading, spacing: 5) {
          Button { draftName = displayName; editingName = true } label: {
            HStack { Text(displayName.isEmpty ? "Имя" : displayName).lineLimit(1); Image(systemName: "square.and.pencil") }
          }.font(.brand(20).weight(.bold)).disabled(email.isEmpty)
          Text(email).font(.brand(14)).foregroundStyle(.secondary).lineLimit(1).minimumScaleFactor(0.75)
        }
        Spacer(minLength: 4)
        portrait(portraits.firstIndex(of: avatar) ?? 0).frame(width: 74,height: 74).clipShape(Circle())
      }.padding(.vertical, 12).padding(.top, 16)
      Button { withAnimation(reducedMotion ? nil : .smooth(duration: 0.26)) { choosingAvatar.toggle() } } label: {
        HStack {
          Text("Выбрать аватар")
          Spacer()
          Image(systemName: choosingAvatar ? "chevron.up" : "chevron.down")
            .font(.system(size: 14, weight: .semibold)).foregroundStyle(.secondary)
        }.frame(minHeight: 44).contentShape(Rectangle())
      }.font(.brand(17).weight(.bold)).padding(.top, 10).disabled(email.isEmpty)
      if choosingAvatar {
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 4), spacing: 8) {
          ForEach(portraits.indices, id: \.self) { i in
            Button { choose(portraits[i]) } label: {
              portrait(i).aspectRatio(1,contentMode: .fit).padding(4)
                .overlay { Circle().stroke(avatar == portraits[i] ? Color(red:0.66,green:0.75,blue:0.35) : .clear,lineWidth: 3) }
            }.accessibilityLabel("Аватар " + String(i+1))
              .accessibilityAddTraits(avatar == portraits[i] ? .isSelected : [])
          }
        }.padding(.top, 6)
      }
      Text("Медали").font(.brand(17).weight(.bold)).padding(.top, 22)
      if let pet {
        HStack(spacing: 12) {
          ForEach(Array([1,3,6,10,15].enumerated()), id: \.offset) { i, threshold in
            Image("Achievement" + String(i+1)).resizable().scaledToFit().saturation(pet.earned >= threshold ? 1 : 0)
              .accessibilityLabel("За " + String(threshold) + " баллов" + (pet.earned >= threshold ? ", получена" : ", пока закрыта"))
          }
        }.padding(.top, 10)
      }
      ProfileMoodCard(answer: mood)
        .padding(.top, 22)
    }.buttonStyle(.plain)

  }

  private func load() async throws {
    let account: Account = try await api.request("me")
    email = account.email
    displayName = UserDefaults.standard.string(forKey: "profile.name." + email) ?? String(email.prefix { $0 != "@" })
    session.loadProfileAvatar(email: email)
    isOwner = account.isOwner
    let permission: Consent = try await api.request("consent/ai")
    consent = permission.allowed
    do { draft = try await api.request("preferences") } catch let e as APIError
      where e.status == 404
    { draft = .initial }
    saved = draft
    pet = try await api.request("pet")
    message = ""
  }

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(alignment: .leading, spacing: 20) {
        identity.padding(.bottom, 6)
        NavigationLink { ArchivedTasks(api: api) } label: {
          Label("Заархивированные задачи", systemImage: "archivebox")
            .frame(maxWidth: .infinity, alignment: .leading)
            .overlay(alignment: .trailing) { Image(systemName: "chevron.right").foregroundStyle(.secondary) }
        }.buttonStyle(.plain).modifier(ProfileSettingsCard())
        if isOwner {
          Section {
            DisclosureGroup("Создать пользователя") {
              TextField("Почта пользователя", text: $memberEmail).keyboardType(.emailAddress)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
              SecureField("Пароль от 12 символов", text: $memberPassword).textContentType(.newPassword)
              Button("Создать аккаунт") {
                Task { await session.perform {
                  let _: RecordID = try await api.request("users", "POST", body: ["email": memberEmail, "password": memberPassword])
                  accountMessage = "Аккаунт создан: " + memberEmail
                  memberEmail = ""
                  memberPassword = ""
                } }
              }.buttonStyle(.borderedProminent).disabled(memberEmail.isEmpty || memberPassword.count < 12)
              if !accountMessage.isEmpty { Text(accountMessage).font(.brand(13)) }
            }.modifier(ProfileSettingsCard())
          }
        }
        Button {
          replayMood = false
          replayWelcome = true
        } label: {
          HStack {
            Label("Проверить самочувствие", systemImage: "heart")
            Spacer()
            Image(systemName: "chevron.right").foregroundStyle(.secondary)
          }
        }.buttonStyle(.plain).modifier(ProfileSettingsCard())
        NavigationLink {
          AvailabilityEditor(api: api)
        } label: {
          HStack {
            Label("Настроить занятость", systemImage: "calendar.badge.clock")
            Spacer()
            Image(systemName: "chevron.right").foregroundStyle(.secondary)
          }
        }.buttonStyle(.plain).modifier(ProfileSettingsCard())
        DisclosureGroup("Анимации") {
          Button("Посмотреть анимацию серии") { streakPreview = StreakMoment(previous: 2, current: 3) }
            .buttonStyle(.bordered).padding(.top, 12)
        }.modifier(ProfileSettingsCard())
        Section {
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
          ).disabled(consent == nil).modifier(ProfileSettingsCard())
        }
        DisclosureGroup("Настройки расписания") {
          DurationSetting(title: "Дневной лимит", minutes: $draft.dayMaxMinutes, range: 5...1440)
          if draft.version == 0 || draft != saved {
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
          }.buttonStyle(PlannerAction()).disabled(!draft.valid || (draft.version > 0 && draft == saved))
          }
          if !message.isEmpty && draft == saved { Text(message) }
        }.disabled(saved == nil).modifier(ProfileSettingsCard())
        Button("Выйти", role: .destructive) {
          Task {
            await session.perform {
              let _: Empty = try await api.request("auth/logout", "POST")
              PlanReminders.shared.clear()
              api.clearPlan()
              try api.vault.clear()
              session.client = nil
            }
          }
        }.buttonStyle(.bordered).tint(.red)
        }.padding(.horizontal, 22).padding(.top, 8).padding(.bottom, 30)
      }.toolbar(.hidden, for: .navigationBar).background(.white).tint(.black).preferredColorScheme(.light)
        .alert("Имя профиля", isPresented: $editingName) {
          TextField("Имя", text: $draftName)
          Button("Сохранить") {
            displayName = String(draftName.trimmingCharacters(in: .whitespacesAndNewlines).prefix(40))
            UserDefaults.standard.set(displayName, forKey: "profile.name." + email)
          }.disabled(draftName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
          Button("Отмена", role: .cancel) {}
        }
        .fullScreenCover(isPresented: $replayWelcome) {
          if replayMood {
            MoodCheckIn { answer in
              mood = answer
              replayWelcome = false
            }
          } else {
            WelcomeReplay { replayMood = true }
          }
        }
        .fullScreenCover(item: $streakPreview) { StreakCelebration(moment: $0) }
        .onAppear { choosingAvatar = true }
        .task { await session.perform { try await load() } }
        .refreshable { await session.perform { try await load() } }
    }
  }
}

private struct ProfileSettingsCard: ViewModifier {
  func body(content: Content) -> some View {
    content.font(.brand(16)).padding(14)
      .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
      .background(PlannerPalette.paper, in: RoundedRectangle(cornerRadius: 16))
  }
}

struct WeeklyInterval: Identifiable, Decodable {
  let id, timezone, type: String
  let weekdays: [Int]
  let startMinute, endMinute: Int
}

struct BusyInterval: Identifiable, Decodable {
  let id, type, startAt, endAt: String
}

private enum ScheduleCategory: String {
  case study, work, sport, available, once, other

  var title: String {
    switch self {
    case .study: "Учёба"
    case .work: "Работа"
    case .sport: "Секции и тренировки"
    case .available: "Свободные часы"
    case .once: "Разовая занятость"
    case .other: "Другая занятость"
    }
  }
}

struct AvailabilityEditor: View {
  let api: API
  var selectedDay: Date = Date()
  @State private var hasOther = false

  private func link(_ category: ScheduleCategory, _ icon: String) -> some View {
    NavigationLink {
      IntervalEditor(api: api, selectedDay: selectedDay, category: category)
    } label: { Label(category.title, systemImage: icon) }
  }

  var body: some View {
    List {
      Section("Еженедельное расписание") {
        link(.study, "graduationcap")
        link(.work, "briefcase")
        link(.sport, "figure.run")
      }
      Section {
        link(.available, "clock")
        link(.once, "calendar.badge.clock")
        if hasOther { link(.other, "calendar") }
      }
    }.navigationTitle("Занятость")
      .task {
        if let rules: [WeeklyInterval] = try? await api.request("availability-rules") {
          hasOther = rules.contains { ScheduleCategory(rawValue: $0.type) == nil }
        }
      }
  }
}

private struct IntervalEditor: View {
  let category: ScheduleCategory
  let api: API
  @State private var zone = TimeZone.current.identifier
  @EnvironmentObject private var session: Session
  @State private var weekly: [WeeklyInterval] = []
  @State private var busy: [BusyInterval] = []
  private var recurring: Bool { category != .once }
  @State private var days: Set<Int> = [1, 2, 3, 4, 5]
  @State private var start: Date
  @State private var end: Date

  init(api: API, selectedDay: Date, category: ScheduleCategory) {
    self.category = category
    self.api = api
    let calendar = Calendar.current
    _start = State(initialValue: calendar.date(bySettingHour: 9, minute: 0, second: 0, of: selectedDay) ?? selectedDay)
    _end = State(initialValue: calendar.date(bySettingHour: 18, minute: 0, second: 0, of: selectedDay) ?? selectedDay)
  }
  private let labels = ["Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"]
  private var calendar: Calendar {
    var cal = Calendar.current
    cal.timeZone = TimeZone(identifier: zone) ?? .current
    return cal
  }
  private func minute(_ date: Date) -> Int {
    calendar.component(.hour, from: date) * 60 + calendar.component(.minute, from: date)
  }
  private func clock(_ n: Int) -> String { String(format: "%02d:%02d", n / 60, n % 60) }
  private func load() async throws {
    do {
      let preferences: Preferences = try await api.request("preferences")
      zone = preferences.timezone
    } catch let error as APIError where error.status == 404 {
      zone = TimeZone.current.identifier
    }
    if recurring { weekly = try await api.request("availability-rules") }
    else { busy = try await api.request("busy-blocks") }
  }
  private func remove(_ path: String) {
    Task { await session.perform {
      let _: Empty = try await api.request(path, "DELETE")
      try await load()
    } }
  }
  var body: some View {
    List {
      if recurring {
        let rules = weekly.filter { category == .other ? ScheduleCategory(rawValue: $0.type) == nil : $0.type == category.rawValue }
        if !rules.isEmpty {
          Section("Сохранённые интервалы") {
            ForEach(rules) { rule in
              VStack(alignment: .leading) {
                Text(rule.weekdays.compactMap { labels.indices.contains($0) ? labels[$0] : nil }.joined(separator: ", "))
                Text("\(clock(rule.startMinute))–\(clock(rule.endMinute)) · \(rule.timezone)")
              }.swipeActions { Button("Удалить", role: .destructive) { remove("availability-rules/" + rule.id) } }
            }
          }
        }
      } else if !busy.isEmpty {
        Section("Сохранённые интервалы") {
          ForEach(busy) { item in
            if let from = instant(item.startAt), let to = instant(item.endAt) {
              Text("\(from.formatted()) — \(to.formatted())")
                .swipeActions { Button("Удалить", role: .destructive) { remove("busy-blocks/" + item.id) } }
            }
          }
        }
      }
      if category != .other {
        Section("Новый интервал") {
        if recurring {
          ForEach([1, 2, 3, 4, 5, 6, 0], id: \.self) { day in
            Toggle(labels[day], isOn: Binding(get: { days.contains(day) }, set: {
              if $0 { days.insert(day) } else { days.remove(day) }
            }))
          }
        }
        DatePicker("С", selection: $start, displayedComponents: recurring ? .hourAndMinute : [.date, .hourAndMinute])
        DatePicker("До", selection: $end, displayedComponents: recurring ? .hourAndMinute : [.date, .hourAndMinute])
        Text(zone).foregroundStyle(.secondary)
        Button("Сохранить интервал") {
          Task { await session.perform {
            if recurring {
              let item: WeeklyInterval = try await api.request("availability-rules", "POST", body: [
                "type": category.rawValue, "timezone": zone, "weekdays": days.sorted(),
                "start_minute": minute(start), "end_minute": minute(end)])
              weekly.append(item)
            } else {
              let formatter = ISO8601DateFormatter()
              let item: BusyInterval = try await api.request("busy-blocks", "POST", body: [
                "type": "busy", "start_at": formatter.string(from: start), "end_at": formatter.string(from: end)])
              busy.append(item)
            }
            if recurring { days.removeAll() }
          } }
        }.disabled(session.busy || (recurring ? days.isEmpty || minute(start) == minute(end) : start >= end))
      }
      }
    }.navigationTitle(category.title).environment(\.timeZone, calendar.timeZone)
      .task { await session.perform { try await load() } }
      .refreshable { await session.perform { try await load() } }
  }
}

private struct ArchivedTasks: View {
  let api: API
  @EnvironmentObject private var session: Session
  @State private var rows: [TaskInfo] = []
  @State private var loaded = false

  private func load() async throws {
    var items: [TaskInfo] = []
    while true {
      let page: TaskPage = try await api.request("tasks/archived", query: [URLQueryItem(name: "offset", value: String(items.count))])
      items += page.items
      if page.items.count < 50 { break }
    }
    rows = items
    loaded = true
  }

  var body: some View {
    List {
      ForEach(rows) { row in
        HStack {
          Text(row.title)
          Spacer()
          Button { Task { await session.perform {
            let _: Empty = try await api.request("tasks/\(row.id)/restore", "POST", headers: ["If-Match": "\"\(row.version)\""])
            rows.removeAll { $0.id == row.id }
          } } } label: { Image(systemName: "arrow.uturn.backward") }
            .accessibilityLabel("Восстановить " + row.title)
        }
      }
      if loaded && rows.isEmpty { Text("В архиве пока нет задач").foregroundStyle(.secondary) }
    }.navigationTitle("Заархивированные задачи").navigationBarTitleDisplayMode(.inline)
      .task { await session.perform { try await load() } }
      .refreshable { await session.perform { try await load() } }
  }
}

private struct ProfileMoodCard: View {
  let answer: String
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var fill: CGFloat = 0

  var body: some View {
    let parts = answer.components(separatedBy: " · ")
    let percent = parts.count == 2 && parts[1].hasSuffix("%") ? Int(parts[1].dropLast()) : nil
    Group {
      if let percent, (0...100).contains(percent) {
        MoodSurface(level: fill, name: parts[0], percent: percent)
          .task(id: answer) {
            if reduceMotion { fill = CGFloat(percent) / 100; return }
            await Task.yield()
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 1.15)) { fill = CGFloat(percent) / 100 }
          }
      } else {
        Text(answer.isEmpty ? "Самочувствие пока не указано" : answer)
          .frame(maxWidth: .infinity, maxHeight: .infinity)
      }
    }.aspectRatio(604.0/620, contentMode: .fit)
      .background(PlannerPalette.lime).clipShape(RoundedRectangle(cornerRadius: 23))
      .accessibilityElement(children: .ignore).accessibilityLabel(answer.isEmpty ? "Самочувствие пока не указано" : answer)
  }
}

private struct MoodSurface: View, Animatable {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @Environment(\.scenePhase) private var scenePhase
  var level: CGFloat
  let name: String
  let percent: Int
  var animatableData: CGFloat {
    get { level }
    set { level = newValue }
  }

  var body: some View {
    GeometryReader { geo in
      let w = geo.size.width, h = geo.size.height
      let y = h * (1 - level)
      let amplitude = min(h * 0.055, y, h - y)
      let olive = Color(red: 166/255, green: 174/255, blue: 128/255)
      ZStack(alignment: .topLeading) {
        TimelineView(.animation(minimumInterval: 1.0 / 30, paused: reduceMotion || scenePhase != .active || amplitude == 0)) { clock in
          let seconds = reduceMotion ? 0 : clock.date.timeIntervalSinceReferenceDate
          let phase = CGFloat(seconds.truncatingRemainder(dividingBy: 6) / 6) * 2 * .pi
          let ripple = CGFloat(seconds.truncatingRemainder(dividingBy: 9) / 9) * 2 * .pi
          let surface: (CGFloat) -> CGFloat = { x in
            y + amplitude * (0.78 * sin(2 * .pi * x - phase) + 0.22 * sin(4 * .pi * x + ripple))
          }
          ZStack(alignment: .topLeading) {
            Path { path in
              path.move(to: CGPoint(x: 0, y: surface(0)))
              for step in 1...96 {
                let x = CGFloat(step) / 96
                path.addLine(to: CGPoint(x: w*x, y: surface(x)))
              }
              path.addLine(to: CGPoint(x: w, y: h))
              path.addLine(to: CGPoint(x: 0, y: h))
              path.closeSubpath()
            }.fill(olive)
            Text(String(percent))
              .font(.brand(w * 0.28).weight(.bold)).tracking(-w*0.014)
              .foregroundStyle(level > 0.96 ? PlannerPalette.lime : olive)
              .fixedSize().offset(x: w*0.12, y: max(-h*0.034, surface(0.25)-h*0.246))
            let surferX = CGFloat(0.52)
            let surfaceY = surface(surferX)
            let slope = (surface(surferX + 0.02) - surface(surferX - 0.02)) / max(1, w * 0.04)
            let spriteSize = min(w * 0.53, h * 0.51)
            let surferY = surfaceY - spriteSize * 0.42
            Image("MoodSurfer").resizable().scaledToFit()
              .frame(width: spriteSize, height: spriteSize)
              .scaleEffect(x: -1, y: 1)
              .rotationEffect(.radians(Double(max(-0.15, min(0.15, slope)))), anchor: .bottom)
              .position(x: w * surferX, y: surferY)
          }
        }
        Text("сегодня")
          .font(.brand(w * 0.057).weight(.bold))
          .foregroundStyle(.white)
          .position(x: w / 2, y: h * 0.78)
        Text(name.lowercased())
          .font(.brand(w * 0.12).weight(.bold))
          .foregroundStyle(.white)
          .lineLimit(1).minimumScaleFactor(0.65)
          .frame(width: w * 0.92)
          .position(x: w / 2, y: h * 0.885)
      }
    }
  }
}
