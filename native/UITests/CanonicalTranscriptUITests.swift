import XCTest
final class CanonicalTranscriptUITests: XCTestCase {
    override func tearDown() async throws {
        await MainActor.run {
            XCUIApplication().terminate()
            XCUIDevice.shared.orientation = .portrait
        }
        try await super.tearDown()
    }
    @MainActor func testCanonicalTallTextOneControlAndRange() throws {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-canonical"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        XCUIDevice.shared.orientation = .portrait
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 15))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
        XCTAssertTrue(row.exists); row.tap()
        let star = app.buttons["episode-star-0"]
        XCTAssertTrue(star.waitForExistence(timeout: 10))
        // AX may report 43.99999999999994 for an exact 44-point frame.
        XCTAssertEqual(star.frame.height, 44, accuracy: 0.000001)
        XCTAssertEqual(star.frame.width, 44, accuracy: 0.000001)
        XCTAssertEqual(app.buttons.matching(identifier: "episode-star-0").count, 1)
        XCTAssertEqual(app.buttons.matching(identifier: "episode-unit-menu-0").count, 1)
        XCTAssertTrue(app.staticTexts["0:00–0:02"].exists)
        capture(app, "canonical-portrait")
        XCUIDevice.shared.orientation = .landscapeLeft
        for _ in 0..<40 {
            if app.windows.firstMatch.frame.width > app.windows.firstMatch.frame.height { break }
            Thread.sleep(forTimeInterval: 0.1)
        }
        XCTAssertGreaterThan(app.windows.firstMatch.frame.width, app.windows.firstMatch.frame.height)
        app.buttons["episode-open-time"].tap()
        let time = app.textFields["episode-time"]
        XCTAssertTrue(time.waitForExistence(timeout: 5))
        time.tap(); time.typeText("0:00"); app.buttons["episode-jump"].tap()
        XCTAssertTrue(star.isHittable)
        if app.windows.firstMatch.frame.width >= 800 {
            let original = app.staticTexts["translation-result-text"].firstMatch
            let translation = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "Доктор Ада объясняет")).firstMatch
            XCTAssertLessThanOrEqual(original.frame.maxX, translation.frame.minX + 1)
        }
        XCTAssertFalse(app.staticTexts["Save not confirmed. Refresh and try again."].exists, "Navigation must not trigger an annotation write")
        capture(app, "canonical-landscape")
        XCUIDevice.shared.orientation = .portrait
        app.terminate()
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let image = XCTAttachment(screenshot: XCUIScreen.main.screenshot()); image.name = name; image.lifetime = .keepAlways; add(image)
        let tree = XCTAttachment(string: app.debugDescription); tree.name = name + "-AX"; tree.lifetime = .keepAlways; add(tree)
    }
}

extension CanonicalTranscriptUITests {
    @MainActor private func control(_ path: String) async throws -> [String: Any] {
        let (data, response) = try await URLSession.shared.data(from: URL(string: "http://127.0.0.1:18881/_fixture/" + path)!)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
        return try JSONSerialization.jsonObject(with: data) as! [String: Any]
    }
    @MainActor func testActualGoLegacyMixedAtomicFailureAndReload() async throws {
        _ = try await control("legacy")
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "canonical-http"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        func open() {
            XCUIDevice.shared.orientation = .portrait
            app.launch()
            let tab = app.tabBars.buttons["Podcasts"]
            XCTAssertTrue(tab.waitForExistence(timeout: 15))
            let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
            for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
            XCTAssertTrue(row.exists); row.tap()
        }
        open()
        let star = app.buttons["episode-star-0"]
        XCTAssertTrue(star.waitForExistence(timeout: 10))
        XCTAssertEqual(star.value as? String, "Partially saved")
        XCTAssertEqual(star.frame.width, 44, accuracy: 0.000001)
        XCTAssertEqual(star.frame.height, 44, accuracy: 0.000001)
        XCTAssertEqual(app.buttons.matching(identifier: "episode-star-0").count, 1)
        XCTAssertEqual(app.buttons.matching(identifier: "episode-unit-menu-0").count, 1)
        XCTAssertTrue(app.staticTexts["0:00–0:02"].exists)
        let firstTranslation = app.staticTexts["Один"]
        let secondSource = app.staticTexts.matching(NSPredicate(format: "label == %@", "Echo Echo.")).firstMatch
        XCTAssertLessThan(firstTranslation.frame.maxY, secondSource.frame.minY, "Each legacy constituent must remain paired with its own translation")

        capture(app, "actual-go-legacy-mixed")
        app.buttons["episode-open-search"].tap()
        let search = app.textFields["episode-search"]
        search.tap(); search.typeText("Echo")
        let next = app.buttons["episode-next-match"]
        next.tap()
        XCTAssertTrue(app.staticTexts["1 / 2"].exists)
        next.tap()
        XCTAssertTrue(app.staticTexts["2 / 2"].exists, "Three occurrences in two constituents produce two row-navigation stops")
        next.tap()
        XCTAssertTrue(app.staticTexts["1 / 2"].exists, "Navigation wraps without changing membership or annotating")
        let searched = try await control("state")
        XCTAssertEqual((searched["requests"] as? [String])?.filter { $0.hasPrefix("PUT ") || $0.hasPrefix("POST ") }.count, 0)
        capture(app, "actual-go-search-navigation")
        _ = try await control("fail-read")
        star.tap()
        let error = app.buttons["podcast-detail-error"]
        XCTAssertTrue(error.waitForExistence(timeout: 5))
        XCTAssertEqual(error.label, "Saved. Refresh failed; retry to confirm the latest marks.")
        XCTAssertEqual(star.value as? String, "Saved")
        let state = try await control("state")
        XCTAssertEqual((state["marks"] as? [String: Any])?["favorite_segment_ids"] as? [Int], [0,1])
        XCTAssertEqual((state["requests"] as? [String])?.filter { $0.hasPrefix("PUT ") }.count, 1)
        capture(app, "actual-go-ack-retained")
        app.terminate(); open()
        XCTAssertTrue(star.waitForExistence(timeout: 10))
        XCTAssertEqual(star.value as? String, "Saved")
        capture(app, "actual-go-legacy-reload")
        app.terminate()
        _ = try await control("canonical")
        open()
        let canonicalSource = app.staticTexts.matching(NSPredicate(format: "label == %@", "Dr. Ada sieht 😀 é.")).firstMatch
        XCTAssertTrue(canonicalSource.waitForExistence(timeout: 10), "Wait for refreshed canonical source, not a cached legacy star with the same time range")
        XCTAssertTrue(star.waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["0:00–0:02"].exists)
        capture(app, "actual-go-canonical")
        app.terminate()
    }
}

// Fresh Release coverage for the changed native capability transport and
// whitespace-only cross-speaker provenance decoder, using actual Go HTTP.
extension CanonicalTranscriptUITests {
    @MainActor func testActualGoCapabilityWhitespaceProvenanceAndVersionPayload() async throws {
        _ = try await control("whitespace")
        let app = XCUIApplication()
        defer { app.terminate(); XCUIDevice.shared.orientation = .portrait }
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "canonical-http"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        XCUIDevice.shared.orientation = .portrait
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 15))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
        XCTAssertTrue(row.exists); row.tap()
        let source = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Hello.")).firstMatch
        XCTAssertTrue(source.waitForExistence(timeout: 10), "Cross-speaker whitespace provenance must decode through the app transport")
        let star = app.buttons["episode-star-0"]
        XCTAssertTrue(star.waitForExistence(timeout: 5))
        XCTAssertEqual(star.frame.width, 44, accuracy: 0.000001)
        XCTAssertEqual(star.frame.height, 44, accuracy: 0.000001)
        XCTAssertEqual(app.buttons.matching(identifier: "episode-star-0").count, 1)
        XCTAssertTrue(app.staticTexts["0:00–0:06"].exists)
        let translation = app.staticTexts["Whitespace provenance translation"]
        XCTAssertTrue(translation.exists)
        XCTAssertGreaterThanOrEqual(translation.frame.minY, source.frame.maxY - 1, "Narrow original and translation stack")
        capture(app, "actual-go-whitespace-narrow")
        app.buttons["episode-unit-menu-0"].tap()
        app.buttons["Save word"].tap()
        let term = app.textFields.firstMatch
        XCTAssertTrue(term.waitForExistence(timeout: 5)); term.tap(); term.typeText("Hello")
        app.buttons["Save"].tap()
        XCTAssertTrue(star.waitForExistence(timeout: 5))
        var state = try await control("state")
        let writes = (state["transport"] as? [[String: Any]] ?? []).filter { $0["path"] as? String == "/v1/learning/vocabulary" }
        XCTAssertEqual(writes.count, 1)
        let body = try XCTUnwrap(writes.first?["body"] as? [String: Any])
        XCTAssertEqual(body["source_version"] as? String, state["source_version"] as? String)
        XCTAssertEqual(body["quote"] as? String, " \nHello. \n\t")
        XCTAssertNil(body["from_utf16"])
        XCTAssertFalse((state["source_version"] as? String ?? "").isEmpty)
        XCTAssertEqual(writes.first?["owner"] as? String, state["owner"] as? String)
        XCTAssertFalse((state["owner"] as? String ?? "").isEmpty)
        capture(app, "actual-go-whitespace-versioned-word")
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons["podcast-add"].tap()
        let url = app.textFields["podcast-url"]
        XCTAssertTrue(url.waitForExistence(timeout: 5)); url.tap(); url.typeText("https://example.invalid/release-ui.mp3")
        let submit = app.buttons["podcast-submit"]
        XCTAssertTrue(submit.isEnabled); submit.tap()
        let closed = expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: submit)
        await fulfillment(of: [closed], timeout: 10)
        state = try await control("state")
        let imports = (state["transport"] as? [[String: Any]] ?? []).filter { $0["path"] as? String == "/v1/podcasts" && $0["method"] as? String == "POST" }
        XCTAssertEqual(imports.count, 1)
        XCTAssertEqual(imports.first?["capability"] as? String, "canonical-v1")
        XCTAssertEqual(Set((imports.first?["body"] as? [String: Any] ?? [:]).keys), Set(["url", "source_language"]))
        XCTAssertEqual(state["queued_canonical"] as? Int, 1)
        XCTAssertEqual(state["dispatch_attempts"] as? Int, 0)
        let payload = try JSONSerialization.data(withJSONObject: state, options: [.prettyPrinted, .sortedKeys])
        let evidence = XCTAttachment(data: payload, uniformTypeIdentifier: "public.json")
        evidence.name = "actual-go-capability-and-version-payload"; evidence.lifetime = .keepAlways; add(evidence)
        capture(app, "actual-go-capability-admission")
    }
}

// Keep rotation/layout inspection independent of the atomic-write/search flow.
// A failed layout assertion must not strand the next case in landscape.
extension CanonicalTranscriptUITests {
    @MainActor func testActualGoLegacyLayoutWideColumnsAndNarrowStack() async throws {
        _ = try await control("legacy")
        let app = XCUIApplication()
        XCUIDevice.shared.orientation = .portrait
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "canonical-http"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 15))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
        XCTAssertTrue(row.exists); row.tap()
        let source = app.staticTexts.matching(NSPredicate(format: "label == %@", "Echo")).firstMatch
        let translation = app.staticTexts["Один"]
        XCTAssertTrue(source.waitForExistence(timeout: 10))
        XCTAssertTrue(translation.exists)
        XCTAssertGreaterThanOrEqual(translation.frame.minY, source.frame.maxY - 1)
        capture(app, "actual-go-legacy-narrow-stack")
        XCUIDevice.shared.orientation = .landscapeLeft
        for _ in 0..<40 {
            if app.windows.firstMatch.frame.width > app.windows.firstMatch.frame.height { break }
            try await Task.sleep(for: .milliseconds(100))
        }
        XCTAssertGreaterThan(app.windows.firstMatch.frame.width, app.windows.firstMatch.frame.height)
        app.buttons["episode-open-time"].tap()
        let time = app.textFields["episode-time"]
        XCTAssertTrue(time.waitForExistence(timeout: 5))
        time.tap(); time.typeText("0:00"); app.buttons["episode-jump"].tap()
        XCTAssertTrue(source.waitForExistence(timeout: 5))
        XCTAssertTrue(translation.exists)
        if app.windows.firstMatch.frame.width >= 800 {
            XCTAssertLessThanOrEqual(source.frame.maxX, translation.frame.minX + 1)
        } else {
            XCTAssertGreaterThanOrEqual(translation.frame.minY, source.frame.maxY - 1)
        }
        capture(app, "actual-go-legacy-landscape")
        let state = try await control("state")
        XCTAssertEqual((state["requests"] as? [String])?.filter { $0.hasPrefix("PUT ") || $0.hasPrefix("POST ") }.count, 0)
    }
}
