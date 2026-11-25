import CryptoKit
import Foundation

struct OfflinePlan: Codable {
  let plan: Plan
  let names: [String: String]
  let savedAt: Date
}
extension API {
  private func cacheURL() throws -> URL {
    guard let token = try vault.read() else {
      throw APIError(status: 401, message: "Требуется вход.")
    }
    let key = SHA256.hash(data: Data((origin.absoluteString + "\n" + token).utf8)).map {
      String(format: "%02x", $0)
    }.joined()
    let folder = try FileManager.default.url(
      for: .cachesDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
    return folder.appendingPathComponent("approved-" + key + ".json")
  }
  func savePlan(_ snapshot: OfflinePlan) throws {
    try JSONEncoder().encode(snapshot).write(
      to: cacheURL(), options: [.atomic, .completeFileProtection])
  }
  func cachedPlan() -> OfflinePlan? {
    try? JSONDecoder().decode(OfflinePlan.self, from: Data(contentsOf: cacheURL()))
  }
  func clearPlan() {
    if let path = try? cacheURL() { try? FileManager.default.removeItem(at: path) }
  }
}
func offlineError(_ error: Error) -> Bool {
  guard let network = error as? URLError else { return false }
  return [
    .notConnectedToInternet, .networkConnectionLost, .cannotFindHost, .cannotConnectToHost,
    .timedOut, .dnsLookupFailed,
  ].contains(network.code)
}
