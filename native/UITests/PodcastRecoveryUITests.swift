import XCTest

final class PodcastRecoveryUITests: XCTestCase {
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
                XCTAssertTrue(row.label.contains("Перевод сохранён"))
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
