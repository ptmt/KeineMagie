import XCTest
@testable import KeineMagieCore

final class CoachSourceTests: XCTestCase {
    func testSourceReferenceAndLegacyFallback() throws {
        let source = try JSONDecoder().decode(CoachSourceReference.self, from: Data(#"{"id":"dictation:reference:chunk:16:0123456789abcdef","origin_id":"dictation:reference","family":"dictation","version":"synthetic","start_byte":16,"end_byte":90,"language":"de"}"#.utf8))
        XCTAssertEqual(source.recordID, "reference")
        XCTAssertEqual(source.labelKey, "coach.source.dictation")
        let legacy = CoachSourceReference.legacy("translation:original")
        XCTAssertEqual(legacy?.recordID, "original")
        XCTAssertNil(CoachSourceReference.legacy("dictation:../../bad"))
    }
}
