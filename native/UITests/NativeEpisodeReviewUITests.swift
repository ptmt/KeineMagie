import XCTest

final class NativeEpisodeReviewUITests: XCTestCase {
    @MainActor private func open(_ mode: String = "episode-review", large: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        // A cold fixture's asynchronous owner installation can replace the tabs
        // after their initial AX appearance. Re-enter only after that safe reset.
        for _ in 0..<3 {
            tab.tap()
            if row.waitForExistence(timeout: 3) { break }
        }
        XCTAssertTrue(row.exists); row.tap()
        XCTAssertTrue(app.staticTexts["podcast-detail-title"].waitForExistence(timeout: 5))
        return app
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let image = XCTAttachment(screenshot: app.screenshot()); image.name = name; image.lifetime = .keepAlways; add(image)
        let tree = XCTAttachment(string: app.debugDescription); tree.name = name + "-AX"; tree.lifetime = .keepAlways; add(tree)
    }
    @MainActor func testDifferentialPreviewStates() {
        for large in [false, true] {
            for mode in ["episode-review", "episode-review-empty", "episode-review-ready", "episode-review-error"] {
                let app = open(mode, large: large)
                capture(app, "preview-\(mode)-\(large ? "largest" : "normal")")
                app.terminate()
            }
        }
    }
    @MainActor func testCompletedEmptyHasNoInertTools() {
        let app = open("episode-review-empty")
        XCTAssertTrue(app.staticTexts["No transcript yet"].exists)
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertFalse(app.textFields["episode-time"].exists)
        XCTAssertFalse(app.progressIndicators["podcast-detail-progress"].exists)
        capture(app, "episode-completed-empty")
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
    @MainActor func testReadyLargeText() {
        let app = open("episode-review-ready", large: true)
        capture(app, "episode-ready-largest")
        XCTAssertTrue(app.buttons["episode-section-picker"].isHittable)
        XCTAssertGreaterThan(app.collectionViews.firstMatch.frame.height, 100)
        app.buttons["episode-section-picker"].tap()
        capture(app, "episode-menu-largest")
        XCTAssertTrue(app.buttons["Recommendations"].isHittable)
        app.collectionViews.buttons["Transcript"].tap()
        let passage = app.staticTexts["Synthetic passage 0"]
        for _ in 0..<20 {
            if passage.exists && passage.frame.minY >= app.buttons["episode-section-picker"].frame.maxY && passage.frame.maxY <= app.tabBars.firstMatch.frame.minY { break }
            let list = app.collectionViews.firstMatch
            let visiblePassages = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "Synthetic passage ")).allElementsBoundByIndex
            let passedTarget = passage.exists ? passage.frame.minY < app.buttons["episode-section-picker"].frame.maxY : visiblePassages.contains { $0.isHittable }
            let start = list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: passedTarget ? 0.45 : 0.7))
            let end = list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: passedTarget ? 0.65 : 0.5))
            start.press(forDuration: 0.1, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.5)
        }
        XCTAssertTrue(passage.isHittable)
        XCTAssertGreaterThanOrEqual(passage.frame.minY, app.buttons["episode-section-picker"].frame.maxY)
        XCTAssertLessThanOrEqual(passage.frame.maxY, app.tabBars.firstMatch.frame.minY)
        capture(app, "episode-ready-largest-reading")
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
        let choice = app.collectionViews.buttons[key.prefix(1).uppercased() + key.dropFirst()]
        XCTAssertTrue(choice.waitForExistence(timeout: 3)); choice.tap()
    }
    @MainActor private func assertRetainedSearchAndSelection(_ app: XCUIApplication) {
        let passage = app.staticTexts["Synthetic passage 75"]
        XCTAssertTrue(passage.isHittable)
        let search = app.textFields["episode-search"]
        let list = app.collectionViews.firstMatch
        for _ in 0..<30 {
            if search.exists && search.frame.minY >= list.frame.minY && search.frame.maxY <= list.frame.maxY { break }
            list.swipeDown(velocity: .fast)
        }
        XCTAssertTrue(search.isHittable)
        XCTAssertEqual(search.value as? String, "passage 75")
        // Tools share the List now. Return to the retained match through its real action.
        app.buttons["episode-next-match"].tap()
        XCTAssertTrue(passage.waitForExistence(timeout: 5))
        XCTAssertTrue(passage.isHittable)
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
        assertRetainedSearchAndSelection(app)
        app.tabBars.buttons["Translator"].tap()
        app.tabBars.buttons["Podcasts"].tap()
        assertRetainedSearchAndSelection(app)
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch.tap()
        assertRetainedSearchAndSelection(app)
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
    @MainActor func testRepeatedCitationOverridesFreeScroll() {
        let app = open("episode-review-ready")
        let search = app.textFields["episode-search"]
        search.tap(); search.typeText("passage 75")
        app.buttons["episode-next-match"].tap()
        let passage = app.staticTexts["Synthetic passage 75"]
        XCTAssertTrue(passage.waitForExistence(timeout: 5))
        app.collectionViews.firstMatch.swipeUp(velocity: .slow)
        app.collectionViews.firstMatch.swipeUp(velocity: .slow)
        XCTAssertFalse(passage.isHittable)
        select("summary", in: app)
        app.buttons["episode-citation-75"].tap()
        XCTAssertTrue(passage.waitForExistence(timeout: 5))
        XCTAssertTrue(passage.isHittable, "Explicit same-ID citation must beat free-scroll restoration")
        capture(app, "episode-repeated-citation")
    }
    @MainActor func testFreeScrollSurvivesNativeSwipeBack() {
        let app = open("episode-review-ready")
        let list = app.collectionViews.firstMatch
        list.swipeUp(velocity: .slow)
        let top = list.frame.minY + 20
        let rows = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "Synthetic passage ")).allElementsBoundByIndex
        guard let row = rows.first(where: { $0.frame.minY > top && $0.frame.maxY < app.tabBars.firstMatch.frame.minY }) else { XCTFail("No fully visible passage"); return }
        let label = row.label
        let y = row.frame.minY
        capture(app, "episode-free-scroll-before")
        select("summary", in: app)
        XCTAssertFalse(app.textFields["episode-search"].exists)
        select("transcript", in: app)
        XCTAssertEqual(app.staticTexts[label].frame.minY, y, accuracy: 3)
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.01, dy: 0.45)).press(forDuration: 0.1, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.45)))
        let entry = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        XCTAssertTrue(entry.waitForExistence(timeout: 5)); entry.tap()
        let restored = app.staticTexts[label]
        XCTAssertTrue(restored.waitForExistence(timeout: 5))
        XCTAssertEqual(restored.frame.minY, y, accuracy: 3, "Restore actual free-scroll position, not selected segment")
        capture(app, "episode-free-scroll-after")
    }
    @MainActor func testFailure() {
        let app = open("episode-review-error")
        capture(app, "episode-failed")
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertTrue(app.buttons["Retry"].exists)
    }
}
