import XCTest
@testable import KeineMagieCore

final class CoachComposerIntentTests: XCTestCase {
    func testSelectedPhotoIsMessageEvenWithOwnedExercise() {
        XCTAssertNil(CoachComposerIntent.answerTurnID("exercise", hasPhoto: true))
        XCTAssertNil(CoachComposerIntent.answerTurnID(nil, hasPhoto: true))
    }
    func testTextOnlyRetainsExerciseOwnership() {
        XCTAssertEqual(CoachComposerIntent.answerTurnID("exercise", hasPhoto: false), "exercise")
        XCTAssertNil(CoachComposerIntent.answerTurnID(nil, hasPhoto: false))
    }
}
