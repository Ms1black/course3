import SwiftUI

struct TodayPage: View {
  let api: API
  let datedTasks: [TaskInfo]
  @EnvironmentObject var session: Session
  let blocks: [Block]
  let names: [String: String]
  let inactive: Set<String>
  let completed: Set<String>
  let parents: [String: TaskInfo]
  let complete: (String, Int) -> Void
  @State private var selection: Entry?
  @State private var worked = 1
  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  private let ink = Color(red: 0.32, green: 0.35, blue: 0.23)
  private let leaf = Color(red: 0.92, green: 0.95, blue: 0.80)

  private struct Entry: Identifiable {
    let subtask: String
    let start, end: Date
    var id: String { subtask + ":" + String(start.timeIntervalSinceReferenceDate) }
  }

  var body: some View {
    TimelineView(.periodic(from: .now, by: 60)) { clock in
      let day = Calendar.current.dateInterval(of: .day, for: clock.date)
      let entries = blocks.compactMap { block -> Entry? in
        guard let day, let start = instant(block.startAt), let end = instant(block.endAt),
          start < day.end, end > day.start, end > start else { return nil }
        return Entry(subtask: block.subtaskId, start: max(start, day.start), end: min(end, day.end))
      }.sorted { $0.start < $1.start }
      let pending = entries.filter { !inactive.contains($0.subtask) }
      let plannedParents = Set(entries.compactMap { parents[$0.subtask]?.id })
      let due = datedTasks.filter { task in
        guard let date = task.dueAt.flatMap(instant) else { return false }
        return day?.contains(date) == true && !plannedParents.contains(task.id)
      }.sorted { ($0.dueAt ?? "") < ($1.dueAt ?? "") }
      let scheduled = entries.filter { !inactive.contains($0.subtask) || completed.contains($0.subtask) }
      let plannedBySubtask = Dictionary(grouping: scheduled, by: \.subtask).mapValues { sessions in
        sessions.reduce(0.0) { $0 + $1.end.timeIntervalSince($1.start) / 60 }
      }
      let plannedMinutes = plannedBySubtask.values.reduce(0, +)
      let futureBySubtask = Dictionary(grouping: blocks, by: \.subtaskId).mapValues { sessions in
        sessions.reduce(0.0) { total, block in
          guard let day, let start = instant(block.startAt), let end = instant(block.endAt) else { return total }
          return total + max(0, end.timeIntervalSince(max(start, day.end)) / 60)
        }
      }
      let remainingMinutes = plannedBySubtask.reduce(0.0) { sum, pair in
        let (id, planned) = pair
        if completed.contains(id) { return sum }
        guard let remaining = parents[id]?.subtasks?.first(where: { $0.id == id })?.remainingMinutes else {
          return sum + planned
        }
        let futureMinutes = futureBySubtask[id, default: 0]
        return sum + max(0, Double(remaining) - futureMinutes)
      }
      let minutes = Int(remainingMinutes.rounded(.up))
      let fraction = plannedMinutes > 0 ? max(0, 1 - remainingMinutes / plannedMinutes) : (due.isEmpty ? 1.0 : 0.0)
      let hasUnscheduledTasks = pending.isEmpty && !due.isEmpty
      GeometryReader { viewport in
      ScrollView {
        VStack(spacing: 0) {
          VStack(alignment: .leading, spacing: 9) {
            Text("Сегодня").font(.brand(38)).bold()
            Text(clock.date.formatted(.dateTime.locale(Locale(identifier:"ru_RU")).weekday(.abbreviated).day().month(.wide)).capitalized(with: Locale(identifier:"ru_RU")))
              .font(.brand(17))
          }.foregroundStyle(ink).padding(.leading,24).frame(maxWidth:.infinity,alignment:.leading)
            .frame(minHeight: 204).padding(.top, viewport.safeAreaInsets.top).background(alignment:.bottomTrailing) {
              TodayPetGreeting().padding(.trailing, 6)
            }.background(LinearGradient(colors: [leaf, PlannerPalette.lime], startPoint: .topLeading, endPoint: .bottomTrailing)).clipShape(UnevenRoundedRectangle(bottomLeadingRadius:28,bottomTrailingRadius:28))
          VStack(spacing:12) {
            HStack(alignment:.firstTextBaseline) {
              Text(hasUnscheduledTasks ? "Задачи без времени в плане" : pending.isEmpty ? "Всё на сегодня" : "Осталось по плану").font(.brand(13))
              Spacer()
              Text(hasUnscheduledTasks ? "—" : taskDuration(minutes)).font(.brand(34)).contentTransition(reducedMotion ? .identity : .numericText())
            }
            GeometryReader { geo in
              Capsule().fill(ink.opacity(0.13)).overlay(alignment:.leading) {
                Capsule().fill(Color(red: 0.53, green: 0.60, blue: 0.32)).frame(width:geo.size.width*fraction)
              }
            }.frame(height:6)
          }.animation(reducedMotion ? nil : .smooth(duration: 0.35), value: minutes).animation(reducedMotion ? nil : .smooth(duration: 0.35), value: fraction).foregroundStyle(ink).padding(20).background(Color(red: 0.96, green: 0.96, blue: 0.89), in: RoundedRectangle(cornerRadius: 22)).padding(.horizontal, 22).padding(.vertical, 22)
          ForEach(due) { task in
            HStack {
              NavigationLink { Detail(api: api, id: task.id) } label: {
                VStack(alignment: .leading, spacing: 5) {
                  Text(task.title).font(.brand(17)).bold()
                  if let date = task.dueAt.flatMap(instant) { Text(date, style: .time).font(.brand(14)) }
                }.frame(maxWidth: .infinity, alignment: .leading)
              }
              if let subtasks = task.subtasks,
                 subtasks.allSatisfy({ $0.status == "done" || $0.status == "cancelled" }) {
                Button {
                  Task { await session.perform {
                    _ = try await session.completeTask(task, api: api)
                  } }
                } label: { Image(systemName: "checkmark").frame(width:44,height:44).background(.white,in:Circle()) }
                .accessibilityLabel("Завершить задачу")
              } else {
                NavigationLink { Detail(api: api, id: task.id) } label: {
                  Image(systemName: "checklist").frame(width:44,height:44).background(.white,in:Circle())
                }.accessibilityLabel("Открыть подзадачи")
              }
            }.buttonStyle(.plain).padding(14).background(PlannerPalette.paper,in:RoundedRectangle(cornerRadius:22)).padding(.horizontal,22).padding(.bottom,12)
          }
          if pending.isEmpty && due.isEmpty {
            VStack(spacing:18) {
              Image("DayFinished").resizable().scaledToFit().frame(height:142).saturation(0).accessibilityHidden(true)
              Text("Задач на сегодня больше нет").multilineTextAlignment(.center).font(.brand(13)).foregroundStyle(.secondary)
            }.padding(.top,32)
          } else {
            ForEach(pending) { entry in
              let parent = parents[entry.subtask]
              VStack(spacing:9) {
                HStack {
                  VStack(alignment:.leading) {
                    Text(parent?.title ?? names[entry.subtask] ?? "Задача").font(.brand(17)).bold()
                    if let items = parent?.subtasks, items.count > 1 {
                      Text("\(items.filter { $0.status == "done" }.count) из \(items.count) подзадач").font(.brand(13))
                    }
                  }
                  Spacer()
                  Image(systemName:TaskKind(rawValue:parent?.category ?? "")?.icon ?? "checklist").font(.largeTitle).foregroundStyle(.tertiary)
                }.padding(12)
                Text(entry.start.formatted(date:.omitted,time:.shortened) + " – " + entry.end.formatted(date:.omitted,time:.shortened)).font(.brand(12))
                HStack {
                  Text(names[entry.subtask] ?? "Подзадача")
                  Spacer()
                  Button {
                    worked = max(1,min(1440,Int(entry.end.timeIntervalSince(entry.start)/60)))
                    selection = entry
                  } label: {
                    Image(systemName:"checkmark").frame(width:40,height:40).background(.white,in:Circle())
                  }.accessibilityLabel("Завершить подзадачу")
                }.padding(12)
              }.foregroundStyle(PlannerPalette.forest).padding(8).background(PlannerPalette.paper, in: RoundedRectangle(cornerRadius:22)).padding(.horizontal,22).padding(.bottom,16)
            }
          }
        }.padding(.bottom,24)
      }
      .background(Color.white)
      .ignoresSafeArea(edges: .top)
      }
    }.preferredColorScheme(.light).toolbar(.hidden,for:.navigationBar)
      .sheet(item:$selection) { entry in
        VStack(alignment:.leading,spacing:18) {
          Text(names[entry.subtask] ?? "Подзадача").font(.brand(22))
          Stepper("Затрачено: \(worked) мин",value:$worked,in:1...1440)
          Button("Завершить") { selection = nil; complete(entry.subtask,worked) }.buttonStyle(PlannerAction())
        }.padding(24).presentationDetents([.height(220)])
      }
  }
}

private struct TodayPetGreeting: View {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @Environment(\.scenePhase) private var scenePhase

  var body: some View {
    TimelineView(.animation(minimumInterval: 1.0 / 30, paused: reduceMotion || scenePhase != .active)) { context in
      let period = 2.8
      let phase = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: period)
      let tilt = reduceMotion ? 0 : 5 * sin(2 * .pi * phase / period)
      ZStack(alignment: .top) {
        Image("TodayPetBody").resizable().scaledToFit()
          .frame(width: 157).offset(y: 103)
        Image("TodayPetHead").resizable().scaledToFit()
          .frame(width: 165)
          .rotationEffect(.degrees(tilt), anchor: UnitPoint(x: 0.5, y: 0.94))
          .offset(x: tilt * 0.16, y: -2 + abs(tilt) * 0.18)
      }.frame(width: 180, height: 192, alignment: .top)
    }.accessibilityHidden(true)
  }
}
