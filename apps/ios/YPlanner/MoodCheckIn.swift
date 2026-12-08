import SwiftUI

private let leaf = Color(red: 0.92, green: 0.95, blue: 0.80)
private let olive = Color(red: 0.43, green: 0.51, blue: 0.16)

private struct Feeling {
  let emoji: String, label: String, phrase: String
  init(_ emoji: String, _ label: String, _ phrase: String) {
    self.emoji = emoji
    self.label = label
    self.phrase = phrase
  }
  static let all = [
    Feeling("😣","досада","досаду"), Feeling("😧","страх","страх"), Feeling("😌","покой","покой"), Feeling("😎","гордость","гордость"),
    Feeling("☺️","счастье","счастье"), Feeling("😐","апатия","апатию"), Feeling("😠","злость","злость"), Feeling("🙁","скука","скуку"),
    Feeling("🤗","радость","радость"), Feeling("😀","оптимизм","оптимизм"), Feeling("👌","нормально","себя нормально"), Feeling("😪","подавлен","подавленность"),
    Feeling("😈","озорство","озорство"), Feeling("😁","восторг","восторг"), Feeling("😰","тревога","тревогу"), Feeling("🤕","стресс","стресс"),
    Feeling("😢","грусть","грусть"), Feeling("😫","усталость","усталость"), Feeling("😳","стыд","стыд"), Feeling("😞","неуверен","неуверенность"),
    Feeling("🙄","зависть","зависть"), Feeling("🤢","плохо","себя плохо"), Feeling("🤗","позитив","позитив")
  ]
}

struct MoodCheckIn: View {
  let finish: (String) -> Void
  @State private var feeling: Feeling?
  @State private var value = 75.0
  @Environment(\.accessibilityReduceMotion) private var reduced
  private let levels = ["Чуть", "Немного", "Средне", "Сильно", "Безумно"]
  var body: some View {
    Group {
      if let feeling {
        GeometryReader { geo in
          let x = geo.size.width / 318
          let y = geo.size.height / 689
          let left = 33*x
          let span = geo.size.width - 2*left
          let knob = left + span * value / 100
          let line = 395*y
          ZStack(alignment: .topLeading) {
            Color.white
            mascot("CheckIn").frame(width: 70*x, height: 102*y).position(x: 159*x, y: 151*y)
            VStack(spacing: 0) {
              Text("Я чувствую")
              Text(feeling.phrase).foregroundStyle(olive)
            }.font(.brand(27*x)).frame(maxWidth: .infinity).position(x: 159*x, y: 253*y)
            Path { path in
              path.move(to: CGPoint(x: 0, y: line))
              path.addLine(to: CGPoint(x: knob-45*x, y: line))
              path.addCurve(to: CGPoint(x: knob, y: line-20*x),
                control1: CGPoint(x: knob-29*x, y: line), control2: CGPoint(x: knob-25*x, y: line-20*x))
              path.addCurve(to: CGPoint(x: knob+45*x, y: line),
                control1: CGPoint(x: knob+25*x, y: line-20*x), control2: CGPoint(x: knob+29*x, y: line))
              path.addLine(to: CGPoint(x: geo.size.width, y: line))
              path.addLine(to: CGPoint(x: geo.size.width, y: geo.size.height))
              path.addLine(to: CGPoint(x: 0, y: geo.size.height))
              path.closeSubpath()
            }.fill(leaf)
            ForEach(levels.indices, id: \.self) { i in
              let selected = Int(value.rounded()) == i*25
              if !selected {
                Text("\(i*25)").font(.brand(11*x)).foregroundStyle(.secondary)
                  .position(x: left + span*CGFloat(i)/4, y: line-22*y)
              }
              Text(levels[i]).font(.brand(10*x)).foregroundStyle(.secondary)
                .position(x: left + span*CGFloat(i)/4, y: line + (selected ? 46 : 17)*y)
            }
            Text("\(Int(value))%").font(.brand(18*x)).foregroundStyle(olive)
              .position(x: knob, y: line-40*y)
            Circle().fill(.white).frame(width: 34*x, height: 34*x)
              .overlay { Image(systemName: "slider.vertical.3").foregroundStyle(leaf) }
              .position(x: knob, y: line+7*y)
            Color.clear.frame(height: 72*y).contentShape(Rectangle())
              .gesture(DragGesture(minimumDistance: 0).onChanged { event in
                value = min(100, max(0, ((event.location.x-left)/span*100).rounded()))
              }).offset(y: line-32*y)
              .sensoryFeedback(.selection, trigger: Int(value))
              .accessibilityElement().accessibilityLabel("Интенсивность").accessibilityValue("\(Int(value)) процентов")
              .accessibilityAdjustableAction { direction in
                value = min(100, max(0, value + (direction == .increment ? 1 : -1)))
              }
            HStack {
              Button("Назад") { self.feeling = nil }
              Spacer()
              Button("Готово") { finish("\(feeling.label.capitalized) · \(Int(value))%") }
            }.foregroundStyle(olive).padding(.horizontal, 24*x).offset(y: 621*y)
          }
        }.ignoresSafeArea()
      } else {
        GeometryReader { geo in
          let scale = geo.size.width / 318
          let diameter = 65 * scale
          let gap = 8 * scale
          ScrollView {
            VStack(alignment: .leading, spacing: 0) {
              Text("Как твое\nсамочувствие?")
                .font(.brand(27 * scale, relativeTo: .title))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.leading, 29 * scale)
                .accessibilityAddTraits(.isHeader)
              VStack(spacing: 7 * scale) {
                ForEach(0..<6) { row in
                  HStack(spacing: gap) {
                    ForEach(row * 4..<min(row * 4 + 4, Feeling.all.count), id: \.self) { index in
                      let item = Feeling.all[index]
                      Button { feeling = item } label: {
                        VStack(spacing: 2 * scale) {
                          Image("Mood" + String(index)).resizable().scaledToFit()
                            .frame(width: 24.5 * scale, height: 24.5 * scale)
                          Text(item.label).font(.brand(8.5 * scale)).foregroundStyle(Color(white: 0.33))
                        }
                        .frame(width: diameter, height: diameter)
                        .background(Color(red: 235/255, green: 242/255, blue: 204/255), in: Circle())
                      }.buttonStyle(.plain).accessibilityLabel(item.label)
                    }
                  }
                }
              }.frame(maxWidth: .infinity).padding(.top, 38 * scale)
            }.padding(.top, max(0, (geo.size.height + geo.safeAreaInsets.top + geo.safeAreaInsets.bottom) * 0.108 - geo.safeAreaInsets.top))
              .padding(.bottom, 16)
          }.scrollBounceBehavior(.basedOnSize)
        }
      }
    }.preferredColorScheme(.light).animation(reduced ? nil : .easeInOut(duration: 0.3), value: feeling?.label)
  }
}
