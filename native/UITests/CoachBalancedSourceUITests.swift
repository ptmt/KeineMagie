import XCTest

/// Loopback real Go handlers and synthetic owner stores. No provider dispatch.
final class CoachBalancedSourceUITests: XCTestCase {
    private var evidence: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().appendingPathComponent("evidence/native-coach-reader")
    }
    private var readyPath: String { evidence.appendingPathComponent("balanced-ready.json").path }
    private func ledger() throws -> [[String: String]] {
        let data = try Data(contentsOf: evidence.appendingPathComponent("balanced-ledger.json"))
        let state = try JSONSerialization.jsonObject(with: data) as! [String: Any]
        XCTAssertEqual(state["provider_calls"] as? Int, 0)
        return state["requests"] as! [[String: String]]
    }
    @MainActor private func launch(_ family: String, late: Bool = false) throws -> XCUIApplication {
        let data = try Data(contentsOf: URL(fileURLWithPath: readyPath))
        let ready = try JSONSerialization.jsonObject(with: data) as! [String: String]
        let base = ready["url"]!
        let (_, response) = try synchronousGET(base + "/__fixture/select?family=" + family)
        XCTAssertEqual(response.statusCode, 200)
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-balanced-local"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_BALANCED_FIXTURE_URL"] = base
        if late { app.launchEnvironment["KM_BALANCED_LATE_SOURCE"] = "1" }
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Coach"].tap()
        XCTAssertTrue(app.textFields["coach-answer-balanced-browser"].waitForExistence(timeout: 10))
        return app
    }
    private func synchronousGET(_ raw: String) throws -> (Data, HTTPURLResponse) {
        let lock = NSLock()
        nonisolated(unsafe) var result: Result<(Data, HTTPURLResponse), Error>?
        let done = DispatchSemaphore(value: 0)
        URLSession.shared.dataTask(with: URL(string: raw)!) { data, response, error in
            lock.lock(); defer { lock.unlock(); done.signal() }
            if let error { result = .failure(error) }
            else { result = .success((data!, response as! HTTPURLResponse)) }
        }.resume()
        guard done.wait(timeout: .now() + 10) == .success else { throw URLError(.timedOut) }
        return try result!.get()
    }
    @MainActor private func capture(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot()); shot.name = name; shot.lifetime = .keepAlways; add(shot)
    }
    @MainActor private func open(_ app: XCUIApplication) {
        app.buttons["coach-actions"].tap()
        app.buttons["coach-reveal"].tap()
        let menu = app.buttons["coach-source-menu-balanced-browser"]
        XCTAssertTrue(menu.waitForExistence(timeout: 8))
        XCTAssertFalse(app.buttons["coach-source-balanced-browser"].exists, "Original action lives only in the native menu")
        XCTAssertGreaterThanOrEqual(menu.frame.height, 43.99)
        XCTAssertGreaterThanOrEqual(menu.frame.width, 43.99)
        let before = try! ledger()
        menu.tap()
        capture("source-menu-open")
        let after = try! ledger()
        // Quiet viewport receipts may arrive; opening the menu must never read a source or reveal it.
        XCTAssertEqual(after.filter { $0["method"] == "GET" }, before.filter { $0["method"] == "GET" })
        XCTAssertEqual(after.filter { $0["action"] == "reveal" }, before.filter { $0["action"] == "reveal" })
        XCTAssertTrue(app.buttons["coach-source-balanced-browser"].exists)
        app.buttons["coach-source-balanced-browser"].tap()
    }
    @MainActor private func navigate(_ family: String, label: String) throws {
        let app = try launch(family)
        let answer = app.textFields["coach-answer-balanced-browser"]
        answer.tap(); answer.typeText("retained answer")
        app.buttons["coach-ask"].tap()
        let draft = app.textFields["coach-composer"]
        draft.tap(); draft.typeText("retained discussion")
        XCTAssertTrue(app.staticTexts[label].exists)
        capture(family + "-label-draft")
        open(app)
        if family == "translation" {
            XCTAssertTrue(app.buttons["followup-done"].waitForExistence(timeout: 10))
            XCTAssertTrue(app.staticTexts["Ich warte auf den Bus."].exists)
            capture(family + "-exact-original")
            app.buttons["followup-done"].tap()
        } else if family == "dictation" {
            XCTAssertTrue(app.navigationBars["Synthetic balanced dictation"].waitForExistence(timeout: 10))
            capture(family + "-exact-original")
            app.navigationBars.buttons["BackButton"].tap()
        } else {
            XCTAssertTrue(app.buttons["episode-section-picker"].waitForExistence(timeout: 10))
            XCTAssertTrue(app.buttons["episode-section-picker"].label.contains(family == "vocabulary" ? "Vocabulary" : "Transcript"))
            XCTAssertTrue(app.staticTexts[family == "vocabulary" ? "Paket" : "Ich muss das Paket abholen."].waitForExistence(timeout: 8))
            capture(family + "-exact-original")
            app.navigationBars.buttons["BackButton"].tap()
        }
        app.tabBars.buttons["Coach"].tap()
        XCTAssertEqual(draft.value as? String, "retained discussion")
        app.buttons["coach-back-to-answer"].tap()
        XCTAssertEqual(answer.value as? String, "retained answer")
        capture(family + "-back-retained-exercise")
        app.terminate()
    }
    @MainActor func testTranslationSourceBackRetainsDraftAndExercise() throws { try navigate("translation", label: "Saved translation") }
    @MainActor func testDictationSourceBackRetainsDraftAndExercise() throws { try navigate("dictation", label: "Dictation reference") }
    @MainActor func testPodcastSourceBackRetainsDraftAndExercise() throws { try navigate("podcast", label: "Starred podcast passage") }
    @MainActor func testVocabularySourceBackRetainsDraftAndExercise() throws { try navigate("vocabulary", label: "Saved vocabulary context") }
    @MainActor func testLateSourceCannotNavigateAfterReplacementOwner() throws {
        let app = try launch("dictation", late: true)
        open(app)
        XCUIDevice.shared.press(.home); app.activate()
        XCTAssertTrue(app.textViews["translator-input"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Coach"].tap()
        let draft = app.textFields["coach-composer"]
        XCTAssertTrue(draft.waitForExistence(timeout: 8)); draft.tap(); draft.typeText("replacement owner draft")
        let stale = expectation(for: NSPredicate(format: "exists == true"), evaluatedWith: app.navigationBars["Synthetic balanced dictation"])
        stale.isInverted = true; wait(for: [stale], timeout: 15)
        XCTAssertEqual(draft.value as? String, "replacement owner draft")
        XCTAssertFalse(app.textFields["coach-answer-balanced-browser"].exists)
        capture("late-source-owner-isolation")
        app.terminate()
    }
    @MainActor func testLateSourceCannotNavigateAfterLogout() throws {
        let app = try launch("dictation", late: true)
        open(app)
        app.tabBars.buttons["Translator"].tap(); app.buttons["main-settings"].tap(); app.buttons["ChatGPT"].tap()
        app.buttons["Sign out"].tap()
        XCTAssertTrue(app.tabBars.firstMatch.waitForNonExistence(timeout: 8))
        let stale = expectation(for: NSPredicate(format: "exists == true"), evaluatedWith: app.navigationBars["Synthetic balanced dictation"])
        stale.isInverted = true; wait(for: [stale], timeout: 15)
        XCTAssertFalse(app.textFields["coach-answer-balanced-browser"].exists)
        capture("late-source-logout-isolation")
        app.terminate()
    }
}
