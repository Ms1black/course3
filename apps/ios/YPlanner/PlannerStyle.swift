import SwiftUI

enum PlannerPalette {
  static let forest = Color(red: 0.17, green: 0.23, blue: 0.17)
  static let paper = Color(red: 0.97, green: 0.97, blue: 0.95)
  static let lime = Color(red: 230/255, green: 241/255, blue: 184/255)
  static let canvas = Color(red: 0.965, green: 0.976, blue: 0.935)
}

struct PlannerHeader: View {
  let title: String
  let detail: String
  let pose: String

  var body: some View {
    HStack(spacing: 8) {
      VStack(alignment: .leading, spacing: 8) {
        Text(title).font(.brand(33, relativeTo: .largeTitle)).accessibilityAddTraits(.isHeader)
        if !detail.isEmpty { Text(detail).font(.brand(14)).padding(.vertical, 5).padding(.horizontal, 10).background(.white.opacity(0.75), in: Capsule()) }
      }.fixedSize(horizontal: false, vertical: true)
      Spacer(minLength: 0)
      mascot(pose).frame(width: 90, height: 108)
        .background(Circle().fill(.white.opacity(0.5)).frame(width: 88, height: 88))
    }
    .padding(.horizontal, 18).padding(.vertical, 14)
    .frame(maxWidth: .infinity, alignment: .leading)
    .background(LinearGradient(colors: [PlannerPalette.lime, Color(red: 0.93, green: 0.95, blue: 0.87), Color(red: 0.86, green: 0.91, blue: 0.80)], startPoint: .topLeading, endPoint: .bottomTrailing), in: RoundedRectangle(cornerRadius: 22))
    .listRowInsets(EdgeInsets()).listRowBackground(Color.clear).listRowSeparator(.hidden)
  }
}

struct PlannerAction: ButtonStyle {
  @Environment(\.accessibilityReduceMotion) private var reducedMotion
  @Environment(\.isEnabled) private var enabled
  func makeBody(configuration: Configuration) -> some View {
    configuration.label.font(.brand(16)).foregroundStyle(.white)
      .frame(maxWidth: .infinity, minHeight: 44)
      .background(PlannerPalette.forest, in: Capsule())
      .scaleEffect(configuration.isPressed && !reducedMotion ? 0.98 : 1)
      .animation(reducedMotion ? nil : .smooth(duration: 0.16), value: configuration.isPressed)
      .opacity(enabled ? (configuration.isPressed ? 0.75 : 1) : 0.45)
  }
}

extension View {
  func plannerPage() -> some View {
    scrollContentBackground(.hidden).background(PlannerPalette.canvas)
      .font(.brand(17)).tint(.black).preferredColorScheme(.light)
      .navigationBarTitleDisplayMode(.inline)
  }
}
