import XCTest

/// Opt-in synthetic image transport through the production composer and AppModel.
/// Ready for parent-controlled serial execution; never launches a simulator itself.
final class CoachCameraUITests: XCTestCase {
    @MainActor func testPhotoPreviewRemoveRetakeSendAndHistoryDeletion() {
        let app = launchCamera()
        let input = app.textFields["coach-composer"]
        input.tap(); input.typeText("  Synthetic camera question  ")
        openCamera(app)
        XCTAssertTrue(app.buttons["coach-photo-synthetic"].waitForExistence(timeout: 5))
        app.buttons["coach-photo-synthetic"].tap()
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].exists)
        XCTAssertEqual(input.value as? String, "  Synthetic camera question  ")
        shot(app, "km004-native-photo-preview")
        app.buttons["coach-photo-remove"].tap()
        XCTAssertFalse(app.images["coach-photo-preview-image"].exists)
        XCTAssertEqual(input.value as? String, "  Synthetic camera question  ")
        openCamera(app); app.buttons["coach-photo-synthetic"].tap()
        app.buttons["coach-photo-retake"].tap()
        XCTAssertTrue(app.buttons["coach-photo-synthetic"].waitForExistence(timeout: 5))
        app.buttons["coach-photo-synthetic"].tap()
        app.buttons["coach-send"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].waitForExistence(timeout: 8))
        XCTAssertTrue(app.images.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-history-")).firstMatch.exists)
        XCTAssertTrue(app.staticTexts["  Synthetic camera question  "].exists)
        shot(app, "km004-native-photo-sent")
        app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-delete-")).firstMatch.tap()
        XCTAssertFalse(app.images.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-history-")).firstMatch.exists)
        XCTAssertTrue(app.staticTexts["  Synthetic camera question  "].exists)
    }
    @MainActor func testUnavailableCameraAndCancelPreserveDraft() {
        let app = launchCamera(); let input = app.textFields["coach-composer"]
        input.tap(); input.typeText("Keep literal draft")
        openCamera(app)
        XCTAssertTrue(app.buttons["Photo"].waitForExistence(timeout: 5), "Library fallback stays available")
        app.buttons["Cancel"].tap()
        XCTAssertEqual(input.value as? String, "Keep literal draft")
        XCTAssertFalse(app.images["coach-photo-preview-image"].exists)
    }
    @MainActor private func launchCamera() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-camera"
        app.launchEnvironment["KM_SIMULATOR_COACH_PHOTO_FIXTURE"] = "1"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10)); app.tabBars.buttons["Coach"].tap()
        XCTAssertTrue(app.textFields["coach-composer"].waitForExistence(timeout: 8))
        return app
    }
    @MainActor private func shot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
    @MainActor private func openCamera(_ app: XCUIApplication) {
        app.buttons["coach-actions"].tap(); app.buttons["coach-camera"].tap()
    }
}
