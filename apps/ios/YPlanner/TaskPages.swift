import SwiftUI
import UniformTypeIdentifiers

enum TaskKind: String, CaseIterable {
  case study, work, home, health, hobby, personal
  var label: String {
    switch self { case .study: "Учёба"; case .work: "Работа"; case .home: "Дом"; case .health: "Здоровье"; case .hobby: "Хобби"; case .personal: "Личное" }
  }
  var pickerIconSize: CGSize {
    switch self {
    case .study: CGSize(width: 28, height: 20)
    case .work: CGSize(width: 23, height: 21)
    case .home: CGSize(width: 22, height: 22)
    case .health: CGSize(width: 22, height: 21)
    case .hobby: CGSize(width: 27, height: 20)
    case .personal: CGSize(width: 21, height: 25)
    }
  }
  var icon: String {
    switch self { case .study: "graduationcap"; case .work: "briefcase"; case .home: "house"; case .health: "heart"; case .hobby: "gamecontroller"; case .personal: "figure.walk" }
  }
}

let dayLeaf = Color(red: 0.92, green: 0.95, blue: 0.81)
let taskPaper = Color(white: 0.955)
func taskDuration(_ minutes: Int) -> String {
  if minutes < 60 { return "\(minutes) мин" }
  let hours = "\(minutes / 60) ч"
  return minutes % 60 == 0 ? hours : hours + " \(minutes % 60) мин"
}

struct TaskList: View {
  @State private var petEntrance = Date()
  let api: API
  @EnvironmentObject var session: Session
  @State private var rows: [TaskInfo] = []
  @State private var filter: TaskKind?
  @State private var selectedTask: String?
  @State private var creating = false
  @State private var deleting: TaskInfo?
  @State private var removing: Set<String> = []
  @State private var revision = 0
  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  private var visibleRows: [TaskInfo] {
    rows.filter { !removing.contains($0.id) && (filter == nil || $0.category == filter?.rawValue) }
      .sorted { ($0.dueAt.flatMap(instant) ?? .distantFuture, $0.id) < ($1.dueAt.flatMap(instant) ?? .distantFuture, $1.id) }
  }
  private func taskDay(_ task: TaskInfo) -> Date? {
    task.dueAt.flatMap(instant).map { Calendar.current.startOfDay(for: $0) }
  }

  private func dateBadge(_ date: Date?) -> some View {
    Text(date?.formatted(.dateTime.locale(Locale(identifier: "ru_RU")).day().month(.wide)) ?? "Без даты")
      .font(.brand(13).weight(.bold)).foregroundStyle(PlannerPalette.forest)
      .padding(.horizontal, 12).padding(.vertical, 6)
      .background(dayLeaf, in: Capsule())
      .accessibilityAddTraits(.isHeader)
  }

  private func remove(_ row: TaskInfo, discard: Bool) {
    guard !removing.contains(row.id) else { return }
    let animation: Animation? = reducedMotion ? nil : .easeInOut(duration: 0.22)
    withAnimation(animation) { _ = removing.insert(row.id) }
    Task {
      do {
        let path = "tasks/\(row.id)" + (discard ? "/discard" : "")
        let _: Empty = try await api.request(path, discard ? "POST" : "DELETE", headers: ["If-Match": "\"\(row.version)\""])
        session.savedAction += 1
        revision += 1
        rows.removeAll { $0.id == row.id }
        removing.remove(row.id)
        for step in row.subtasks ?? [] { await PlanReminders.shared.cancel(subtask: step.id) }
        await removeFinishedCalendarEvents(api, taskID: row.id)
      } catch {
        withAnimation(animation) { _ = removing.remove(row.id) }
        if session.client === api { session.handle(error) }
      }
    }
  }
  private func load() async throws {
    let startingRevision = revision
    let page: TaskPage = try await api.request("tasks")
    var details: [TaskInfo] = []
    for item in page.items { details.append(try await api.request("tasks/\(item.id)")) }
    if !Task.isCancelled && revision == startingRevision { rows = details }
  }
  var body: some View {
    NavigationStack {
      List {
        VStack(spacing: 18) {
          Text("Список задач").font(.brand(24).weight(.bold))
            .accessibilityAddTraits(.isHeader)
          Button { creating = true } label: {
            Label("Новая задача", systemImage: "plus")
              .font(.brand(16).weight(.bold))
              .padding(.horizontal, 22).frame(minHeight: 46)
              .foregroundStyle(PlannerPalette.forest)
              .background(dayLeaf, in: RoundedRectangle(cornerRadius: 16))
          }
          ScrollView(.horizontal) {
            HStack(spacing: 6) {
              filterButton(nil)
              ForEach(TaskKind.allCases, id: \.self) { filterButton($0) }
            }.padding(.horizontal, 8)
          }.scrollIndicators(.hidden)
          if let first = visibleRows.first {
            dateBadge(taskDay(first))
          }
        }.frame(maxWidth: .infinity).padding(.top, 12).padding(.bottom, 4)
          .listRowInsets(EdgeInsets()).listRowSeparator(.hidden).buttonStyle(.plain)
        Group {
            ForEach(Array(visibleRows.enumerated()), id: \.element.id) { index, row in
              let petSide = petAlignment(at: index)
              if index > 0 && taskDay(row) != taskDay(visibleRows[index - 1]) {
                ZStack {
                  Path { path in
                    path.move(to: .zero)
                    path.addLine(to: CGPoint(x: 1000, y: 0))
                  }.stroke(Color.secondary.opacity(0.35), style: StrokeStyle(lineWidth: 1, dash: [4, 5]))
                    .frame(height: 1).clipped().accessibilityHidden(true)
                  dateBadge(taskDay(row))
                }
              }
              Button { selectedTask = row.id } label: { taskButton(row, index: index, petSide: petSide) }
                .buttonStyle(TaskPathPress())
                .accessibilityLabel(row.title)
                .accessibilityValue(isOverdue(row) ? "Просрочена" : "")
                .overlay(alignment: petSide ?? .leading) {
                  if let petSide {
                    TypingTaskPet(entrance: petEntrance)
                      .scaleEffect(x: petSide == .trailing ? -0.78 : 0.78, y: 0.78)
                      .frame(width: 111, height: 78)
                      .allowsHitTesting(false)
                  }
                }
                .listRowBackground(Color.clear)
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                  Button { deleting = row } label: { Label("Удалить", systemImage: "trash") }.tint(.red)
                  Button { remove(row, discard: false) } label: { Label("В архив", systemImage: "archivebox") }.tint(Color(red: 0.46, green: 0.53, blue: 0.31))
                }
            }
            if visibleRows.isEmpty && removing.isEmpty {
              VStack(spacing: 18) {
                TypingTaskPet(entrance: petEntrance, animated: false).saturation(0)
                Text("Пока нет задач").font(.brand(13)).foregroundStyle(.secondary)
                  .multilineTextAlignment(.center)
              }.frame(maxWidth: .infinity).padding(.top, 70)
            }
        }.listRowInsets(EdgeInsets(top: 13, leading: 22, bottom: 7, trailing: 22)).listRowSeparator(.hidden)
      }.listStyle(.plain).scrollContentBackground(.hidden)
        .background(Color.white.ignoresSafeArea()).sensoryFeedback(.selection, trigger: filter)
        .alert("Удалить задачу?", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }), presenting: deleting) { row in
          Button("Удалить", role: .destructive) { remove(row, discard: true) }
          Button("Отмена", role: .cancel) {}
        } message: { _ in Text("Восстановить её из архива будет невозможно.") }
        .toolbar(.hidden, for: .navigationBar)
        .navigationDestination(item: $selectedTask) { Detail(api: api, id: $0) }
        .navigationDestination(isPresented: $creating) { TaskCreator(api: api) }
        .task(id: session.savedAction) {
          do { try await load() }
          catch { if !Task.isCancelled { session.handle(error) } }
        }
        .onChange(of: creating) { _, shown in
          if !shown { Task { await session.perform { try await load() } } }
        }.refreshable { await session.perform { try await load() } }
    }.onAppear { petEntrance = .now }.tint(.black).preferredColorScheme(.light)
  }
  private func filterButton(_ kind: TaskKind?) -> some View {
    Button(kind?.label ?? "Все") { withAnimation(reducedMotion ? nil : .smooth(duration: 0.22)) { filter = kind } }.font(.brand(12).weight(.bold))
      .padding(.horizontal, 24).frame(minHeight: 35)
      .foregroundStyle(filter == kind ? .white : .black)
      .background(filter == kind ? Color.black : Color(white: 0.95), in: Capsule())
      .accessibilityAddTraits(filter == kind ? .isSelected : [])
  }
  private func petAlignment(at index: Int) -> Alignment? {
    guard index == min(2, visibleRows.count - 1) || index % 3 == 2 else { return nil }
    return (index / 3).isMultiple(of: 2) ? .leading : .trailing
  }

  private func isOverdue(_ task: TaskInfo) -> Bool {
    !task.isFinishedForCalendar && (task.dueAt.flatMap(instant).map { $0 < Date() } ?? false)
  }

  private func taskButton(_ row: TaskInfo, index: Int, petSide: Alignment?) -> some View {
    let kind = TaskKind(rawValue: row.category ?? "")
    let steps = (row.subtasks ?? []).filter { $0.status != "cancelled" }
    let finished = steps.filter { $0.status == "done" }.count
    let overdue = isOverdue(row)
    let overdueFace = Color(red: 0.79, green: 0.32, blue: 0.34)
    let green = Color(red: 0.59, green: 0.66, blue: 0.42)
    let stops: [CGFloat] = [0.30, 0.48, 0.64, 0.55, 0.36, 0.21]
    let stop = stops[index % stops.count]
    return GeometryReader { geo in
      let adjustedStop = petSide == .leading ? max(stop, 0.62) : petSide == .trailing ? min(stop, 0.36) : stop
      let x = geo.size.width * adjustedStop
      ZStack(alignment: .topLeading) {
        ZStack {
          if finished < steps.count {
            Canvas { context, size in
              let center = CGPoint(x: size.width / 2, y: size.height / 2)
              let rx = center.x - 2, ry = center.y - 2
              let ellipse = CGAffineTransform(a: rx, b: 0, c: 0, d: ry, tx: center.x, ty: center.y)
              let angle = 360 / Double(steps.count)
              let gap = min(7, angle * 0.17)
              let thickness = min(4, ry * angle * .pi / 180 * 0.18)
              for (index, step) in steps.enumerated() {
                let start = -90 + Double(index) * angle
                var arc = Path()
                arc.addArc(center: .zero, radius: 1, startAngle: .degrees(start + gap),
                           endAngle: .degrees(start + angle - gap), clockwise: false, transform: ellipse)
                context.stroke(arc, with: .color(step.status == "done" ? (overdue ? overdueFace : green) : Color(white: 0.77)),
                               style: StrokeStyle(lineWidth: thickness, lineCap: .round))
              }
            }.frame(width: 76, height: 71).offset(y: 2.5).accessibilityHidden(true)
          }
          Ellipse().fill(overdue ? Color(red: 0.64, green: 0.21, blue: 0.24) : finished > 0 ? Color(red: 0.44, green: 0.50, blue: 0.31) : Color(white: 0.53))
            .frame(width: 58, height: 48).offset(y: 5)
          Ellipse().fill(overdue ? overdueFace : finished > 0 ? green : Color(white: 0.65)).frame(width: 58, height: 48)
          Image(systemName: kind?.icon ?? "checklist").font(.system(size: 23, weight: .semibold))
            .foregroundStyle(.white)
        }.position(x: x, y: 39)

      }
    }.frame(height: 78).contentShape(Rectangle())
  }
}

private struct TaskPathPress: ButtonStyle {
  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  func makeBody(configuration: Configuration) -> some View {
    configuration.label.offset(y: configuration.isPressed && !reducedMotion ? 3 : 0)
      .opacity(configuration.isPressed ? 0.83 : 1)
      .animation(reducedMotion ? nil : .easeOut(duration: 0.12), value: configuration.isPressed)
  }
}

struct TaskCreator: View {
  let api: API
  @EnvironmentObject var session: Session
  @Environment(\.dismiss) var dismiss
  @State private var title = ""
  @State private var details = ""
  @Namespace private var categoryPositions
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var kind = TaskKind.study
  @State private var daily = false
  @State private var days = 7
  @State private var deadline = Date().addingTimeInterval(86400)
  @State private var picking = false
  @State private var file: URL?
  @State private var createdId: String?
  @State private var documentID: String?
  @State private var analysisID: String?
  @State private var review: Analysis?
  @State private var showingReview = false
  @State private var submitting = false
  @State private var submissionMessage: String?
  var body: some View {
    ScrollView {
      VStack(alignment:.leading, spacing:26) {
        HStack {
          Button { dismiss() } label: { Image(systemName:"arrow.left").frame(width:38,height:38).background(.white,in:Circle()) }.accessibilityLabel("Назад")
          Spacer()
          TextField("Новая задача", text:$title).font(.brand(23)).multilineTextAlignment(.center)
            .disabled(createdId != nil)
          Image(systemName:"square.and.pencil").accessibilityHidden(true)
          Spacer()
        }
        Toggle("Повторять каждый день", isOn: $daily).disabled(createdId != nil || file != nil)
        if daily { Stepper("Количество дней: \(days)", value: $days, in: 2...366) }
        DatePicker(daily ? "Первый раз" : "Дедлайн:", selection:$deadline).font(.brand(14)).disabled(createdId != nil)
        HStack(spacing:0) {
          ForEach(TaskKind.allCases,id:\.self) { item in
            Button {
              withAnimation(reduceMotion ? nil : .smooth(duration: 0.3)) { kind = item }
            } label: {
              VStack(spacing: 1) {
                Image(systemName: item.icon)
                  .resizable().scaledToFit()
                  .frame(width: item.pickerIconSize.width, height: item.pickerIconSize.height)
                  .scaleEffect(0.75)
                  .frame(width: 28, height: 20)
                Text(item.label).font(.brand(9)).lineLimit(1).minimumScaleFactor(0.8)
              }
                .frame(maxWidth:.infinity,minHeight:44)
                .contentShape(Rectangle())
                .matchedGeometryEffect(id: item, in: categoryPositions)
                .foregroundStyle(kind == item ? .white : .black)
            }.buttonStyle(.plain)
              .accessibilityAddTraits(kind == item ? .isSelected : [])
          }
        }.background {
          Capsule().fill(Color(red: 0.64, green: 0.68, blue: 0.50))
            .matchedGeometryEffect(id: kind, in: categoryPositions, isSource: false)
            .allowsHitTesting(false)
        }.padding(3).background(.white,in:Capsule()).padding(.horizontal, -16).disabled(createdId != nil)
        Button {} label: {
          HStack(spacing: 12) {
            Image(systemName: "square").foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 4) {
              Text("Конфиденциальность").font(.brand(16))
              Text("Скоро будет доступно").font(.brand(12)).foregroundStyle(.secondary)
            }
            Spacer()
          }.padding(16).background(.white, in: RoundedRectangle(cornerRadius: 18))
        }.buttonStyle(.plain).disabled(true)
        VStack(alignment:.leading,spacing:14) {
          TextField("Что требуется сделать?", text: $details,
                    prompt: Text("Что требуется сделать?").foregroundStyle(Color(white: 0.52)), axis: .vertical)
            .font(.brand(17)).lineLimit(3...8).disabled(createdId != nil)
            .background(alignment: .topLeading) {
              if details.isEmpty {
                Text("Опиши задачу или прикрепи методические указания…")
                  .font(.brand(14)).foregroundStyle(.tertiary).padding(.top, 28)
                  .accessibilityHidden(true).allowsHitTesting(false)
              }
            }
          if let file {
            HStack(spacing: 12) {
              Image(systemName: "doc.richtext").font(.title2).foregroundStyle(.black)
                .frame(width: 40, height: 48).background(dayLeaf, in: RoundedRectangle(cornerRadius: 9))
              VStack(alignment: .leading, spacing: 3) {
                Text(file.lastPathComponent).lineLimit(2).font(.brand(15))
                Text("PDF-документ").foregroundStyle(.secondary).font(.brand(12))
              }
              Spacer()
              Button { self.file = nil; documentID = nil } label: {
                Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary).frame(width: 44, height: 44)
              }.accessibilityLabel("Убрать прикреплённый PDF")
            }.padding(10).background(taskPaper, in: RoundedRectangle(cornerRadius: 14))
          }
          if let submissionMessage {
            Text(submissionMessage).font(.brand(14)).foregroundStyle(.secondary)
            if createdId != nil {
              Button("Готово") { dismiss() }
            }
          }
          HStack {
            Button { picking = true } label: { Image(systemName:"paperclip").frame(width:44,height:44).background(taskPaper,in:Circle()) }.accessibilityLabel("Прикрепить PDF").disabled(daily)
            Spacer()
            Button { submit() } label: { Image(systemName:"paperplane").foregroundStyle(.white).frame(width:44,height:44).background(Color(red:0.61,green:0.66,blue:0.46),in:Circle()) }
              .disabled(title.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty && details.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty && file == nil).accessibilityLabel("Создать задачу")
          }.padding(.top,24)
        }.padding(20).background(.white,in:RoundedRectangle(cornerRadius:30))
      }.padding(22)
    }.background(dayLeaf.ignoresSafeArea()).toolbar(.hidden,for:.navigationBar)
      .sensoryFeedback(.selection, trigger: kind)
      .toolbar(.hidden,for:.tabBar).fileImporter(isPresented:$picking,allowedContentTypes:[.pdf]) { result in
        if case .success(let url) = result { file = url; documentID = nil }
      }
      .disabled(submitting)
      .sheet(isPresented: $showingReview, onDismiss: { dismiss() }) {
        if let id = createdId, let review {
          NavigationStack {
            Detail(api: api, id: id, review: review, doc: documentID ?? "")
          }
        }
      }
  }
  private func submit() {
    guard !submitting else { return }
    let typed = title.trimmingCharacters(in: .whitespacesAndNewlines)
    let description = details.trimmingCharacters(in: .whitespacesAndNewlines)
    let fallback = description.split(separator: "\n").first.map(String.init)
      ?? file?.deletingPathExtension().lastPathComponent ?? ""
    let taskTitle = typed.isEmpty ? String(fallback.prefix(100)) : typed
    guard !taskTitle.isEmpty, taskTitle.unicodeScalars.count <= 500,
          description.unicodeScalars.count <= 10_000 else {
      submissionMessage = "Укажи название до 500 символов и описание до 10 000 символов."
      return
    }

    submitting = true
    submissionMessage = nil
    Task {
      defer { submitting = false }
      do {
        let id: String
        if let createdId {
          id = createdId
        } else {
          var body: [String: Any] = [
            "title": taskTitle, "description": description, "category": kind.rawValue,
            "due_at": ISO8601DateFormatter().string(from: deadline),
          ]
          if daily {
            body["daily_count"] = days
            body["timezone"] = TimeZone.current.identifier
          }
          let row: TaskInfo = try await api.request("tasks", "POST", body: body)
          createdId = row.id
          session.savedAction += 1
          id = row.id
        }

        if let file, documentID == nil {
          do { documentID = try await api.upload(file, task: id) }
          catch {
            submissionMessage = "Задача сохранена. PDF не прикрепился. Можно повторить или нажать «Готово»."
            return
          }
        }
        guard !daily else { dismiss(); return }
        let consent: Consent = try await api.request("consent/ai")
        guard consent.allowed else {
          dismiss()
          return
        }
        if analysisID == nil {
          let record: RecordID = try await api.request("tasks/\(id)/analyses", "POST",
            body: documentID.map { ["document_id": $0] } ?? [:])
          analysisID = record.id
        }
        if let analysisID {
          review = try await api.request("analyses/\(analysisID)")
          showingReview = true
        }
      } catch {
        if createdId != nil {
          submissionMessage = "Задача сохранена. Предложения GigaChat пока недоступны. Можно повторить или нажать «Готово»."
        } else if (error as? APIError)?.status == 401 {
          submissionMessage = "Сессия истекла. Чтобы сохранить задачу, нужно снова войти."
        } else if offlineError(error) {
          submissionMessage = "Нет связи с сервером. Введённые данные остались в форме."
        } else {
          submissionMessage = "Сохранение не подтверждено. Введённые данные остались в форме."
        }
      }
    }
  }
}

private struct TypingTaskPet: View {
  let entrance: Date
  var animated = true
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @Environment(\.scenePhase) private var scenePhase

  var body: some View {
    let still = reduceMotion || !animated
    TimelineView(.animation(minimumInterval: 1.0 / 30, paused: still || scenePhase != .active)) { context in
      let time = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1.2)
      let progress = still ? 1 : min(1, max(0, context.date.timeIntervalSince(entrance) / 0.45))
      let reveal = 1 - pow(1 - progress, 3)
      let tap = still ? 0 : pow(max(0, sin(time * 5 * .pi)), 2)
      ZStack {
        Image("TasksPetLaptop").resizable().scaledToFit()
          .frame(width: 142, height: 142)
        Image("TasksPetPaw").resizable().scaledToFit()
          .frame(width: 64)
          .rotationEffect(.degrees(-9 + 12 * tap), anchor: .leading)
          .position(x: 53 + tap * 2, y: 92 + tap * 6.6)
      }.frame(width: 142, height: 142)
        .offset(y: 32 * (1 - reveal))
        .opacity(reveal)
    }.accessibilityHidden(true).allowsHitTesting(false)
  }
}
