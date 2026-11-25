import Foundation
import SessionKit

struct APIError: LocalizedError {
  let status: Int
  let message: String
  var errorDescription: String? { message }
}
private final class NoRedirect: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession, task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
    completionHandler: @escaping (URLRequest?) -> Void
  ) { completionHandler(nil) }
}
struct Empty: Decodable {}
struct Item: Decodable, Identifiable {
  let id, title, status: String
  let remainingMinutes: Int
}
struct TaskInfo: Decodable, Identifiable {
  let id, title, description: String
  let version: Int
  let subtasks: [Item]?
}
struct TaskPage: Decodable { let items: [TaskInfo] }
struct RecordID: Decodable { let id: String }
struct Analysis: Decodable {
  let id, draft, status: String
  let valid: Bool
  let version, taskVersion: Int
}
struct Block: Codable { let startAt, endAt, subtaskId: String }
struct Plan: Codable {
  let id, status: String
  let blocks, added, removed: [Block]
  let deficitMinutes: Int
}
func instant(_ value: String) -> Date? {
  let formatter = ISO8601DateFormatter()
  formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
  return formatter.date(from: value) ?? ISO8601DateFormatter().date(from: value)
}
final class API {
  let origin: URL
  let vault: TokenStore
  private let http: URLSession
  init(_ address: String) throws {
    guard let c = URLComponents(string: address), c.scheme?.lowercased() == "https",
      let host = c.host, !host.isEmpty, c.user == nil, c.password == nil, c.query == nil,
      c.fragment == nil, ["", "/"].contains(c.path), let url = c.url
    else { throw APIError(status: 0, message: "Введите HTTPS-адрес сервера без пути.") }
    origin = url
    vault = TokenStore(service: "ru.course3.yplanner.\(host.lowercased()):\(c.port ?? 443)")
    let config = URLSessionConfiguration.ephemeral
    config.httpShouldSetCookies = false
    config.urlCache = nil
    config.timeoutIntervalForRequest = 20
    http = URLSession(configuration: config, delegate: NoRedirect(), delegateQueue: nil)
  }
  func request<T: Decodable>(
    _ path: String, _ method: String = "GET", body: Any? = nil, headers: [String: String] = [:],
    authenticated: Bool = true
  ) async throws -> T {
    var req = URLRequest(url: origin.appendingPathComponent("v1").appendingPathComponent(path))
    req.httpMethod = method
    req.allHTTPHeaderFields = headers
    if authenticated {
      guard let token = try vault.read() else {
        throw APIError(status: 401, message: "Войдите в аккаунт.")
      }
      req.setValue("Bearer " + token, forHTTPHeaderField: "Authorization")
    }
    if let data = body as? Data {
      req.httpBody = data
    } else if let body {
      req.httpBody = try JSONSerialization.data(withJSONObject: body)
      req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    }
    let (data, response) = try await http.data(for: req)
    let status = (response as? HTTPURLResponse)?.statusCode ?? 0
    guard (200..<300).contains(status) else {
      let code =
        (try? JSONSerialization.jsonObject(with: data) as? [String: Any])?["code"] as? String
      let messages = [
        "AI_UNAVAILABLE": "AI сейчас недоступен.",
        "CONSENT_REQUIRED": "Разрешите отправку текста в AI.",
        "VERSION_CONFLICT": "Данные изменились. Обновите экран.",
        "UNAUTHORIZED": "Требуется вход. Проверьте почту и пароль.",
      ]
      throw APIError(
        status: status,
        message: messages[code ?? ""] ?? "Ошибка сервера (\(status), \(code ?? "HTTP")).")
    }
    let decoder = JSONDecoder()
    decoder.keyDecodingStrategy = .convertFromSnakeCase
    return try decoder.decode(T.self, from: data.isEmpty ? Data("{}".utf8) : data)
  }
  func login(email: String, password: String) async throws {
    struct Grant: Decodable { let accessToken: String }
    let grant: Grant = try await request(
      "auth/login", "POST", body: ["client": "native", "email": email, "password": password],
      authenticated: false)
    try vault.save(grant.accessToken)
  }
  func upload(_ url: URL, task: String) async throws -> String {
    let scoped = url.startAccessingSecurityScopedResource()
    defer { if scoped { url.stopAccessingSecurityScopedResource() } }
    let file = try FileHandle(forReadingFrom: url)
    defer { try? file.close() }
    let limit = 10 << 20
    let bytes = try file.read(upToCount: limit + 1) ?? Data()
    guard bytes.count <= limit else {
      throw APIError(status: 413, message: "Выберите PDF до 10 МиБ.")
    }
    let boundary = UUID().uuidString
    var body = Data(
      "--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"document.pdf\"\r\nContent-Type: application/pdf\r\n\r\n"
        .utf8)
    body.append(bytes)
    body.append(Data("\r\n--\(boundary)--\r\n".utf8))
    let doc: RecordID = try await request(
      "tasks/\(task)/documents", "POST", body: body,
      headers: ["Content-Type": "multipart/form-data; boundary=\(boundary)"])
    struct Parsed: Decodable { let parseStatus: String }
    let parsed: Parsed = try await request("documents/\(doc.id)/parse", "POST")
    guard parsed.parseStatus == "ready" else {
      throw APIError(status: 422, message: "В PDF не удалось извлечь текст.")
    }
    return doc.id
  }
}

enum ScheduleRequest: Equatable {
  case plan
  case disruption(start: Date, end: Date)
  var route: String {
    switch self {
    case .plan: return "plans/proposals"
    case .disruption: return "replans/proposals"
    }
  }
  var body: [String: [String: String]]? {
    guard case .disruption(let start, let end) = self else { return nil }
    let format = ISO8601DateFormatter()
    return [
      "disruption": ["start_at": format.string(from: start), "end_at": format.string(from: end)]
    ]
  }
}
