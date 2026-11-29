import XCTest

final class NativeEpisodeReviewUITests: XCTestCase {
    @MainActor private func open(_ mode: String = "episode-review", large: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Podcasts"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Podcasts"].tap()
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10)); row.tap()
        XCTAssertTrue(app.staticTexts["podcast-detail-title"].waitForExistence(timeout: 5))
        return app
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let image = XCTAttachment(screenshot: app.screenshot()); image.name = name; image.lifetime = .keepAlways; add(image)
    }
    @MainActor func testPreparingHasNativeChooserAndNoEmptyTools() {
        let app = open()
        capture(app, "episode-preparing")
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertFalse(app.textFields["episode-time"].exists)
        XCTAssertTrue(app.buttons["episode-section-picker"].exists)
        XCTAssertTrue(app.staticTexts["No transcript yet"].exists)
        XCTAssertTrue(app.progressIndicators["podcast-detail-progress"].exists)
    }
    @MainActor func testPreparingLargeText() {
        let app = open(large: true)
        capture(app, "episode-preparing-largest")
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertTrue(app.buttons["episode-section-picker"].isHittable)
    }
    @MainActor func testCancelBackAndReentry() {
        let app = open()
        app.buttons["podcast-detail-cancel"].tap()
        XCTAssertTrue(app.staticTexts["Cancelled"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.progressIndicators["podcast-detail-progress"].exists)
        capture(app, "episode-canceled")
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch.tap()
        XCTAssertTrue(app.staticTexts["Cancelled"].exists)
    }
    @MainActor private func select(_ key: String, in app: XCUIApplication) {
        app.buttons["episode-section-picker"].tap()
        let choice = app.buttons["episode-section-" + key]
        XCTAssertTrue(choice.waitForExistence(timeout: 3)); choice.tap()
    }
    @MainActor func testReadyKeepsSearchSelectionAcrossSectionsBackAndTabs() {
        let app = open("episode-review-ready")
        let search = app.textFields["episode-search"]
        search.tap(); search.typeText("passage 75")
        app.buttons["episode-next-match"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic passage 75"].waitForExistence(timeout: 5))
        capture(app, "episode-ready-search")
        for key in ["summary", "vocabulary", "recommendations"] {
            select(key, in: app)
            XCTAssertFalse(search.exists)
            capture(app, "episode-" + key)
        }
        select("transcript", in: app)
        XCTAssertEqual(search.value as? String, "passage 75")
        XCTAssertTrue(app.staticTexts["Synthetic passage 75"].isHittable)
        app.tabBars.buttons["Translator"].tap()
        app.tabBars.buttons["Podcasts"].tap()
        XCTAssertEqual(search.value as? String, "passage 75")
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch.tap()
        XCTAssertEqual(search.value as? String, "passage 75")
        XCTAssertTrue(app.staticTexts["Synthetic passage 75"].waitForExistence(timeout: 5))
        capture(app, "episode-ready-reentry")
    }
    @MainActor func testLateCancelDoesNotRestoreDepartedOwner() {
        let app = open("episode-review-owner-change")
        app.buttons["podcast-detail-cancel"].tap()
        XCUIDevice.shared.press(.home); app.activate()
        XCTAssertTrue(app.tabBars.buttons["Translator"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Podcasts"].tap()
        XCTAssertTrue(app.staticTexts["No podcasts yet"].waitForExistence(timeout: 12))
        let oldTitle = app.staticTexts["podcast-detail-title"]
        let stale = expectation(for: NSPredicate(format: "exists == true"), evaluatedWith: oldTitle)
        stale.isInverted = true
        wait(for: [stale], timeout: 10)
        capture(app, "episode-old-owner-cancel-discarded")
    }
    @MainActor func testCancelFailureKeepsPreparationAndShowsError() {
        let app = open("episode-review-cancel-error")
        app.buttons["podcast-detail-cancel"].tap()
        XCTAssertTrue(app.staticTexts["podcast-detail-error"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.progressIndicators["podcast-detail-progress"].exists)
        XCTAssertTrue(app.buttons["podcast-detail-cancel"].isEnabled)
        capture(app, "episode-cancel-failed")
    }
    @MainActor func testFailure() {
        let app = open("episode-review-error")
        capture(app, "episode-failed")
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertTrue(app.buttons["Retry"].exists)
    }
}
