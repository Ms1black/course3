import SwiftUI
import CoreText
import UserNotifications
import UniformTypeIdentifiers

@MainActor final class Session: ObservableObject {
  @Published var client: API? {
    didSet { if oldValue !== client { petName = "Питомец"; petVersion = 0; streakMoment = nil; profileAvatar = "SproutAvatar1" } }
  }
  @Published var profileAvatar = "SproutAvatar1"
  func loadProfileAvatar(email: String) {
    let saved = UserDefaults.standard.string(forKey: "profile.avatar." + email)
    profileAvatar = (1...8).map { "SproutAvatar\($0)" }.first { $0 == saved } ?? "SproutAvatar1"
  }

  @Published private(set) var petName = "Питомец"
  private var petVersion = 0
  func updatePet(_ pet: PetState, for api: API) {
    guard client === api, pet.version >= petVersion else { return }
    petVersion = pet.version
    petName = pet.name
  }
  @Published var offline: OfflinePlan?
  @Published var waitingForServer = false
  @Published var busy = false
  @Published var savedAction = 0
  @Published var streakMoment: StreakMoment?
  func completeTask(_ task: TaskInfo, api: API) async throws -> TaskInfo {
    let saved: TaskInfo = try await api.request(
      "tasks/\(task.id)", "PATCH", body: ["status": "done"],
      headers: ["If-Match": "\"\(task.version)\""])
    savedAction += 1
    await removeFinishedCalendarEvents(api, taskID: task.id)
    return saved
  }
  func recordWork(api: API, subtask: String, minutes: Int, complete: Bool, version: Int, taskID: String) async throws {
    let before = complete ? try? await WorkStreak.fetch(from: api) : nil
    let _: RecordID = try await api.request("work-logs", "POST",
      body: ["subtask_id": subtask, "duration_minutes": minutes, "complete": complete],
      headers: ["If-Match": "\"\(version)\""])
    guard client === api else { return }
    savedAction += 1
    if complete {
      await PlanReminders.shared.cancel(subtask: subtask)
      let task: TaskInfo? = try? await api.request("tasks/\(taskID)")
      await removeFinishedCalendarEvents(api, taskID: task?.isFinishedForCalendar == true ? taskID : nil)
      if let after = try? await WorkStreak.fetch(from: api), client === api, after.days > 0 {
        let previous = before?.today == after.today ? before?.days : nil
        streakMoment = StreakMoment(previous: previous ?? after.days, current: after.days)
      }
    }
  }
  @Published var error: String?
  func perform(_ action: @escaping () async throws -> Void) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    do { try await action() } catch { handle(error) }
  }
  func handle(_ error: Error) {
    if error is CancellationError || (error as? URLError)?.code == .cancelled { return }
    if let failure = error as? APIError, failure.status == 401 {
      PlanReminders.shared.clear()
      client?.clearPlan()
      offline = nil
      try? client?.vault.clear()
      client = nil
    }
    if offlineError(error), let client {
      offline = client.cachedPlan()
      waitingForServer = true
    } else {
      self.error = error.localizedDescription
    }
  }
}
@main struct YPlannerApp: App {
  @StateObject private var session = Session()
  init() {
    UNUserNotificationCenter.current().delegate = PlanReminders.shared
    if let url = Bundle.main.url(forResource: "TikTokSans", withExtension: "ttf") {
      CTFontManagerRegisterFontsForURL(url as CFURL, .process, nil)
    }
    for (key, size) in [(true, CGFloat(34)), (false, CGFloat(17))] {
      if let font = UIFont(name: "TikTokSans-Regular", size: size) {
        if key { UINavigationBar.appearance().largeTitleTextAttributes = [.font: font] }
        else { UINavigationBar.appearance().titleTextAttributes = [.font: font] }
      }
    }
  }
  var body: some Scene { WindowGroup { Root().environmentObject(session).font(.brand(17)) } }
}
struct Root: View {
  @EnvironmentObject var session: Session
  @State var email = ""
  @State var password = ""
  @State private var setup = false
  @State private var didSeeWelcome = false
  @AppStorage("localMoodCheckIn") private var mood = ""
  @State private var tab = 0
  @State private var splash = true
  @State private var restored = false
  @State private var showCachedPlan = false
  @Environment(\.scenePhase) private var scenePhase

  private var profileTabImage: UIImage {
    let size = CGSize(width: 32, height: 32)
    return UIGraphicsImageRenderer(size: size).image { _ in
      let bounds = CGRect(origin: .zero, size: size)
      let circle = UIBezierPath(ovalIn: bounds.insetBy(dx: 1, dy: 1))
      circle.addClip()
      UIImage(named: session.profileAvatar)?.draw(in: bounds)
      if tab == 4 {
        UIColor(PlannerPalette.forest).setStroke()
        let ring = UIBezierPath(ovalIn: bounds.insetBy(dx: 2, dy: 2))
        ring.lineWidth = 2
        ring.stroke()
      }
    }.withRenderingMode(.alwaysOriginal)
  }

  private func reconnect() async {
    guard scenePhase == .active, session.waitingForServer, let api = session.client else { return }
    while !Task.isCancelled {
      do {
        let _: RecordID = try await api.request("me")
        guard !Task.isCancelled, session.client === api else { return }
        session.offline = nil
        session.waitingForServer = false
        return
      } catch {
        guard !Task.isCancelled, session.client === api else { return }
        if !offlineError(error) {
          session.waitingForServer = false
          session.handle(error)
          return
        }
      }
      do { try await Task.sleep(for: .seconds(4)) } catch { return }
    }
  }

  private func tabContent<Content: View>(_ index: Int, @ViewBuilder content: () -> Content) -> some View {
    Group {
      if session.waitingForServer {
        ServerSkeleton(tab: index)
          .safeAreaInset(edge: .bottom) {
            HStack {
              Label("Ожидаем сервер", systemImage: "wifi.slash")
              Spacer()
              if session.offline != nil {
                Button("Сохранённый план") { showCachedPlan = true }
              }
            }.font(.footnote).padding(12).background(.regularMaterial)
          }
      } else {
        content()
      }
    }
  }
  var body: some View {
    Group {
      if splash || !restored {
        MascotSplash()
      } else if session.client == nil && !didSeeWelcome {
        WelcomeSlides { didSeeWelcome = true }
      } else if mood.isEmpty {
        MoodCheckIn { answer in mood = answer }
      } else if let api = session.client {
        TabView(selection: $tab) {
          tabContent(0) { Schedule(api: api, today: true) }.tabItem { Image(systemName: "sun.max").accessibilityLabel("Сегодня") }.tag(0)
          tabContent(1) { TaskList(api: api) }.tabItem { Image(systemName: "list.bullet").accessibilityLabel("Задачи") }.tag(1)
          tabContent(2) { Schedule(api: api, today: false) }.tabItem { Image(systemName: "calendar").accessibilityLabel("Календарь") }.tag(2)
          tabContent(3) { PetPage(api: api) }.tabItem { Image(systemName: "pawprint").accessibilityLabel(session.petName) }.tag(3)
          tabContent(4) { Profile(api: api) }.tabItem { Image(uiImage: profileTabImage).accessibilityLabel("Профиль") }.tag(4)
        }.sensoryFeedback(.selection, trigger: tab).tint(PlannerPalette.forest).preferredColorScheme(.light)
          .task(id: session.waitingForServer) {
            guard !session.waitingForServer else { return }
            if let account: Account = try? await api.request("me"), session.client === api {
              session.loadProfileAvatar(email: account.email)
            }
            if let pet: PetState = try? await api.request("pet") { session.updatePet(pet, for: api) }
          }
          .sheet(isPresented: $showCachedPlan) {
            if let snapshot = session.offline {
              List {
                Text("Сохранено " + snapshot.savedAt.formatted())
                ForEach(snapshot.plan.blocks, id: \.startAt) { block in
                  Text((snapshot.names[block.subtaskId] ?? block.subtaskId) + " · "
                    + (instant(block.startAt)?.formatted() ?? block.startAt))
                }
              }
            }
          }
      } else {
        WelcomeAuth(email: $email, password: $password, setup: $setup) {
              Task {
                await session.perform {
                  let api = try API()
                  if setup {
                    do {
                      let _: RecordID = try await api.request(
                        "setup/owner", "POST",
                        body: ["email": email, "password": password], authenticated: false)
                    } catch let failure as APIError where failure.status == 409 {
                      setup = false
                      throw APIError(
                        status: 409, message: "Владелец уже создан. Войдите с его почтой и паролем."
                      )
                    } catch let failure as APIError where failure.status == 403 {
                      throw APIError(
                        status: 403,
                        message:
                          "Первый запуск доступен на Mac с сервером. Создайте владельца в веб-приложении, затем войдите на iPhone."
                      )
                    }
                    setup = false
                  }
                  try await api.login(email: email, password: password)
                  password = ""
                  session.client = api
                }
              }
        }
      }
    }.fullScreenCover(item: $session.streakMoment) { StreakCelebration(moment: $0) }
    .onChange(of: session.client != nil) { _, signedIn in
      if !signedIn { didSeeWelcome = false }
    }.sensoryFeedback(.success, trigger: session.savedAction).disabled(session.busy).overlay { if session.busy && restored && !splash { ProgressView() } }.alert(
      "Ошибка",
      isPresented: Binding(get: { session.error != nil }, set: { if !$0 { session.error = nil } })
    ) {
      Button("Закрыть") { session.error = nil }
    } message: {
      Text(session.error ?? "")
    }.task {
      do { try await Task.sleep(for: MascotSplash.playbackDuration) } catch { return }
      splash = false
    }.task {
      defer { restored = true }
      guard let api = try? API(), (try? api.vault.read()) != nil else {
        return
      }
      session.offline = api.cachedPlan()
      session.waitingForServer = true
      session.client = api
    }
    .task(id: scenePhase == .active && session.waitingForServer && session.client != nil) {
      await reconnect()
    }
  }
}

private struct ServerSkeleton: View {
  let tab: Int
  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  private func block(_ width: CGFloat? = nil, _ height: CGFloat, radius: CGFloat = 16) -> some View {
    RoundedRectangle(cornerRadius: radius).frame(width: width, height: height)
  }

  var body: some View {
    GeometryReader { geo in
      ScrollView {
        VStack(spacing: 18) {
          switch tab {
          case 0:
            block(nil, 204, radius: 25)
            block(nil, 84)
            ForEach(0..<3) { _ in block(nil, 77) }
          case 1:
            block(148, 29)
            block(214, 50, radius: 25).padding(.vertical, 16)
            HStack(spacing: 6) { ForEach(0..<4) { _ in block(nil, 35, radius: 18) } }
            ForEach(0..<5) { index in
              HStack(spacing: 15) {
                if index.isMultiple(of: 3) { Spacer(minLength: 0) }
                block(58, 48, radius: 24)
                block(112, 16, radius: 8)
                Spacer(minLength: 0)
              }.frame(height: 78)
            }
          case 2:
            block(nil, 76)
            VStack(spacing: 9) {
              block(150, 21)
              ForEach(0..<6) { _ in
                HStack { ForEach(0..<7) { _ in block(nil, 32, radius: 16) } }
              }
            }.padding(12)
            HStack { block(125, 29); Spacer(); block(86, 86) }
            ForEach(0..<3) { _ in block(nil, 68) }
          case 3:
            block(nil, max(0, geo.size.width - 68), radius: 18).padding(.horizontal, 12)
            block(145, 34)
            HStack { block(nil, 132); block(nil, 132) }
          default:
            block(90, 28).frame(maxWidth: .infinity, alignment: .leading)
            HStack { block(150, 46); Spacer(); block(74, 74, radius: 37) }.frame(height: 100)
            block(194, 27).frame(maxWidth: .infinity, alignment: .leading)
            HStack { ForEach(0..<5) { _ in block(nil, 56, radius: 28) } }
            block(nil, max(0, geo.size.width - 90), radius: 23)
          }
        }.padding(.horizontal, 22).padding(.vertical, 12)
          .foregroundStyle(Color(white: 0.90))
          .overlay {
            if !reduceMotion {
              TimelineView(.animation(minimumInterval: 1.0 / 30)) { clock in
                let phase = clock.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1.55) / 1.55
                LinearGradient(colors: [.clear, .white.opacity(0.65), .clear], startPoint: .leading, endPoint: .trailing)
                  .frame(width: 125)
                  .offset(x: (phase - 0.5) * (geo.size.width + 140))
                  .frame(maxWidth: .infinity, maxHeight: .infinity)
              }.blendMode(.sourceAtop)
            }
          }.compositingGroup()
          .accessibilityHidden(true)
      }
    }.background(.white)
  }
}

struct Detail: View {
  let api: API, id: String
  @EnvironmentObject var session: Session
  @State var task: TaskInfo?
  @State var review: Analysis?
  @State private var steps: [SuggestedStep] = []
  @State private var planKey = UUID().uuidString
  @State private var planMessage = ""
  @State var doc = ""
  @State var picker = false
  @State private var subtaskTitle = ""
  @State private var estimate = 30
  @State private var selected: String?
  @State private var minutes = 15
  @State private var complete = false
  @State private var editingDetails = false
  @State private var editingItem: Item?
  @State private var editingVersion = 0
  @State private var editedTitle = ""
  @State private var finishing: Item?
  @State private var actualMinutes = 1
  @State private var editedMinutes = 30
  @State private var editedDeadline = Date()
  @State private var hasDeadline = true

  private func edit(_ item: Item?) {
    guard let task else { return }
    editingVersion = task.version
    editingItem = item
    editedTitle = item?.title ?? ""
    editedMinutes = item?.estimatedMinutes ?? item?.remainingMinutes ?? 30
    hasDeadline = task.dueAt != nil
    editedDeadline = task.dueAt.flatMap(instant) ?? Date()
    editingDetails = true
  }

  private var detailsEditor: some View {
    NavigationStack {
      Form {
        if editingItem != nil {
          TextField("Название", text: $editedTitle, axis: .vertical)
          Stepper("Оценка: \(editedMinutes) мин", value: $editedMinutes, in: 5...1440, step: 5)
        } else {
          Toggle("Установить дедлайн", isOn: $hasDeadline)
          if hasDeadline { DatePicker("Срок", selection: $editedDeadline) }
        }
        Button("Сохранить") {
          Task { await session.perform {
            let path: String
            var body: [String: Any]
            if let item = editingItem {
              path = "subtasks/" + item.id
              body = ["title": editedTitle, "estimated_minutes": editedMinutes]
              if editedMinutes != item.estimatedMinutes && item.status != "done" {
                body["remaining_minutes"] = max(0, item.remainingMinutes + editedMinutes - (item.estimatedMinutes ?? item.remainingMinutes))
              }
            } else {
              path = "tasks/" + id
              body = ["due_at": hasDeadline ? ISO8601DateFormatter().string(from: editedDeadline) as Any : NSNull()]
            }
            do {
              task = try await api.request(path, "PATCH", body: body, headers: ["If-Match": "\"\(editingVersion)\""])
            } catch let error as APIError where error.status == 409 {
              editingDetails = false
              try await load()
              throw error
            }
            session.savedAction += 1
            editingDetails = false
            planKey = UUID().uuidString
            try await restoreReview()
          } }
        }.disabled(session.busy || (editingItem != nil && editedTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
      }.navigationTitle(editingItem == nil ? "Дедлайн" : "Подзадача")
        .toolbar { Button("Закрыть") { editingDetails = false } }
    }.presentationDetents([.medium, .large])
  }
  func load() async throws { task = try await api.request("tasks/\(id)") }
  func show(_ value: Analysis) {
    review = value
    steps = value.proposal?.subtasks ?? []
  }
  @Environment(\.dismiss) private var dismiss
  @State private var dates: [String: [Block]] = [:]
  @State private var preview: [String: [Block]] = [:]
  @State private var previewMessage = "Рассчитываем дни…"
  private var draftMinutes: [Int] { review?.status == "review" ? steps.map(\.estimatedMinutes) : [] }
  private func days(_ blocks: [Block]) -> String {
    let calendar = Calendar.current
    let dates = Set(blocks.compactMap { instant($0.startAt) }.map { calendar.startOfDay(for: $0) })
    return dates.sorted().map { $0.formatted(date: .long, time: .omitted) }.joined(separator: ", ")
  }
  private func plannedDays(_ key: String, minutes: Int) -> String {
    if let assigned = dates[key] { return "Назначено: " + days(assigned) }
    guard let blocks = preview[key] else { return previewMessage }
    let scheduled = blocks.reduce(0) { sum, block in
      guard let start = instant(block.startAt), let end = instant(block.endAt) else { return sum }
      return sum + Int(end.timeIntervalSince(start) / 60)
    }
    return "Предварительно: " + days(blocks) + (scheduled < minutes ? " · осталось разместить \(minutes - scheduled) мин" : "")
  }
  private func previewDays() async {
    struct Response: Decodable { let blocks: [Block] }
    preview = [:]
    previewMessage = "Рассчитываем дни…"
    do {
      try await Task.sleep(for: .milliseconds(200))
      let response: Response = try await api.request("tasks/\(id)/schedule-preview", "POST", body: ["minutes": draftMinutes])
      try Task.checkCancellation()
      preview = Dictionary(grouping: response.blocks, by: \.subtaskId)
      previewMessage = "Нет свободного окна в ближайшие 14 дней до дедлайна."
    } catch {
      if !Task.isCancelled { previewMessage = error.localizedDescription }
    }
  }
  private func restoreReview() async throws {
    do { show(try await api.request("tasks/\(id)/analyses/latest")) }
    catch let error as APIError where error.status == 404 { review = nil; steps = [] }
  }
  private func scheduleSteps() async throws {
    let plan: Plan = try await api.request("plans/proposals", "POST", headers: ["Idempotency-Key": planKey])
    if plan.status == "infeasible" {
      planKey = UUID().uuidString
      planMessage = "Подзадачи сохранены. В расписании не хватает \(plan.deficitMinutes) мин."
      return
    }
    let saved: Plan = try await api.request("plans/proposals/\(plan.id)/approve", "POST")
    planKey = UUID().uuidString
    session.savedAction += 1
    dates = Dictionary(grouping: saved.blocks, by: \.subtaskId)
    planMessage = "Расписание обновлено"
  }
  private var analysisSection: some View {
      Section("Анализ") {
        Button("Выбрать PDF") { picker = true }
        if !doc.isEmpty {
          Text("Текст PDF извлечён")
          Button("Использовать описание задачи") { doc = "" }
        }
        Button("Получить черновик AI") {
          Task {
            await session.perform {
              let record: RecordID = try await api.request(
                "tasks/\(id)/analyses", "POST", body: doc.isEmpty ? [:] : ["document_id": doc])
              show(try await api.request("analyses/\(record.id)"))
            }
          }
        }
      }
  }
  private var addSubtaskSection: some View {
          DisclosureGroup("Добавить подзадачу") {
        TextField("Новая подзадача", text: $subtaskTitle)
        Stepper("Оценка: \(estimate) мин", value: $estimate, in: 5...1440, step: 5)
        Button("Добавить подзадачу") {
          guard let task else { return }
          Task {
            await session.perform {
              self.task = try await api.request(
                "tasks/\(id)/subtasks", "POST",
                body: ["title": subtaskTitle, "estimated_minutes": estimate],
                headers: ["If-Match": "\"\(task.version)\""])
              session.savedAction += 1
              subtaskTitle = ""
            }
          }
        }.disabled(
          task == nil || subtaskTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
      }
  }
  @ViewBuilder private var reviewSection: some View {
      if let r = review, r.status == "review" {
        VStack(alignment: .leading, spacing: 14) {
          Text("Предложенные подзадачи · \(steps.count)").font(.brand(23))
          ForEach(steps.indices, id: \.self) { i in
            VStack(alignment: .leading) {
              HStack {
                TextField("Название подзадачи", text: $steps[i].title, axis: .vertical)
                Button { steps.remove(at: i) } label: { Image(systemName: "minus.circle") }
                  .accessibilityLabel("Убрать предложение")
              }
              Text(plannedDays(String(i), minutes: steps[i].estimatedMinutes)).font(.brand(14)).foregroundStyle(.secondary)
              Stepper("\(steps[i].estimatedMinutes) мин", value: $steps[i].estimatedMinutes, in: 5...1440)
            }
          }
          if steps.isEmpty { Text("Ответ не содержит распознанных подзадач. Можно добавить их вручную.") }
          Button("Добавить строку") { steps.append(SuggestedStep(title: "", estimatedMinutes: 30)) }
            .disabled(steps.count >= 50)
          Button("Сохранить подзадачи и составить расписание") {
            Task {
              await session.perform {
                var snapshot = r
                if steps != r.proposal?.subtasks {
                  snapshot = try await api.request("analyses/\(r.id)", "PATCH",
                    body: ["subtasks": steps.map(\.payload)],
                    headers: ["If-Match": "\"\(r.version)\""])
                  show(snapshot)
                }
                let saved: Analysis = try await api.request("analyses/\(r.id)/approve", "POST",
                  body: ["task_version": snapshot.taskVersion], headers: ["If-Match": "\"\(snapshot.version)\""])
                show(saved)
                session.savedAction += 1
                planMessage = "Подзадачи сохранены"
                try await load()
                do { try await scheduleSteps() } catch { planMessage = "Подзадачи сохранены. Расписание: " + error.localizedDescription }
              }
            }
          }.buttonStyle(PlannerAction()).disabled(steps.isEmpty || steps.contains { $0.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty })
        }
      } else if !(task?.subtasks ?? []).isEmpty {
        Button("Обновить расписание") { Task { await session.perform { try await scheduleSteps() } } }
      }
  }
  private static func subtaskNoun(_ count: Int) -> String {
    if (11...14).contains(count % 100) { return "подзадач" }
    switch count % 10 {
    case 1: return "подзадача"
    case 2...4: return "подзадачи"
    default: return "подзадач"
    }
  }
  private let sage = Color(red: 235/255, green: 242/255, blue: 205/255)
  private func metric(_ title: String, _ icon: String, _ value: String) -> some View {
    HStack(spacing: 10) {
      Image(systemName: icon).font(.system(size: 20, weight: .medium)).frame(width: 22)
      Text(title)
      Spacer()
      Text(value)
    }.font(.brand(14)).frame(minHeight: 24)
  }
  private var detailContent: some View {
    let rows = task?.subtasks ?? []
    let active = rows.filter { $0.status != "cancelled" }
    let total = active.reduce(0) { $0 + ($1.estimatedMinutes ?? $1.remainingMinutes) }
    let remaining = active.reduce(0) { $0 + $1.remainingMinutes }
    return ScrollView {
      VStack(alignment: .leading, spacing: 0) {
        VStack(alignment: .leading, spacing: 0) {
          Button { dismiss() } label: {
            Image(systemName: "arrow.left").frame(width: 37, height: 37).background(.white, in: Circle()).frame(width: 44, height: 44)
          }.accessibilityLabel("Назад")
          HStack(spacing: 5) {
            Text("Дедлайн:").padding(.trailing, 8).font(.brand(13))
            if let date = task?.dueAt.flatMap(instant) {
              ForEach([date.formatted(date: .abbreviated, time: .omitted), date.formatted(date: .omitted, time: .shortened)], id: \.self) { label in
                Text(label).padding(.horizontal, 9).padding(.vertical, 5).background(.black.opacity(0.06), in: Capsule())
              }
            } else { Text("Без срока") }
            Button { edit(nil) } label: { Image(systemName: "pencil").frame(width: 44, height: 44) }
              .accessibilityLabel("Изменить дедлайн")
          }.font(.brand(15)).padding(.top, 20)
          Text(task?.title ?? "Задача").font(.brand(31)).padding(.top, 9)
          Text("\(rows.count) " + Self.subtaskNoun(rows.count)).font(.brand(14)).foregroundStyle(.secondary).padding(.top, 17)
        }.padding(.horizontal, 28).padding(.bottom, 28)
        VStack(alignment: .leading, spacing: 21) {
          metric("Примерное время выполнения", "clock", taskDuration(total))
          let difficulty = ["low": "Низкая", "medium": "Средняя", "high": "Высокая"]
          metric("Оценка сложности", "chart.line.uptrend.xyaxis.square",
                 difficulty[review?.proposal?.difficulty ?? ""] ?? "Не задана")
          metric("Прогресс", "checkmark.circle", "\(task?.status == "done" ? 100 : total == 0 ? 0 : max(0, total - remaining) * 100 / total)%")
          if let task, active.isEmpty && task.status != "done" && task.status != "cancelled" {
            Button("Завершить задачу") {
              Task { await session.perform { self.task = try await session.completeTask(task, api: api) } }
            }.buttonStyle(PlannerAction())
          }
          ForEach(Array(rows.enumerated()), id: \.element.id) { index, s in
            Button {
              selected = s.id
              minutes = max(1, min(s.remainingMinutes, 15))
              complete = false
            } label: {
              VStack(alignment: .leading, spacing: 8) {
                Text("\(index + 1) подзадача").font(.brand(14)).foregroundStyle(.secondary)
                HStack {
                  Text(s.title).font(.brand(24)).multilineTextAlignment(.leading)
                  Spacer()
                  if s.status == "done" { Image(systemName: "checkmark").foregroundStyle(Color(red: 0.57, green: 0.72, blue: 0)) }
                }
                Text(plannedDays(s.id, minutes: s.remainingMinutes))
                Text("Время выполнения около \(s.estimatedMinutes ?? s.remainingMinutes) мин")
              }.font(.brand(14)).padding(.top, index == 0 ? 22 : 12)
            }.buttonStyle(.plain).disabled(["done","cancelled"].contains(s.status))
            HStack {
              if !["done","cancelled"].contains(s.status) {
                Button {
                  actualMinutes = max(1, min(1440, s.remainingMinutes))
                  finishing = s
                } label: {
                  Label("Завершить", systemImage: "checkmark.circle.fill")
                    .font(.brand(15)).bold().padding(.horizontal, 15).frame(minHeight: 44)
                    .background(PlannerPalette.lime, in: Capsule())
                }
              }
              Spacer()
              Button { edit(s) } label: { Image(systemName: "pencil").frame(width: 44, height: 44) }
                .accessibilityLabel("Изменить подзадачу " + s.title)
            }
          }
          if let description = task?.description, !description.isEmpty { Text(description) }
          addSubtaskSection
      if let task, let item = task.subtasks?.first(where: { $0.id == selected }) {
        Section("Работа над «\(item.title)»") {
          Stepper("Затрачено: \(minutes) мин", value: $minutes, in: 1...1440)
          Toggle("Завершить подзадачу", isOn: $complete)
          Button("Записать время") {
            Task {
              await session.perform {
                try await session.recordWork(api: api, subtask: item.id, minutes: minutes, complete: complete, version: task.version, taskID: task.id)
                selected = nil
                try await load()
              }
            }
          }
        }
      }
      if review == nil { analysisSection } else { DisclosureGroup("Повторный анализ") { analysisSection } }
      reviewSection
      if !planMessage.isEmpty { Text(planMessage) }
        }.padding(.horizontal, 28).padding(.vertical, 30).frame(maxWidth: .infinity, alignment: .leading)
          .background(.white, in: UnevenRoundedRectangle(topLeadingRadius: 40, topTrailingRadius: 40))
          .background(alignment: .bottom) { Color.white.frame(height: 2000).offset(y: 2000) }
      }
    }
  }
  var body: some View {
    detailContent.sheet(item: $finishing) { step in
      VStack(alignment: .leading, spacing: 18) {
        Text(step.title).font(.brand(22)).bold()
        Stepper("Затрачено: \(actualMinutes) мин", value: $actualMinutes, in: 1...1440)
        Button("Завершить подзадачу") {
          guard let task else { return }
          let duration = actualMinutes
          finishing = nil
          Task { await session.perform {
            try await session.recordWork(api: api, subtask: step.id, minutes: duration, complete: true, version: task.version, taskID: task.id)
            try await load()
          } }
        }.buttonStyle(PlannerAction())
      }.padding(24).presentationDetents([.medium]).presentationDragIndicator(.visible)
    }.sheet(isPresented: $editingDetails) { detailsEditor }.background(sage.ignoresSafeArea()).background(.white).toolbar(.hidden, for: .tabBar)
      .toolbar(.hidden, for: .navigationBar).foregroundStyle(.black).tint(.black)
      .task(id: [task?.version ?? 0] + draftMinutes) { if task != nil { await previewDays() } }
      .task {
        if let review { show(review) }
        await session.perform { try await load(); try await restoreReview() }
        if let plan: Plan = try? await api.request("plans/current") {
          dates = Dictionary(grouping: plan.blocks, by: \.subtaskId)
        }
      }
      .refreshable {
        await session.perform {
          try await load()
          try await restoreReview()
        }
      }.fileImporter(isPresented: $picker, allowedContentTypes: [.pdf]) { result in
        Task {
          await session.perform {
            let url = try result.get()
            doc = ""
            doc = try await api.upload(url, task: id)
          }
        }
      }
  }
}
private struct AgendaEntry: Identifiable {
  let id, title, symbol: String
  let start, end: Date
}

struct Schedule: View {
  let api: API, today: Bool
  @EnvironmentObject var session: Session
  @State var current: Plan?
  @State private var selectedDay = Date()
  @State private var calendarSettings = false
  @State private var calendarOpened = UUID()
  @State private var confirmExport = false
  @State private var syncMessage = ""
  @State var proposal: Plan?
  @State private var busyStart = Date()
  @State private var busyEnd = Date().addingTimeInterval(3600)
  @State private var pendingRequest: ScheduleRequest?
  @State private var key = UUID().uuidString
  @State private var proposalRoute = "plans/proposals"
  func generate(_ request: ScheduleRequest) async throws {
    if pendingRequest != request {
      key = UUID().uuidString
      pendingRequest = request
    }
    proposal = nil
    let p: Plan = try await api.request(
      request.route, "POST", body: request.body,
      headers: ["Idempotency-Key": key])
    pendingRequest = nil
    proposalRoute = request.route
    proposal = p
    try await labels(p.blocks + p.removed)
  }
  @State var names: [String: String] = [:]
  @State private var parents: [String: TaskInfo] = [:]
  @State private var loaded = false
  @State private var completed = Set<String>()
  @State private var inactive = Set<String>()
  func labels(_ blocks: [Block]) async throws {
    struct Sub: Decodable { let subtask: Item; let taskId: String }
    var fetched: [String: TaskInfo] = [:]
    for id in Set(blocks.map(\.subtaskId)) {
      do {
        let sub: Sub = try await api.request("subtasks/\(id)")
        if today {
          if fetched[sub.taskId] == nil { fetched[sub.taskId] = try await api.request("tasks/\(sub.taskId)") }
          parents[id] = fetched[sub.taskId]
        }
        if ["done", "cancelled"].contains(sub.subtask.status) { inactive.insert(id) } else { inactive.remove(id) }
        if sub.subtask.status == "done" { completed.insert(id) } else { completed.remove(id) }
        names[id] = sub.subtask.title
      } catch let e as APIError where e.status == 404 {
        inactive.insert(id)
        parents.removeValue(forKey: id)
        names[id] = "Архивная подзадача"
        completed.remove(id)
      }
    }
  }
  func load() async throws {
    do {
      let p: Plan = try await api.request("plans/current")
      current = p
      try await labels(p.blocks)
      try api.savePlan(OfflinePlan(plan: p, names: names, savedAt: Date()))
      try await PlanReminders.shared.update(blocks: p.blocks, names: names, inactive: inactive)
    } catch let e as APIError where e.status == 404 {
      current = nil
      PlanReminders.shared.clear()
      api.clearPlan()
    }
    do {
      var tasks: [TaskInfo] = []
      while true {
        let page: TaskPage = try await api.request("tasks", query: [URLQueryItem(name: "offset", value: String(tasks.count))])
        tasks += page.items
        if page.items.count < 50 { break }
      }
      try Task.checkCancellation()
      var activeTasks = tasks.filter { $0.dueAt != nil && $0.status != "done" && $0.status != "cancelled" }
      if today {
        let knownParents = Dictionary(parents.values.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        for index in activeTasks.indices {
          let row = activeTasks[index]
          guard let date = row.dueAt.flatMap(instant), Calendar.current.isDateInToday(date) else { continue }
          if let detail = knownParents[row.id], detail.version == row.version {
            activeTasks[index] = detail
          } else {
            do {
              activeTasks[index] = try await api.request("tasks/\(row.id)")
            } catch let error as APIError where error.status == 404 {
              continue
            }
          }
        }
      }
      try Task.checkCancellation()
      datedTasks = activeTasks
      deadlines = datedTasks.compactMap { task in
        guard let date = task.dueAt.flatMap(instant) else { return nil }
        return AgendaEntry(id: task.id, title: task.title, symbol: "flag.fill", start: date, end: date)
      }
    }
    if !today {
      weekly = try await api.request("availability-rules")
      busyIntervals = try await api.request("busy-blocks")
    }
    loaded = true
  }
  @State private var weekly: [WeeklyInterval] = []
  @State private var busyIntervals: [BusyInterval] = []

  @State private var datedTasks: [TaskInfo] = []
  @State private var deadlines: [AgendaEntry] = []
  private var markedDays: Set<Date> {
    let cal = Calendar.current
    var result = Set(deadlines.map { cal.startOfDay(for: $0.start) })
    for block in current?.blocks ?? [] where !inactive.contains(block.subtaskId) || completed.contains(block.subtaskId) {
      guard let start = instant(block.startAt), let end = instant(block.endAt) else { continue }
      var day = cal.startOfDay(for: start)
      while day < end {
        result.insert(day)
        guard let next = cal.date(byAdding: .day, value: 1, to: day) else { break }
        day = next
      }
    }
    return result
  }
  private var dayEntries: [AgendaEntry] {
    guard let day = Calendar.current.dateInterval(of: .day, for: selectedDay) else { return [] }
    let titles = ["work": "Работа", "study": "Учёба", "sport": "Тренировка",
                  "sleep": "Сон", "travel": "Дорога", "busy": "Занятость"]
    var entries = deadlines.filter { $0.start >= day.start && $0.start < day.end }
    func append(_ id: String, _ title: String, _ symbol: String, _ from: Date, _ to: Date) {
      guard from < day.end, to > day.start else { return }
      entries.append(AgendaEntry(id: id, title: title, symbol: symbol,
                                 start: max(from, day.start), end: min(to, day.end)))
    }
    for block in current?.blocks ?? [] where !inactive.contains(block.subtaskId) || completed.contains(block.subtaskId) {
      if let from = instant(block.startAt), let to = instant(block.endAt) {
        append(block.subtaskId + block.startAt, names[block.subtaskId] ?? "Подзадача", "checklist", from, to)
      }
    }
    for block in busyIntervals {
      if let from = instant(block.startAt), let to = instant(block.endAt) {
        append(block.id, titles[block.type] ?? "Занятость", "calendar", from, to)
      }
    }
    for rule in weekly where rule.type != "available" {
      guard let zone = TimeZone(identifier: rule.timezone) else { continue }
      var cal = Calendar(identifier: .gregorian)
      cal.timeZone = zone
      guard var date = cal.date(byAdding: .day, value: -1, to: cal.startOfDay(for: day.start)) else { continue }
      while date < day.end {
        guard let tomorrow = cal.date(byAdding: .day, value: 1, to: date) else { break }
        let endDay = rule.endMinute < rule.startMinute ? tomorrow : date
        if rule.weekdays.contains(cal.component(.weekday, from: date) - 1),
           let from = cal.date(bySettingHour: rule.startMinute / 60, minute: rule.startMinute % 60, second: 0, of: date),
           let to = cal.date(bySettingHour: rule.endMinute / 60, minute: rule.endMinute % 60, second: 0, of: endDay) {
          append(rule.id + String(date.timeIntervalSince1970), titles[rule.type] ?? "Занятость", "calendar", from, to)
        }
        date = tomorrow
      }
    }
    return entries.sorted { ($0.start, $0.id) < ($1.start, $1.id) }
  }
  private var agenda: some View {
    VStack(alignment: .leading, spacing: 3) {
      HStack {
        VStack(alignment: .leading, spacing: 3) {
          Text("Расписание").font(.brand(24)).bold()
          Text(selectedDay.formatted(.dateTime.locale(Locale(identifier: "ru_RU")).weekday(.wide).day().month(.wide)).capitalized)
            .font(.brand(14)).foregroundStyle(.secondary)
        }
        Spacer(minLength: 4)
        AgendaPetGreeting().id(calendarOpened)
        Button { calendarSettings = true } label: {
          Image(systemName: "slider.horizontal.3").frame(width: 44, height: 44).background(.white, in: Circle())
        }.accessibilityLabel("Настройки календаря")
      }
      if loaded && dayEntries.isEmpty {
        HStack(spacing: 14) {
          Image(systemName: "calendar").font(.title2).foregroundStyle(Color(red: 0.37,green: 0.44,blue: 0.23))
          VStack(alignment: .leading, spacing: 4) {
            Text("Свободный день").font(.brand(17)).bold()
            Text("Задач и занятости пока нет").font(.brand(14)).foregroundStyle(.secondary)
          }
          Spacer()
        }.padding(18).background(.white.opacity(0.82), in: RoundedRectangle(cornerRadius: 18))
      }
      VStack(spacing: 0) {
        ForEach(dayEntries) { entry in
          let deadline = entry.symbol == "flag.fill"
          let planned = entry.symbol == "checklist"
          let accent = deadline ? Color(red: 0.63, green: 0.36, blue: 0.28)
            : planned ? PlannerPalette.forest : Color(red: 0.29, green: 0.42, blue: 0.48)
          let kind = deadline ? "Дедлайн" : planned ? "По плану" : "Занятость"
          HStack(alignment: .top, spacing: 10) {
            Text(entry.start, style: .time)
              .font(.brand(13).weight(.bold)).monospacedDigit()
              .frame(minWidth: 42, alignment: .leading).padding(.top, 16)
            Circle().fill(accent).frame(width: 8, height: 8)
              .padding(.top, 20)
              .frame(maxHeight: .infinity, alignment: .top)
              .background { Rectangle().fill(accent.opacity(0.18)).frame(width: 1) }
              .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 6) {
              Label(kind, systemImage: entry.symbol)
                .font(.brand(12).weight(.bold)).foregroundStyle(accent)
              Text(entry.title).font(.brand(17).weight(.bold))
              if !deadline {
                Text(entry.start.formatted(date: .omitted, time: .shortened) + " – "
                     + entry.end.formatted(date: .omitted, time: .shortened))
                  .font(.brand(13)).foregroundStyle(.secondary)
              }
            }.padding(.horizontal, 14).padding(.vertical, 11)
              .frame(maxWidth: .infinity, alignment: .leading)
              .background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 16))
              .padding(.bottom, 8)
          }.fixedSize(horizontal: false, vertical: true)
        }
      }
    }
  }
  private var controls: some View {
    NavigationStack {
      Form {
          NavigationLink {
            AvailabilityEditor(api: api, selectedDay: selectedDay)
          } label: {
            Label("Настроить занятость", systemImage: "calendar.badge.clock")
          }
          Group {
            Button("Экспорт в Apple Calendar") { confirmExport = true }
              .confirmationDialog(
                "Добавить дедлайны с сегодняшнего дня и обновить события утверждённого плана в Apple Calendar?",
                isPresented: $confirmExport
              ) {
                Button("Применить") {
                  Task {
                    await session.perform {
                      syncMessage = "Ожидает синхронизации"
                      do {
                        try await load()
                        let count = try await exportCalendar(api, revision: current?.id, tasks: datedTasks)
                        syncMessage = count == 0 ? "Нет предстоящих событий для экспорта." : "Событий в Apple Calendar: \(count)"
                      } catch {
                        syncMessage = error.localizedDescription
                      }
                    }
                  }
                }
              }
            if !syncMessage.isEmpty { Text(syncMessage) }
          }
          Button("Рассчитать план") {
            Task { await session.perform { try await generate(.plan) } }
          }.buttonStyle(PlannerAction())
          if current != nil {
            DisclosureGroup("Изменилась доступность") {
              DatePicker("Занят с", selection: $busyStart)
              DatePicker("До", selection: $busyEnd)
              if busyEnd <= busyStart { Text("Конец интервала должен быть позже начала.") }
              Button("Предложить перепланирование") {
                Task {
                  await session.perform {
                    try await generate(.disruption(start: busyStart, end: busyEnd))
                  }
                }
              }.disabled(busyEnd <= busyStart)
            }
          }
          if let p = proposal {
            Section("Добавятся") { blocks(p.added) }
            Section("Уберутся") { blocks(p.removed) }
            if p.status == "infeasible" {
              Text("Не удалось разместить \(p.deficitMinutes) мин.")
            } else {
              Button("Утвердить план") {
                Task {
                  await session.perform {
                    current = try await api.request("\(proposalRoute)/\(p.id)/approve", "POST")
                    session.savedAction += 1
                    proposal = nil
                    try await load()
                  }
                }
              }
            }
          }
      }.navigationTitle("Настройки календаря").navigationBarTitleDisplayMode(.inline)
        .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Готово") { calendarSettings = false } } }
    }.presentationDragIndicator(.visible)
  }
  func blocks(_ rows: [Block]) -> some View {
    ForEach(rows, id: \.startAt) { b in
      VStack(alignment: .leading) {
        Text(names[b.subtaskId] ?? b.subtaskId)
        if let start = instant(b.startAt), let end = instant(b.endAt) {
          Text("\(start.formatted()) — \(end.formatted(date:.omitted,time:.shortened))")
        }
      }
    }
  }
  var body: some View {
    NavigationStack {
      Group {
        if today {
          if loaded {
            TodayPage(api: api, datedTasks: datedTasks, blocks: current?.blocks ?? [], names: names, inactive: inactive, completed: completed, parents: parents) { id, minutes in
              guard let parent = parents[id] else { return }
              Task {
                await session.perform {
                  try await session.recordWork(api: api, subtask: id, minutes: minutes, complete: true, version: parent.version, taskID: parent.id)
                  try await load()
                }
              }
            }
          } else { ProgressView() }
        } else {
          ScrollView {
            VStack(alignment: .leading, spacing: 20) {
              WorkStreakCard(api: api, selectedDay: $selectedDay, markedDays: markedDays)
              agenda
            }.padding(.horizontal, 22).padding(.top, 6).padding(.bottom, 30)
          }.onAppear { calendarOpened = UUID() }.sheet(isPresented: $calendarSettings, onDismiss: { Task { await session.perform { try await load() } } }) {
            controls
          }.toolbar(.hidden, for: .navigationBar).background(Color.white.ignoresSafeArea()).tint(.black).preferredColorScheme(.light)
        }
      }.task(id: session.savedAction) {
        do { try await load() }
        catch { if !Task.isCancelled { session.handle(error) } }
      }.refreshable {
        do { try await load() }
        catch { if !Task.isCancelled { session.handle(error) } }
      }
    }
  }
}

private struct AgendaPetGreeting: View {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var revealed = false

  var body: some View {
    Image("AgendaPet").resizable().scaledToFit()
      .frame(width: 174, height: 174)
      .offset(y: revealed || reduceMotion ? 0 : 114)
      .frame(width: 136, height: 114, alignment: .top)
      .clipped()
      .accessibilityHidden(true)
      .task {
        await Task.yield()
        guard !Task.isCancelled else { return }
        withAnimation(reduceMotion ? nil : .spring(duration: 0.36, bounce: 0.24)) {
          revealed = true
        }
      }
  }
}
