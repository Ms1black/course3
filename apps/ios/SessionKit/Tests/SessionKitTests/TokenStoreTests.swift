import XCTest
@testable import SessionKit
final class TokenStoreTests: XCTestCase {
    func testSaveRotateAndDelete() throws {
        let store = TokenStore(service: "test.y.session.\(UUID().uuidString)")
        defer { try? store.clear() }
        XCTAssertNil(try store.read())
        try store.save("test-token-first")
        XCTAssertEqual(try store.read(), "test-token-first")
        try store.save("test-token-rotated")
        XCTAssertEqual(try store.read(), "test-token-rotated")
        try store.clear()
        XCTAssertNil(try store.read())
    }
}
