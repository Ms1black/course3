import SwiftUI
import UniformTypeIdentifiers

@MainActor final class Session: ObservableObject {
  @Published var client: API?
  @Published var offline: OfflinePlan?
  @Published var busy = false
  @Published var error: String?
  func perform(_ action: @escaping () async throws -> Void) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    do { try await action() } catch {
      if let failure = error as? APIError, failure.status == 401 {
        client?.clearPlan()
        offline = nil
        try? client?.vault.clear()
        client = nil
      }
      if offlineError(error), let snapshot = client?.cachedPlan() {
        offline = snapshot
      } else {
        self.error = error.localizedDescription
      }
    }
  }
}
@main struct YPlannerApp: App {
  @StateObject private var session = Session()
  var body: some Scene { WindowGroup { Root().environmentObject(session) } }
}
struct Root: View {
  @EnvironmentObject var session: Session
  @AppStorage("server") var server = ""
  @State var email = ""
  @State var password = ""
  @State private var setup = false
  var body: some View {
    Group {
      if let api = session.client {
        if let snapshot = session.offline {
          List {
            Text("Без сети · только чтение").font(.headline)
            Text("Сохранено " + snapshot.savedAt.formatted())
            ForEach(snapshot.plan.blocks, id: \.startAt) { b in
              Text(
                (snapshot.names[b.subtaskId] ?? b.subtaskId) + " · "
                  + (instant(b.startAt)?.formatted() ?? b.startAt))
            }
            Button("Проверить соединение") {
              Task {
                await session.perform {
                  let _: RecordID = try await api.request("me")
                  session.offline = nil
                }
              }
            }
          }
        } else {
          TabView {
            Schedule(api: api, today: true).tabItem { Label("Сегодня", systemImage: "sun.max") }
            TaskList(api: api).tabItem { Label("Задачи", systemImage: "list.bullet") }
            Schedule(api: api, today: false).tabItem { Label("Календарь", systemImage: "calendar") }
          }
        }
      } else {
        NavigationStack {
          Form {
            TextField("HTTPS-адрес сервера", text: $server).keyboardType(.URL)
              .textInputAutocapitalization(.never).autocorrectionDisabled()
            TextField("Почта", text: $email).keyboardType(.emailAddress)
              .textInputAutocapitalization(.never).textContentType(.username)
            SecureField(setup ? "Пароль (от 12 символов)" : "Пароль", text: $password)
              .textContentType(setup ? .newPassword : .password)
            Button(setup ? "Создать и войти" : "Войти") {
              Task {
                await session.perform {
                  let api = try API(server)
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
            .disabled(
              server.isEmpty || email.isEmpty || password.isEmpty || (setup && password.count < 12))
            Button(setup ? "Вернуться ко входу" : "Первый запуск") { setup.toggle() }
          }.navigationTitle(setup ? "Создание владельца" : "Вход")
        }
      }
    }.disabled(session.busy).overlay { if session.busy { ProgressView() } }.alert(
      "Ошибка",
      isPresented: Binding(get: { session.error != nil }, set: { if !$0 { session.error = nil } })
    ) {
      Button("Закрыть") { session.error = nil }
    } message: {
      Text(session.error ?? "")
    }.task {
      guard !server.isEmpty, let api = try? API(server), (try? api.vault.read()) != nil else {
        return
      }
      await session.perform {
        do { let _: RecordID = try await api.request("me") } catch {
          guard offlineError(error), let cache = api.cachedPlan() else { throw error }
          session.offline = cache
        }
        session.client = api
      }
    }
  }
}
struct TaskList: View {
  let api: API
  @EnvironmentObject var session: Session
  @State var rows: [TaskInfo] = []
  @State var title = ""
  @State var details = ""
  @State var consent = false
  func load() async throws {
    let page: TaskPage = try await api.request("tasks")
    rows = page.items
    struct Consent: Decodable { let allowed: Bool }
    let value: Consent = try await api.request("consent/ai")
    consent = value.allowed
  }
  var body: some View {
    NavigationStack {
      List {
        Section("Новая задача") {
          TextField("Название", text: $title)
          TextField("Описание", text: $details, axis: .vertical)
          Button("Создать") {
            Task {
              await session.perform {
                let _: TaskInfo = try await api.request(
                  "tasks", "POST", body: ["title": title, "description": details])
                title = ""
                details = ""
                try await load()
              }
            }
          }.disabled(title.isEmpty)
        }
        Section("Задачи") {
          ForEach(rows) { row in NavigationLink(row.title) { Detail(api: api, id: row.id) } }
        }
        Section("Аккаунт") {
          Toggle(
            "Разрешаю отправку текста в GigaChat",
            isOn: Binding(
              get: { consent },
              set: { allowed in
                Task {
                  await session.perform {
                    let _: Empty = try await api.request(
                      "consent/ai", "PUT", body: ["allowed": allowed])
                    consent = allowed
                  }
                }
              }))
          Button("Выйти") {
            Task {
              await session.perform {
                let _: Empty = try await api.request("auth/logout", "POST")
                api.clearPlan()
                try api.vault.clear()
                session.client = nil
              }
            }
          }
        }
      }.navigationTitle("Задачи").task { await session.perform { try await load() } }.refreshable {
        await session.perform { try await load() }
      }
    }
  }
}
struct Detail: View {
  let api: API, id: String
  @EnvironmentObject var session: Session
  @State var task: TaskInfo?
  @State var review: Analysis?
  @State var draft = ""
  @State var doc = ""
  @State var picker = false
  @State private var subtaskTitle = ""
  @State private var estimate = 30
  @State private var selected: String?
  @State private var minutes = 15
  @State private var complete = false
  func load() async throws { task = try await api.request("tasks/\(id)") }
  func show(_ value: Analysis) {
    review = value
    draft = value.draft
  }
  var body: some View {
    Form {
      Text(task?.description ?? "")
      Section("Подзадачи") {
        ForEach(task?.subtasks ?? []) { s in
          Button("\(s.title) · \(s.remainingMinutes) мин") {
            selected = s.id
            minutes = max(1, min(s.remainingMinutes, 15))
            complete = false
          }.disabled(s.status == "done" || s.status == "cancelled")
        }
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
              subtaskTitle = ""
            }
          }
        }.disabled(
          task == nil || subtaskTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
      }
      if let task, let item = task.subtasks?.first(where: { $0.id == selected }) {
        Section("Работа над «\(item.title)»") {
          Stepper("Затрачено: \(minutes) мин", value: $minutes, in: 1...1440)
          Toggle("Завершить подзадачу", isOn: $complete)
          Button("Записать время") {
            Task {
              await session.perform {
                let _: RecordID = try await api.request(
                  "work-logs", "POST",
                  body: ["subtask_id": item.id, "duration_minutes": minutes, "complete": complete],
                  headers: ["If-Match": "\"\(task.version)\""])
                selected = nil
                try await load()
              }
            }
          }
        }
      }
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
      if let r = review {
        Section("Проверка черновика") {
          Text("Подзадачи и оценки в минутах (JSON)")
          TextEditor(text: $draft).frame(minHeight: 100).accessibilityLabel("Черновик подзадач")
          Button("Сохранить правки") {
            Task {
              await session.perform {
                let body = try JSONSerialization.jsonObject(with: Data(draft.utf8))
                show(
                  try await api.request(
                    "analyses/\(r.id)", "PATCH", body: body,
                    headers: ["If-Match": "\"\(r.version)\""]))
              }
            }
          }
          Button(r.status == "approved" ? "Утверждено" : "Утвердить подзадачи") {
            Task {
              await session.perform {
                show(
                  try await api.request(
                    "analyses/\(r.id)/approve", "POST", body: ["task_version": r.taskVersion],
                    headers: ["If-Match": "\"\(r.version)\""]))
                try await load()
              }
            }
          }.disabled(!r.valid || r.draft != draft)
        }.disabled(r.status == "approved")
      }
    }.navigationTitle(task?.title ?? "Задача").task { await session.perform { try await load() } }
      .refreshable {
        await session.perform {
          try await load()
          if let r = review { show(try await api.request("analyses/\(r.id)")) }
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
struct Schedule: View {
  let api: API, today: Bool
  @EnvironmentObject var session: Session
  @State var current: Plan?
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
  func labels(_ blocks: [Block]) async throws {
    struct Sub: Decodable { let subtask: Item }
    for id in Set(blocks.map(\.subtaskId)) where names[id] == nil {
      do {
        let sub: Sub = try await api.request("subtasks/\(id)")
        names[id] = sub.subtask.title
      } catch let e as APIError where e.status == 404 { names[id] = "Архивная подзадача" }
    }
  }
  func load() async throws {
    do {
      let p: Plan = try await api.request("plans/current")
      current = p
      try await labels(p.blocks)
      try api.savePlan(OfflinePlan(plan: p, names: names, savedAt: Date()))
    } catch let e as APIError where e.status == 404 {
      current = nil
      api.clearPlan()
    }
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
      List {
        let rows = (current?.blocks ?? []).filter {
          !today || instant($0.startAt).map(Calendar.current.isDateInToday) == true
        }
        if rows.isEmpty { Text("Запланированных блоков нет.") } else { blocks(rows) }
        if !today {
          if let plan = current {
            Button("Экспорт в Apple Calendar") { confirmExport = true }
              .confirmationDialog(
                "Применить изменения утверждённого плана в Apple Calendar?",
                isPresented: $confirmExport
              ) {
                Button("Применить") {
                  Task {
                    await session.perform {
                      syncMessage = "Ожидает синхронизации"
                      try await exportCalendar(api, revision: plan.id)
                      syncMessage = "Календарь обновлён"
                    }
                  }
                }
              }
            if !syncMessage.isEmpty { Text(syncMessage) }
          }
          Button("Рассчитать план") {
            Task { await session.perform { try await generate(.plan) } }
          }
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
                    proposal = nil
                    try await load()
                  }
                }
              }
            }
          }
        }
      }.navigationTitle(today ? "Сегодня" : "Календарь").task {
        await session.perform { try await load() }
      }.refreshable { await session.perform { try await load() } }
    }
  }
}
