import XCTest

final class PodcastRecoveryUITests: XCTestCase {
    @MainActor func testScopedRecovery() throws {
        try exerciseBatch(definite: false)
    }
    @MainActor func testDefiniteRejection() throws {
        try exerciseBatch(definite: true)
    }
    @MainActor func testCompletedInvalidResponse() throws {
        try exerciseBatch(definite: false, invalid: true)
    }
    @MainActor private func exerciseBatch(definite: Bool, invalid: Bool = false) throws {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = definite ? "podcast-overview-recovery-rejected" : invalid ? "podcast-overview-recovery-invalid" : "podcast-overview-recovery-old"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        defer { app.terminate() }
        @MainActor func capture(_ name: String) {
            let shot = XCTAttachment(screenshot: app.screenshot())
            shot.name = name; shot.lifetime = .keepAlways; add(shot)
        }
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
        let row = app.buttons["podcast-overview-synthetic-feed-000000001-overview-0"]
        XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
        let open = app.buttons["translation-options"]
        let banner = app.buttons["podcast-detail-error"]
        XCTAssertTrue(banner.waitForExistence(timeout: 4))
        banner.tap()
        XCTAssertTrue(open.waitForExistence(timeout: 4))
        app.buttons["episode-done"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic saved passage at zero"].waitForExistence(timeout: 4))
        capture("reader")
        app.buttons["episode-section-summary"].tap()
        XCTAssertTrue(app.staticTexts["Saved summary"].waitForExistence(timeout: 4))
        XCTAssertFalse(app.buttons["Retry"].exists)
        app.buttons["episode-error-indicator"].tap()
        open.tap()
        let retry = app.buttons["translation-batch-one"]
        XCTAssertTrue(retry.waitForExistence(timeout: 3)); XCTAssertTrue(retry.label.contains("2–3, 5"))
        XCTAssertFalse(app.buttons["translation-continue"].exists)
        capture("options")
        retry.tap()
        let alert = app.alerts.firstMatch
        XCTAssertTrue(alert.waitForExistence(timeout: 3))
        XCTAssertTrue(alert.staticTexts.containing(NSPredicate(format: "label CONTAINS 'personal quota'")).firstMatch.exists)
        XCTAssertTrue(alert.staticTexts.containing(NSPredicate(format: "label CONTAINS '2–3, 5'")).firstMatch.exists)
        XCTAssertEqual(alert.staticTexts.containing(NSPredicate(format: "label CONTAINS 'rejected this batch'")).firstMatch.exists, definite)
        XCTAssertEqual(alert.staticTexts.containing(NSPredicate(format: "label CONTAINS 'again'")).firstMatch.exists, !definite)
        XCTAssertEqual(alert.staticTexts.containing(NSPredicate(format: "label CONTAINS 'unusable'")).firstMatch.exists, invalid)
        capture("consent")
        alert.buttons["Cancel"].tap()
        retry.tap(); alert.buttons["Retry"].tap()
        XCTAssertFalse(open.exists)
        XCTAssertTrue(retry.waitForNonExistence(timeout: 1))
        XCTAssertTrue(app.staticTexts["Submitting request…"].exists)
        capture("pending")
        XCTAssertTrue(app.buttons["podcast-detail-cancel"].waitForExistence(timeout: 6))
        XCTAssertTrue(app.staticTexts["Saved summary"].exists)
        XCTAssertFalse(app.buttons["Retry"].exists)
        capture("queued")
    }
    @MainActor func testSavedProgressRecoveryAndUncertainty() {
        for mode in ["failed", "recovering", "uncertain"] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "podcast-overview-recovery-" + mode
            app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru"]
            app.launch()
            let tab = app.tabBars.buttons["Подкасты"]
            XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
            let row = app.buttons["podcast-overview-synthetic-feed-000000001-overview-0"]
            XCTAssertTrue(row.waitForExistence(timeout: 5))
            XCTAssertTrue(row.label.filter { !$0.isWhitespace }.contains("1816/1848"))
            let retry = app.buttons["Продолжить перевод"].firstMatch
            if mode == "failed" {
                XCTAssertTrue(row.label.contains("Сохранена часть перевода"))
                XCTAssertTrue(retry.exists && retry.isEnabled)
                XCTAssertGreaterThanOrEqual(retry.frame.height, 44)
            } else {
                XCTAssertFalse(retry.exists)
                XCTAssertTrue(row.label.contains(mode == "recovering" ? "Повторяем…" : "Повторная отправка заблокирована"))
            }
            let shot = XCTAttachment(screenshot: app.screenshot())
            shot.name = "recovery-" + mode; shot.lifetime = .keepAlways; add(shot)
            if mode == "failed" {
                retry.tap()
                expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: retry)
                waitForExpectations(timeout: 5)
                XCTAssertTrue(row.label.contains("В очереди"))
            }
            app.terminate()
        }
    }
}
