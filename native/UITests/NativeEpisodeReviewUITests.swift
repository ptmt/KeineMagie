import XCTest

final class NativeEpisodeReviewUITests: XCTestCase {
    @MainActor private func open(_ mode: String = "episode-review", large: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_EPISODE_UI_APPEARANCE"] = mode == "episode-review-summary-stopped" ? "Dark" : "Light"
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
        if mode == "episode-review-summary-stopped" || mode == "episode-review-error" {
            XCTAssertTrue(app.buttons["podcast-detail-error"].waitForExistence(timeout: 5))
        } else {
            XCTAssertTrue(app.staticTexts["podcast-detail-title"].waitForExistence(timeout: 5))
        }
        return app
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let image = XCTAttachment(screenshot: app.screenshot()); image.name = name; image.lifetime = .keepAlways; add(image)
        let tree = XCTAttachment(string: app.debugDescription); tree.name = name + "-AX"; tree.lifetime = .keepAlways; add(tree)
    }
    @MainActor func testCompactEpisodeNavigation() {
        assertDirectNavigation(open("episode-review-ready"), name: "populated")
    }
    @MainActor func testNarrowEpisodeNavigation() {
        assertDirectNavigation(open("episode-review-narrow"), name: "narrow")
    }
    @MainActor private func assertDirectNavigation(_ app: XCUIApplication, name: String) {
        capture(app, name)
        let bar = app.navigationBars.firstMatch
        let keys = ["summary", "vocabulary", "recommendations", "transcript"]
        var edge = bar.buttons.element(boundBy: 0).frame.maxX
        for key in keys {
            let item = bar.buttons["episode-section-" + key]
            guard item.exists else { XCTFail("Missing direct section: " + key); return }
            XCTAssertEqual(item.label, key.capitalized)
            XCTAssertEqual(item.isSelected, key == "transcript")
            XCTAssertTrue(item.isHittable)
            XCTAssertGreaterThanOrEqual(item.frame.width, 44)
            XCTAssertGreaterThanOrEqual(item.frame.height, 44)
            XCTAssertGreaterThanOrEqual(item.frame.minX, edge)
            XCTAssertTrue(bar.frame.contains(item.frame))
            edge = item.frame.maxX
        }
        XCTAssertFalse(app.buttons["episode-section-picker"].exists)
        for (index, key) in keys.enumerated() {
            let item = bar.buttons["episode-section-" + key]
            let center = item.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            center.withOffset(CGVector(dx: index.isMultiple(of: 2) ? -21 : 21,
                                       dy: index < 2 ? -21 : 21)).tap()
            XCTAssertTrue(item.isSelected)
            XCTAssertEqual(bar.buttons.matching(NSPredicate(format: "selected == true")).count, 1)
        }
    }
    @MainActor func testSlimReader() {
        let app = open("episode-review-ready")
        capture(app, "normal")
        let first = app.staticTexts["Synthetic passage 0"]
        XCTAssertLessThan(first.frame.minY - app.navigationBars.firstMatch.frame.maxY, 190)
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertFalse(app.textFields["episode-time"].exists)
        let time = app.buttons["episode-open-time"]
        let search = app.buttons["episode-open-search"]
        let slider = app.sliders["episode-timeline"]
        XCTAssertEqual(time.frame.midY, slider.frame.midY, accuracy: 2)
        XCTAssertEqual(search.frame.midY, slider.frame.midY, accuracy: 2)
        XCTAssertGreaterThanOrEqual(time.frame.height, 44)
        XCTAssertGreaterThanOrEqual(search.frame.width, 44)
        app.buttons["episode-info"].tap()
        XCTAssertTrue(app.staticTexts["Transcript navigation, not audio playback"].waitForExistence(timeout: 3))
        app.buttons["episode-done"].tap()
        search.tap()
        let field = app.textFields["episode-search"]
        field.tap(); field.typeText("passage 1")
        if app.staticTexts["Speed up your typing by sliding your finger across the letters to compose a word."].exists {
            app.buttons["Continue"].tap()
        }
        capture(app, "search")
        XCTAssertTrue(app.buttons["episode-previous-match"].isEnabled)
        app.buttons["episode-close-tools"].tap()
        XCTAssertFalse(field.exists)
        time.tap()
        let entry = app.textFields["episode-time"]
        entry.tap(); entry.typeText("0:20")
        app.buttons["episode-jump"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic passage 2"].isHittable)
        app.collectionViews.firstMatch.swipeDown()
        XCTAssertEqual(time.value as? String, "0:20")
        slider.adjust(toNormalizedSliderPosition: 0.5)
        XCTAssertFalse(first.isHittable)
        // Native thumb travel / AX adjustment is approximate, especially on SE.
        let middle = app.staticTexts.matching(NSPredicate(format: "label MATCHES %@", "Synthetic passage [5-7][0-9]")).firstMatch
        XCTAssertTrue(middle.waitForExistence(timeout: 3))
        capture(app, "slider")
    }
    @MainActor func testPartialNavigation() {
        let app = open("episode-review-summary-stopped")
        capture(app, "partial")
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].isSelected)
        let first = app.staticTexts["Synthetic passage 0"]
        let y = first.frame.minY
        let banner = app.buttons["podcast-detail-error"]
        XCTAssertTrue(banner.label.contains("Resubmission blocked"))
        XCTAssertEqual(app.staticTexts["podcast-detail-title"].label, "Montag ist frei")
        XCTAssertFalse(app.buttons["episode-error-indicator"].exists)
        XCTAssertLessThanOrEqual(banner.frame.maxY, app.buttons["episode-open-search"].frame.minY + 1)
        app.buttons["episode-dismiss-error"].tap()
        XCTAssertFalse(banner.exists)
        XCTAssertEqual(first.frame.minY, y, accuracy: 0.5)
        capture(app, "dismissed")
        app.buttons["episode-error-indicator"].tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Resubmission blocked")).firstMatch.exists)
        capture(app, "details")
        app.buttons["episode-done"].tap()
        XCTAssertEqual(first.frame.minY, y, accuracy: 0.5)
        XCTAssertFalse(app.buttons["Retry"].exists)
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
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].exists)
        XCTAssertTrue(app.staticTexts["No transcript yet"].exists)
        XCTAssertTrue(app.progressIndicators["podcast-detail-progress"].exists)
    }
    @MainActor func testPreparingLargeText() {
        let app = open(large: true)
        capture(app, "episode-preparing-largest")
        XCTAssertFalse(app.textFields["episode-search"].exists)
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].isHittable)
    }
    @MainActor func testReadyLargeText() {
        let app = open("episode-review-ready", large: true)
        capture(app, "episode-ready-largest")
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].isHittable)
        XCTAssertGreaterThan(app.collectionViews.firstMatch.frame.height, 100)
        XCTAssertTrue(app.buttons["Recommendations"].isHittable)
        XCTAssertTrue(app.navigationBars.buttons["Transcript"].isSelected)
        let passage = app.staticTexts["Synthetic passage 0"]
        for _ in 0..<20 {
            if passage.exists && passage.frame.minY >= app.navigationBars.firstMatch.frame.maxY && passage.frame.maxY <= app.tabBars.firstMatch.frame.minY { break }
            let list = app.collectionViews.firstMatch
            let visiblePassages = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "Synthetic passage ")).allElementsBoundByIndex
            let passedTarget = passage.exists ? passage.frame.minY < app.navigationBars.firstMatch.frame.maxY : visiblePassages.contains { $0.isHittable }
            let start = list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: passedTarget ? 0.45 : 0.7))
            let end = list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: passedTarget ? 0.65 : 0.5))
            start.press(forDuration: 0.1, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.5)
        }
        XCTAssertTrue(passage.isHittable)
        XCTAssertGreaterThanOrEqual(passage.frame.minY, app.navigationBars.firstMatch.frame.maxY)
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
        let choice = app.navigationBars.buttons["episode-section-" + key]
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
        app.buttons["episode-open-search"].tap()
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
    @MainActor func testRefreshFailureAfterCancelSurfaces() {
        let app = open("episode-review-refresh-error")
        app.buttons["podcast-detail-cancel"].tap()
        let banner = app.buttons["podcast-detail-error"]
        XCTAssertTrue(banner.waitForExistence(timeout: 5))
        XCTAssertTrue(banner.label.contains("Could not load the library"))
        capture(app, "refresh-failure")
    }
    @MainActor func testRepeatedSummaryErrorSurfaces() {
        let app = open("episode-review-summary-empty")
        select("summary", in: app)
        let banner = app.buttons["podcast-detail-error"]
        if banner.exists { app.buttons["episode-dismiss-error"].tap() }
        var first: String?
        for _ in 0..<2 {
            app.buttons["episode-summary-create"].tap()
            XCTAssertTrue(banner.waitForExistence(timeout: 5))
            if let first { XCTAssertEqual(banner.label, first) }
            first = banner.label
            app.buttons["episode-dismiss-error"].tap()
            XCTAssertFalse(banner.exists)
        }
        capture(app, "repeated-summary-error")
    }
    @MainActor func testCancelFailureKeepsPreparationAndShowsError() {
        let app = open("episode-review-cancel-error")
        app.buttons["podcast-detail-cancel"].tap()
        XCTAssertTrue(app.buttons["podcast-detail-error"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.progressIndicators["podcast-detail-progress"].exists)
        XCTAssertTrue(app.buttons["podcast-detail-cancel"].isEnabled)
        capture(app, "episode-cancel-failed")
        app.buttons["episode-dismiss-error"].tap()
        XCTAssertFalse(app.buttons["podcast-detail-error"].exists)
        app.buttons["podcast-detail-cancel"].tap()
        XCTAssertTrue(app.buttons["podcast-detail-error"].waitForExistence(timeout: 5))
    }
    @MainActor func testRepeatedCitationOverridesFreeScroll() {
        let app = open("episode-review-ready")
        let search = app.textFields["episode-search"]
        app.buttons["episode-open-search"].tap()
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
        app.buttons["podcast-detail-error"].tap()
        XCTAssertTrue(app.buttons["Continue preparation"].exists)
    }
}
