import XCTest
@testable import KeineMagieCore

final class CoachCameraTests: XCTestCase {
 func testPhotoSubmissionRetainsLiteralQuestionAndRequestIdentity() throws {
  var draft = CoachPhotoDraft(ownerID: "owner", data: Data([1,2,3]), now: Date(timeIntervalSince1970: 100))
  let first = try draft.submission(text: "  literal  ", ownerID: "owner", locale: "en", now: Date(timeIntervalSince1970: 101))
  let retry = try draft.submission(text: "  literal  ", ownerID: "owner", locale: "en", now: Date(timeIntervalSince1970: 102))
  XCTAssertEqual(first.requestID,retry.requestID)
  let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(first)) as! [String:Any]
  XCTAssertEqual(json["image"] as? String,"AQID");XCTAssertEqual(json["text"] as? String,"  literal  ")
  XCTAssertThrowsError(try draft.submission(text: "changed", ownerID: "owner", locale: "en", now: Date(timeIntervalSince1970: 102)))
 }
 func testPhotoCannotCrossOwnerOrExpiry() throws {
  var draft = CoachPhotoDraft(ownerID: "owner", data: Data([1]), now: Date(timeIntervalSince1970: 100))
  XCTAssertThrowsError(try draft.submission(text: "question", ownerID: "other", locale: "en", now: Date(timeIntervalSince1970: 101)))
  XCTAssertThrowsError(try draft.submission(text: "question", ownerID: "owner", locale: "en", now: Date(timeIntervalSince1970: 86501)))
 }
 func testPrivateHistoryPhotoPixelsNeverEnterOfflineCache() throws {
  let json = Data(#"{"data":"c3ludGhldGljLXByaXZhdGU=","expires":"2099-01-01T00:00:00Z"}"#.utf8)
  let photo = try JSONDecoder().decode(CoachPhoto.self, from: json)
  XCTAssertEqual(photo.bytes(),Data("synthetic-private".utf8))
  let cached = try JSONEncoder().encode(photo)
  XCTAssertFalse(String(decoding: cached, as: UTF8.self).contains("c3ludGhldGlj"))
  XCTAssertNil(try JSONDecoder().decode(CoachPhoto.self,from: cached).bytes())
 }
 func testExpiredHistoryPhotoCannotDisplay() throws {
  let photo = try JSONDecoder().decode(CoachPhoto.self, from: Data(#"{"data":"AQID","expires":"2000-01-01T00:00:00Z"}"#.utf8))
  XCTAssertNil(photo.bytes())
 }

 func testPhotoDraftOwnerLogoutDeletesPrivateBytes() async throws {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: root) }
  let cache = ContentCache(root: root)
  let lease = cache.openSession(server: "https://synthetic.invalid", owner: "owner")
  try cache.saveImmediately(Data("private-synthetic-photo".utf8), dataset: "coach-photo-draft", session: lease)
  try await cache.remove(session: lease)
  XCTAssertNil(try cache.loadImmediately(dataset: "coach-photo-draft", server: "https://synthetic.invalid", owner: "owner"))
 }

 func testOpeningCacheReclaimsExpiredPhotoDraftAcrossOwners() throws {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: root) }
  let cache = ContentCache(root: root)
  try cache.save(Data(#"{"kind":"coach-camera-draft-v1","expiresAt":0,"photo":"private-synthetic"}"#.utf8), dataset: "coach-photo-draft", server: "https://synthetic.invalid", owner: "abandoned")
  _ = cache.openSession(server: "https://synthetic.invalid", owner: "current")
  XCTAssertNil(try cache.loadImmediately(dataset: "coach-photo-draft", server: "https://synthetic.invalid", owner: "abandoned"))
 }

}

extension CoachCameraTests {
 func testMaximumFrozenPhotoDraftIsReclaimedAcrossOwners() throws {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: root) }
  let cache = ContentCache(root: root)
  var draft = CoachPhotoDraft(ownerID: "abandoned", data: Data(repeating: 255, count: 512 * 1024), now: Date(timeIntervalSince1970: 100))
  _ = try draft.submission(text: String(repeating: "x", count: 2000), ownerID: "abandoned", locale: "en", now: Date(timeIntervalSince1970: 101))
  let photo = try JSONSerialization.jsonObject(with: JSONEncoder().encode(draft))
  let encoded = try JSONSerialization.data(withJSONObject: ["kind":"coach-camera-draft-v1", "expiresAt":0, "photo":photo])
  XCTAssertGreaterThan(encoded.count, 1024 * 1024)
  try cache.save(encoded, dataset: "coach-photo-draft", server: "https://synthetic.invalid", owner: "abandoned")
  _ = cache.openSession(server: "https://synthetic.invalid", owner: "current")
  XCTAssertNil(try cache.loadImmediately(dataset: "coach-photo-draft", server: "https://synthetic.invalid", owner: "abandoned"), "maximum-size frozen photo escaped retention")
 }
 func testPhotoReloadFreezesExactLocaleAndCompleteRequest() throws {
  var draft = CoachPhotoDraft(ownerID: "owner", data: Data([4,5,6]), now: Date(timeIntervalSince1970: 100))
  let first = try draft.submission(text: "  literal  ", ownerID: "owner", locale: "fr-CA", now: Date(timeIntervalSince1970: 101))
  var restored = try JSONDecoder().decode(CoachPhotoDraft.self, from: JSONEncoder().encode(draft))
  let retry = try restored.submission(text: "  literal  ", ownerID: "owner", locale: "de", now: Date(timeIntervalSince1970: 102))
  let encoder = JSONEncoder(); encoder.outputFormatting = .sortedKeys
  XCTAssertEqual(retry.locale, "fr-CA")
  XCTAssertEqual(try encoder.encode(first), try encoder.encode(retry))
 }
}
