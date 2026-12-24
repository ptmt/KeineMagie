import XCTest

/// Release geometry acceptance against existing simulator-only synthetic data.
final class CoachReaderParityUITests: XCTestCase {
    override func tearDown() async throws {
        await MainActor.run { XCUIApplication().terminate(); XCUIDevice.shared.orientation = .portrait }
        try await super.tearDown()
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot()); shot.name = name; shot.lifetime = .keepAlways; add(shot)
        let tree = XCTAttachment(string: app.debugDescription); tree.name = name + "-AX"; tree.lifetime = .keepAlways; add(tree)
    }
    @MainActor private func open(large: Bool = false, mode: String = "episode-review-ready") -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 15))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
        XCTAssertTrue(row.exists); row.tap()
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].waitForExistence(timeout: 8))
        return app
    }
    @MainActor func testTranscriptFillsRemainingViewport() {
        let app = open()
        let list = app.collectionViews.firstMatch
        let title = app.staticTexts["podcast-detail-title"]
        capture(app, "reader-normal-initial")
        let search = app.buttons["episode-open-search"]
        XCTAssertLessThanOrEqual(search.frame.minY, title.frame.maxY + 16)
        XCTAssertEqual(list.frame.minY, search.frame.maxY, accuracy: 2)
        XCTAssertGreaterThanOrEqual(list.frame.maxY, app.tabBars.firstMatch.frame.minY - 16)
        let tools = [app.buttons["episode-open-time"], app.sliders["episode-timeline"], app.buttons["episode-open-search"]]
        let positions = tools.map { $0.frame.midY }
        let first = app.staticTexts["Synthetic passage 0"]
        XCTAssertTrue(first.isHittable)
        list.swipeUp(velocity: .slow)
        capture(app, "reader-normal-scrolled")
        XCTAssertFalse(first.isHittable)
        for (control, y) in zip(tools, positions) {
            XCTAssertTrue(control.isHittable)
            XCTAssertEqual(control.frame.midY, y, accuracy: 1)
        }
    }
    @MainActor func testLargestTextAndRotationKeepFullViewport() {
        let app = open(large: true)
        let list = app.collectionViews.firstMatch
        capture(app, "reader-largest-initial")
        XCTAssertLessThanOrEqual(list.frame.minY, app.navigationBars.firstMatch.frame.maxY + 106)
        XCTAssertGreaterThanOrEqual(list.frame.maxY, app.tabBars.firstMatch.frame.minY - 16)
        XCUIDevice.shared.orientation = .landscapeLeft
        let landscape = expectation(for: NSPredicate { _, _ in
            app.windows.firstMatch.frame.width > app.windows.firstMatch.frame.height
        }, evaluatedWith: nil)
        wait(for: [landscape], timeout: 5)
        capture(app, "reader-largest-landscape")
        let bar = app.navigationBars.firstMatch
        for name in ["Summary", "Vocabulary", "Recommendations", "Transcript"] {
            let item = bar.buttons[name]
            XCTAssertTrue(item.isHittable)
            XCTAssertTrue(bar.frame.contains(item.frame))
            XCTAssertGreaterThanOrEqual(item.frame.width, 44)
            XCTAssertGreaterThanOrEqual(item.frame.height, 44)
            XCTAssertEqual(item.isSelected, name == "Transcript")
        }
        XCTAssertLessThanOrEqual(list.frame.minY, app.navigationBars.firstMatch.frame.maxY + 106)
        XCTAssertGreaterThanOrEqual(list.frame.maxY, app.tabBars.firstMatch.frame.minY - 16)
    }
}


extension CoachReaderParityUITests {
    @MainActor private func control(_ path: String) async throws -> [String: Any] {
        let (data, response) = try await URLSession.shared.data(from: URL(string: "http://127.0.0.1:18881/_fixture/" + path)!)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
        return try JSONSerialization.jsonObject(with: data) as! [String: Any]
    }
    @MainActor private func longReader(_ family: String, large: Bool) async throws {
        _ = try await control("long-" + family)
        let app = open(large: large, mode: "canonical-http")
        defer { app.terminate() }
        let list = app.collectionViews.firstMatch
        let title = app.staticTexts["podcast-detail-title"]
        capture(app, "actual-long-\(family)-\(large ? "largest" : "normal")-initial")
        let top = large ? app.navigationBars.firstMatch.frame.maxY : title.frame.maxY
        XCTAssertLessThanOrEqual(list.frame.minY, top + (large ? 106 : 60))
        XCTAssertGreaterThanOrEqual(list.frame.maxY, app.tabBars.firstMatch.frame.minY - 16)
        // Tools stay available above the list at maximum text size.
        let search = app.buttons["episode-open-search"]
        for _ in 0..<12 {
            if search.exists && search.frame.minY >= app.navigationBars.firstMatch.frame.maxY && search.frame.maxY < app.tabBars.firstMatch.frame.minY { break }
            list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: 0.75))
                .press(forDuration: 0.1, thenDragTo: list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: 0.40)))
        }
        XCTAssertTrue(search.isHittable); search.tap(); app.textFields["episode-search"].tap(); app.textFields["episode-search"].typeText("sentence 117.")
        app.buttons["episode-next-match"].tap()
        let sentence = app.staticTexts["Synthetic reader sentence 117."]
        XCTAssertTrue(sentence.waitForExistence(timeout: 8))
        let last = app.staticTexts["Synthetic reader sentence 119."]
        for _ in 0..<15 {
            if last.exists && last.frame.minY >= app.navigationBars.firstMatch.frame.maxY && last.frame.maxY < app.tabBars.firstMatch.frame.minY { break }
            list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: 0.72))
                .press(forDuration: 0.1, thenDragTo: list.coordinate(withNormalizedOffset: CGVector(dx: 0.97, dy: 0.42)))
        }
        XCTAssertTrue(last.isHittable)
        XCTAssertGreaterThanOrEqual(last.frame.minY, app.navigationBars.firstMatch.frame.maxY)
        XCTAssertLessThanOrEqual(last.frame.maxY, app.tabBars.firstMatch.frame.minY)
        XCTAssertTrue(app.staticTexts["Синтетический перевод 119."].exists)
        capture(app, "actual-long-\(family)-\(large ? "largest" : "normal")-final-sentence")
        let state = try await control("state")
        let sourceVersion = state["source_version"] as? String ?? ""
        XCTAssertEqual(sourceVersion.isEmpty, family == "legacy", "Canonical coverage requires an actual published canonical source version")
        let requests = state["requests"] as? [String] ?? []
        XCTAssertFalse(requests.isEmpty)
        XCTAssertTrue(requests.allSatisfy { $0.hasPrefix("GET ") }, "Search and scrolling must not mutate annotations or prepare audio")
    }
    @MainActor func testActualGoLongLegacyFinalSentences() async throws {
        try await longReader("legacy", large: false)
        try await longReader("legacy", large: true)
    }
    @MainActor func testActualGoLongCanonicalFinalSentences() async throws {
        try await longReader("canonical", large: false)
        try await longReader("canonical", large: true)
    }
}

extension CoachReaderParityUITests {
    @MainActor func testFiveLocaleLargestCoachSourceMenus() {
        for locale in ["en", "de", "ru", "es", "fr"] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach"
            app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
            app.launchArguments = ["-AppleLanguages", "(\(locale))", "-AppleLocale", locale,
                                   "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
            app.launch()
            let tab = app.tabBars.buttons[locale == "ru" ? "Тренер" : locale == "es" ? "Entrenador" : "Coach"]
            XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
            XCTAssertTrue(app.textFields["coach-answer-synthetic-coach"].waitForExistence(timeout: 8))
            app.buttons["coach-actions"].tap(); app.buttons["coach-reveal"].tap()
            let menu = app.buttons["coach-source-menu-synthetic-coach"]
            XCTAssertTrue(menu.waitForExistence(timeout: 8))
            let chat = app.scrollViews.containing(.staticText, identifier: "coach-prompt-synthetic-coach").firstMatch
            let chips = app.scrollViews.containing(.button, identifier: "coach-skip-synthetic-coach").firstMatch
            XCTAssertTrue(chat.exists)
            XCTAssertTrue(chips.exists)
            for _ in 0..<20 {
                let top = max(app.navigationBars.firstMatch.frame.maxY, app.otherElements["activity-strip"].frame.maxY) + 4
                let bottom = min(chips.frame.minY, app.otherElements["coach-composer-container"].frame.minY) - 4
                if menu.isHittable && menu.frame.minY >= top && menu.frame.maxY <= bottom { break }
                // The second ScrollView is the chip strip; dragging it can activate Spoken answer.
                // Use the transcript's noninteractive gutter and recompute its visible bounds.
                let earlier = menu.frame.minY < top
                let height = max(44, bottom - top)
                let origin = app.coordinate(withNormalizedOffset: .zero)
                let start = origin.withOffset(CGVector(dx: app.frame.width * 0.97, dy: top + height * (earlier ? 0.35 : 0.70)))
                let end = origin.withOffset(CGVector(dx: app.frame.width * 0.97, dy: top + height * (earlier ? 0.65 : 0.40)))
                start.press(forDuration: 0.1, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.2)
            }
            XCTAssertFalse(app.buttons["spoken-record"].exists)
            XCTAssertTrue(menu.isHittable)
            XCTAssertGreaterThanOrEqual(menu.frame.minY, max(app.navigationBars.firstMatch.frame.maxY, app.otherElements["activity-strip"].frame.maxY) + 4)
            XCTAssertLessThanOrEqual(menu.frame.maxY, min(chips.frame.minY, app.otherElements["coach-composer-container"].frame.minY) - 4)
            XCTAssertGreaterThanOrEqual(menu.frame.height, 43.99)
            XCTAssertGreaterThanOrEqual(menu.frame.width, 43.99)
            XCTAssertFalse(menu.label.isEmpty)
            XCTAssertFalse(app.buttons["coach-source-synthetic-coach"].exists)
            capture(app, "coach-\(locale)-largest-quote")
            menu.tap()
            let action = app.buttons["coach-source-synthetic-coach"]
            XCTAssertTrue(action.waitForExistence(timeout: 5))
            XCTAssertGreaterThanOrEqual(action.frame.minX, app.frame.minX)
            XCTAssertLessThanOrEqual(action.frame.maxX, app.frame.maxX)
            capture(app, "coach-\(locale)-largest-original-menu")
            app.terminate()
        }
    }
}

extension CoachReaderParityUITests {
    @MainActor func testCoachTypographyPreview() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-assessment"
        app.launchEnvironment["KM_SIMULATOR_COACH_CHECK_CAPTURE"] = "1"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10)); app.tabBars.buttons["Coach"].tap()
        let answer = app.textFields["coach-answer-synthetic-coach"]
        XCTAssertTrue(answer.waitForExistence(timeout: 8))
        answer.tap(); answer.typeText("Ich warte auf den Bus.")
        capture(app, "coach-learner-answer-editor")
        app.buttons["coach-check-synthetic-coach"].tap()
        XCTAssertTrue(app.staticTexts["coach-submitted-synthetic-coach"].waitForExistence(timeout: 5))
        XCTAssertEqual(app.staticTexts["coach-submitted-synthetic-coach"].label, "Ich warte auf den Bus.")
        XCTAssertTrue(app.staticTexts["coach-feedback"].waitForExistence(timeout: 15))
        capture(app, "coach-learner-answer-result")
        app.terminate()
    }
}

extension CoachReaderParityUITests {
    @MainActor func testActualGoExplicitNextAndPreviousPages() async throws {
        _ = try await control("long-legacy")
        let app = open(mode: "canonical-http")
        let list = app.collectionViews.firstMatch
        let bottom = min(list.frame.maxY, app.tabBars.firstMatch.frame.minY)
        // CoreGraphics may return 791.0000000000013 for an exact 791pt boundary.
        // This is far below one physical pixel, like the existing 44pt frame checks.
        let geometryEpsilon: CGFloat = 0.000001
        let next = app.buttons["More segments"]
        for _ in 0..<30 {
            if next.exists && next.frame.minY >= list.frame.minY - geometryEpsilon && next.frame.maxY <= bottom + geometryEpsilon { break }
            list.swipeUp(velocity: .fast)
        }
        XCTAssertTrue(next.isHittable)
        XCTAssertGreaterThanOrEqual(next.frame.minY, list.frame.minY - geometryEpsilon)
        XCTAssertLessThanOrEqual(next.frame.maxY, bottom + geometryEpsilon)
        next.tap()
        let nextPage = app.staticTexts["Synthetic reader sentence 100."]
        XCTAssertTrue(nextPage.waitForExistence(timeout: 8))
        XCTAssertTrue(nextPage.isHittable)
        capture(app, "actual-next-page-100")
        let previous = app.buttons["Previous segments"]
        for _ in 0..<30 {
            if previous.exists && previous.frame.minY >= list.frame.minY - geometryEpsilon && previous.frame.maxY <= bottom + geometryEpsilon { break }
            list.swipeDown(velocity: .fast)
        }
        XCTAssertTrue(previous.isHittable)
        XCTAssertGreaterThanOrEqual(previous.frame.minY, list.frame.minY - geometryEpsilon)
        XCTAssertLessThanOrEqual(previous.frame.maxY, bottom + geometryEpsilon)
        previous.tap()
        let first = app.staticTexts["Synthetic reader sentence 0."]
        XCTAssertTrue(first.waitForExistence(timeout: 8))
        XCTAssertTrue(first.isHittable)
        capture(app, "actual-previous-page-0")
        let state = try await control("state")
        let requests = state["requests"] as? [String] ?? []
        XCTAssertFalse(requests.isEmpty)
        XCTAssertTrue(requests.allSatisfy { $0.hasPrefix("GET ") })
    }
}
