import SwiftUI

extension Font {
  static func brand(_ size: CGFloat, relativeTo style: TextStyle = .body) -> Font {
    .custom("TikTokSans-Regular", size: size, relativeTo: style)
  }
}

private let lime = PlannerPalette.lime

func mascot(_ pose: String) -> some View {
  Image("Mascot" + pose, bundle: .main).renderingMode(.original)
    .resizable().scaledToFit().accessibilityHidden(true)
}

private struct MascotMotion: ViewModifier {
  @Environment(\.accessibilityReduceMotion) private var reduced
  let tilt: Double
  func body(content: Content) -> some View {
    if reduced {
      content
    } else {
      content.phaseAnimator([false, true]) { view, inhale in
        view.scaleEffect(inhale ? 1.018 : 1, anchor: .bottom)
          .rotationEffect(.degrees(inhale ? tilt : 0), anchor: .bottom)
          .offset(y: inhale ? -3 : 0)
      } animation: { _ in .easeInOut(duration: 1.65) }
    }
  }
}

struct MascotSplash: View {
  @Environment(\.accessibilityReduceMotion) private var reduced
  @State private var index = 0
  private static let frameInterval: Duration = .milliseconds(450)
  static let playbackDuration = frameInterval * frames.count
  private static let frames = ["Front", "Turn", "Side", "Back", "TurnRight"]
  var body: some View {
    ZStack {
      Color(red: 0.98, green: 1, blue: 0.83).ignoresSafeArea()
      mascot(Self.frames[index]).frame(height: 272)
    }.accessibilityElement(children: .ignore).accessibilityLabel("Загрузка")
      .task(id: reduced) {
        guard !reduced else { return }
        while !Task.isCancelled {
          do { try await Task.sleep(for: Self.frameInterval) } catch { return }
          index = (index + 1) % Self.frames.count
        }
      }
  }
}

struct WelcomeReplay: View {
  let finish: () -> Void
  @State private var showingSplash = true

  var body: some View {
    Group {
      if showingSplash { MascotSplash() }
      else { WelcomeSlides(finish: finish) }
    }.preferredColorScheme(.light).task {
      do { try await Task.sleep(for: MascotSplash.playbackDuration) } catch { return }
      showingSplash = false
    }
  }
}

struct WelcomeSlides: View {
  let finish: () -> Void
  @State private var page = 0
  @Environment(\.accessibilityReduceMotion) private var reduced
  private let titles = ["Ничего не забывай.\nВсё в одном месте.", "Распределяй дела и успевай главное.", "Меньше перегрузок. Больше времени на себя."]
  var body: some View {
    GeometryReader { geo in
      let x = geo.size.width / 318
      let y = geo.size.height / 689
      ZStack(alignment: .topLeading) {
        Color.white
        mascot(["Wave", "Think", "Rest"][page])
          .modifier(MascotMotion(tilt: [1.6, -1.1, 0.4][page]))
          .id(page)
          .transition(reduced ? .identity : .asymmetric(
            insertion: .offset(x: 14*x).combined(with: .scale(scale: 0.96)).combined(with: .opacity),
            removal: .offset(x: -10*x).combined(with: .opacity)))
          .frame(width: 225*x, height: 225*x).position(x: 159*x, y: 226*y)
        Text(titles[page]).id(page)
          .transition(reduced ? .identity : .asymmetric(
            insertion: .offset(y: 9*y).combined(with: .opacity), removal: .opacity)).font(.brand(27*x))
          .frame(width: 284*x, height: 126*y, alignment: .bottomLeading)
          .position(x: 159*x, y: 437*y)
        HStack(spacing: 5*x) {
          ForEach(titles.indices, id: \.self) { i in
            Capsule().fill(i == page ? lime : Color.black).frame(width: (i == page ? 23 : 12)*x, height: 8*x)
          }
        }.offset(x: 17*x, y: 531*y).accessibilityLabel("Страница \(page+1) из 3")
        Button {
          withAnimation(reduced ? nil : .smooth(duration: 0.42)) {
            if page == 2 { finish() } else { page += 1 }
          }
        } label: {
          Image(systemName: "chevron.right").font(.system(size: 19*x, weight: .medium))
            .foregroundStyle(.white).frame(width: 64*x, height: 38*y)
            .background(.black, in: RoundedRectangle(cornerRadius: 17*x))
        }.position(x: 248*x, y: 616*y).accessibilityLabel("Далее")
      }
    }.sensoryFeedback(.selection, trigger: page).ignoresSafeArea().preferredColorScheme(.light)
  }
}

struct WelcomeAuth: View {
  @Binding var email: String
  @Binding var password: String
  @Binding var setup: Bool
  let submit: () -> Void
  private enum LoginField { case email, password }
  @FocusState private var focused: LoginField?
  @State private var reveal = false
  var body: some View {
    GeometryReader { geo in
      ScrollView {
        VStack(spacing: 0) {
          let x = geo.size.width / 318
          let header = (geo.size.height + geo.safeAreaInsets.top + geo.safeAreaInsets.bottom) * 287 / 689 - geo.safeAreaInsets.top
          ZStack(alignment: .bottom) {
            lime
            mascot("Greeting").frame(height: header * 0.63)
            Text("Давай знакомиться!").font(.brand(27*x))
              .frame(maxHeight: .infinity, alignment: .top).padding(.top, max(6, header * 0.17))
          }.frame(height: header)
          VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 2) {
              ForEach([false, true], id: \.self) { registration in
                Button {
                  withAnimation(.easeInOut(duration: 0.2)) { setup = registration }
                } label: {
                  Text(registration ? "Регистрация" : "Вход").font(.brand(12*x))
                    .foregroundStyle(setup == registration ? Color.primary : Color.secondary)
                    .frame(maxWidth: .infinity, minHeight: 24*x)
                    .background(setup == registration ? Color.white : Color.clear, in: RoundedRectangle(cornerRadius: 4*x))
                }.accessibilityAddTraits(setup == registration ? .isSelected : [])
              }
            }.padding(3*x).background(Color(white: 0.96), in: RoundedRectangle(cornerRadius: 6*x))
              .padding(.bottom, 8)
            Text("Почта").foregroundStyle(.secondary)
            TextField("name@example.com", text: $email).keyboardType(.emailAddress)
              .textInputAutocapitalization(.never).autocorrectionDisabled().textContentType(.username).focused($focused, equals: .email).fieldBorder(active: focused == .email)
            Text("Пароль").foregroundStyle(.secondary)
            HStack {
              Group {
                if reveal { TextField("Пароль", text: $password) }
                else { SecureField(setup ? "От 12 символов" : "Пароль", text: $password) }
              }.focused($focused, equals: .password).textContentType(setup ? .newPassword : .password).textInputAutocapitalization(.never).autocorrectionDisabled()
              Button { reveal.toggle() } label: { Image(systemName: reveal ? "eye" : "eye.slash") }
                .accessibilityLabel(reveal ? "Скрыть пароль" : "Показать пароль")
            }.fieldBorder(active: focused == .password)
            Button(setup ? "Зарегистрироваться" : "Войти", action: submit)
              .frame(maxWidth: .infinity).padding(.vertical, 14).background(lime, in: RoundedRectangle(cornerRadius: 10))
              .disabled(email.isEmpty || password.isEmpty || (setup && password.count < 12))
            HStack { Rectangle().fill(Color.gray.opacity(0.12)).frame(height: 1); Text("Или"); Rectangle().fill(Color.gray.opacity(0.12)).frame(height: 1) }.foregroundStyle(.secondary)
            Button {} label: { HStack { Image("MascotGoogle").resizable().frame(width: 16, height: 16); Text("Войти с Google") } }.frame(maxWidth: .infinity).fieldBorder().disabled(true)
          }.padding(.horizontal, 28*x).padding(.vertical, 20*x).frame(maxWidth: .infinity).background(.white, in: RoundedRectangle(cornerRadius: 18))
        }.font(.brand(15)).foregroundStyle(.black)
      }.background(alignment: .top) { lime.frame(height: geo.size.height * 0.55).ignoresSafeArea() }
    }.preferredColorScheme(.light)
  }
}

private extension View {
  func fieldBorder(active: Bool = false) -> some View {
    padding(12).overlay { RoundedRectangle(cornerRadius: 9).stroke(active ? Color(red: 0.49, green: 0.56, blue: 0.29) : Color.gray.opacity(0.25), lineWidth: active ? 2 : 1) }
  }
}
