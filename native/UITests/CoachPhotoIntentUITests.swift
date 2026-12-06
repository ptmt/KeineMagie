import XCTest

/// Actual single composer, synthetic image normalization and local transport.
final class CoachPhotoIntentUITests: XCTestCase {
    @MainActor private func launch(lateOwner: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-camera"
        app.launchEnvironment["KM_SIMULATOR_COACH_PHOTO_FIXTURE"] = "1"
        app.launchEnvironment["KM_SIMULATOR_COACH_CAMERA_EXERCISE"] = "1"
        if lateOwner { app.launchEnvironment["KM_SIMULATOR_COACH_CAMERA_LATE_OWNER"] = "1" }
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch(); enter(app)
        return app
    }
    @MainActor private func enter(_ app: XCUIApplication) {
        let tab = app.tabBars.buttons["Coach"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10))
        for _ in 0..<3 {
            tab.tap()
            if app.textFields["coach-answer-camera-exercise"].waitForExistence(timeout: 3) || app.textFields["coach-composer"].exists { return }
        }
        XCTFail("Missing composer")
    }
    @MainActor private func photo(_ app: XCUIApplication) {
        app.buttons["coach-actions"].tap(); app.buttons["coach-camera"].tap()
        XCTAssertTrue(app.buttons["coach-photo-synthetic"].waitForExistence(timeout: 5))
        app.buttons["coach-photo-synthetic"].tap()
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 5))
    }
    @MainActor func testUnansweredExercisePhotoIsMessageAndDraftsRemainIndependent() {
        let app = launch()
        let answer = app.textFields["coach-answer-camera-exercise"]
        answer.tap(); answer.typeText("  auf  ")
        app.buttons["coach-ask"].tap()
        let message = app.textFields["coach-composer"]
        message.tap(); message.typeText("  Photo discussion  ")
        app.buttons["coach-back-to-answer"].tap()
        XCTAssertEqual(answer.value as? String, "  auf  ")
        photo(app)
        XCTAssertFalse(answer.exists)
        XCTAssertEqual(message.value as? String, "  Photo discussion  ")
        XCTAssertTrue(app.buttons["coach-send"].exists)
        XCTAssertFalse(app.buttons["coach-check-camera-exercise"].exists)
        app.buttons["coach-send"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].waitForExistence(timeout: 8))
        XCTAssertTrue(app.images.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-photo-history-' ")).firstMatch.exists)
        XCTAssertTrue(answer.waitForExistence(timeout: 5))
        XCTAssertEqual(answer.value as? String, "  auf  ")
        XCTAssertFalse(app.staticTexts["coach-submitted-camera-exercise"].exists)
        app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-photo-delete-' ")).firstMatch.tap()
        XCTAssertFalse(app.images.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-photo-history-' ")).firstMatch.exists)
        XCTAssertEqual(answer.value as? String, "  auf  ")
        app.buttons["coach-check-camera-exercise"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic text answer accepted."].waitForExistence(timeout: 8))
        XCTAssertEqual(app.staticTexts["coach-submitted-camera-exercise"].label, "  auf  ")
    }
    @MainActor func testLatePhotoAcknowledgementCannotCrossOwnerSession() {
        let app = launch(lateOwner: true)
        photo(app)
        let message = app.textFields["coach-composer"]
        message.tap(); message.typeText("departed owner photo")
        app.buttons["coach-send"].tap()
        XCTAssertTrue(app.buttons["coach-stop"].waitForExistence(timeout: 3))
        XCUIDevice.shared.press(.home); app.activate()
        let translator = app.tabBars.buttons["Translator"]
        XCTAssertTrue(translator.waitForExistence(timeout: 8))
        // The owner switch replaces all tab-owned navigation and composer state.
        XCTAssertTrue(app.textViews["translator-input"].waitForExistence(timeout: 8))
        enter(app)
        XCTAssertTrue(app.textFields["coach-answer-camera-exercise"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.images["coach-photo-preview-image"].exists)
        photo(app)
        message.tap(); message.typeText("replacement owner photo")
        let stale = expectation(for: NSPredicate(format: "exists == true"), evaluatedWith: app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."])
        stale.isInverted = true
        wait(for: [stale], timeout: 28)
        XCTAssertTrue(app.images["coach-photo-preview-image"].exists)
        XCTAssertEqual(message.value as? String, "replacement owner photo")
        XCTAssertFalse(app.staticTexts["departed owner photo"].exists)
    }
    @MainActor func testReloadPhotoAndRemoveReturnsToUnchangedAnswer() {
        let app = launch()
        let answer = app.textFields["coach-answer-camera-exercise"]
        answer.tap(); answer.typeText("answer survives")
        app.buttons["coach-ask"].tap()
        let message = app.textFields["coach-composer"]
        message.tap(); message.typeText("message survives")
        app.buttons["coach-back-to-answer"].tap(); photo(app)
        app.terminate(); app.launch(); enter(app)
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 5))
        XCTAssertEqual(message.value as? String, "message survives")
        app.buttons["coach-photo-remove"].tap()
        XCTAssertTrue(answer.waitForExistence(timeout: 5))
        XCTAssertEqual(answer.value as? String, "answer survives")
        app.buttons["coach-ask"].tap()
        XCTAssertEqual(message.value as? String, "message survives")
    }
}
