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
        let russian = !definite && !invalid
        app.launchArguments = ["-AppleLanguages", russian ? "(ru)" : "(en)", "-AppleLocale", russian ? "ru_RU" : "en_US"]
        app.launch()
        defer { app.terminate() }
        @MainActor func capture(_ name: String) {
            let shot = XCTAttachment(screenshot: app.screenshot())
            shot.name = name; shot.lifetime = .keepAlways; add(shot)
        }
        let tab = app.tabBars.buttons[russian ? "Подкасты" : "Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
        let row = app.buttons["podcast-overview-synthetic-feed-000000001-overview-0"]
        XCTAssertTrue(row.waitForExistence(timeout: 5))
        XCTAssertTrue(row.label.contains(russian ? "Перевод приостановлен" : "Translation paused"))
        let open = app.buttons["translation-details"]
        XCTAssertEqual(open.label, russian ? "Подробнее" : "Details")
        XCTAssertGreaterThanOrEqual(open.frame.height, 44)
        capture("paused")
        open.tap()
        let retry = app.buttons["translation-continue"]
        XCTAssertTrue(retry.waitForExistence(timeout: 3))
        XCTAssertTrue(retry.isEnabled)
        XCTAssertEqual(retry.label, russian ? "Продолжить перевод" : "Continue translation")
        XCTAssertEqual(app.buttons.matching(identifier: "translation-continue").count, 1)
        XCTAssertFalse(app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'translation-batch-'")).firstMatch.exists)
        XCTAssertFalse(app.alerts.firstMatch.exists)
        if russian {
            XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS '304'")).firstMatch.exists)
        }
        capture("details")
        app.buttons["translation-close"].tap()
        XCTAssertTrue(retry.waitForNonExistence(timeout: 3))
        XCTAssertTrue(open.exists)
        row.tap()
        XCTAssertTrue(app.staticTexts["Synthetic saved passage at zero"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["podcast-detail-error"].exists)
        capture("reader")
        app.buttons["episode-section-summary"].tap()
        XCTAssertTrue(app.staticTexts["Saved summary"].waitForExistence(timeout: 4))
        open.tap()
        XCTAssertTrue(retry.waitForExistence(timeout: 3))
        XCTAssertTrue(retry.isEnabled)
        retry.tap()
        XCTAssertTrue(retry.waitForNonExistence(timeout: 3))
        XCTAssertFalse(app.alerts.firstMatch.exists)
        XCTAssertTrue(app.buttons["podcast-detail-cancel"].waitForExistence(timeout: 9))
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
            let retry = app.buttons["translation-continue"]
            XCTAssertFalse(retry.exists)
            if mode != "recovering" {
                XCTAssertTrue(row.label.contains("Перевод приостановлен"))
                app.buttons["translation-details"].tap()
                if mode == "failed" {
                    XCTAssertTrue(retry.waitForExistence(timeout: 3))
                } else {
                    XCTAssertTrue(app.staticTexts["Сейчас продолжить перевод нельзя."].waitForExistence(timeout: 3))
                    XCTAssertFalse(retry.exists)
                }
            } else {
                XCTAssertTrue(row.label.contains("Повторяем…"))
            }
            let shot = XCTAttachment(screenshot: app.screenshot())
            shot.name = "recovery-" + mode; shot.lifetime = .keepAlways; add(shot)
            if mode == "failed" {
                retry.tap()
                expectation(for: NSPredicate(format: "label CONTAINS %@", "В очереди"), evaluatedWith: row)
                waitForExpectations(timeout: 5)
                XCTAssertTrue(row.label.contains("В очереди"))
            }
            app.terminate()
        }
    }
}
