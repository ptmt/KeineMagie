import XCTest

final class CoachPresentationUITests: XCTestCase {
    @MainActor func testFiveLocaleLargestDarkHistory() {
        for (locale, label) in [("en", "Awaiting answer"), ("de", "Antwort ausstehend"), ("ru", "Ожидает ответа"), ("es", "Esperando respuesta"), ("fr", "En attente de réponse")] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-history"
            app.launchArguments = ["-AppleLanguages", "(\(locale))", "-AppleLocale", locale, "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
            app.launch()
            let tab = app.tabBars.buttons[locale == "ru" ? "Тренер" : locale == "es" ? "Entrenador" : "Coach"]
            XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
            XCTAssertTrue(app.textFields["coach-answer-history-waiting"].waitForExistence(timeout: 8))
            XCTAssertFalse(app.staticTexts[label].exists, "Editable answer replaces redundant status")
            XCTAssertTrue(app.textFields["coach-answer-history-waiting"].isHittable)
            XCTAssertLessThanOrEqual(app.otherElements["coach-composer-container"].frame.maxX, app.frame.maxX)
            let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "coach-history-largest-dark-" + locale; shot.lifetime = .keepAlways; add(shot)
            app.terminate()
        }
    }
    @MainActor func testHistoryBottomEarlierAndOwnSend() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-history"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10)); app.tabBars.buttons["Coach"].tap()
        let waiting = app.textFields["coach-answer-history-waiting"]
        XCTAssertTrue(waiting.waitForExistence(timeout: 10))
        XCTAssertTrue(waiting.isHittable, "Initial long history must open at actual bottom")
        XCTAssertFalse(app.staticTexts["Archived synthetic exercise 0"].exists)
        XCTAssertFalse(app.buttons["Source"].exists)
        XCTAssertTrue(app.buttons["coach-actions"].exists)
        XCTAssertFalse(app.buttons["coach-reveal"].exists)
        let initial = XCTAttachment(screenshot: app.screenshot()); initial.name = "coach-history-initial-bottom"; initial.lifetime = .keepAlways; add(initial)
        app.scrollViews.firstMatch.swipeDown()
        XCTAssertTrue(app.buttons["coach-latest"].waitForExistence(timeout: 5))
        let composer = app.coachMessageField; composer.tap(); composer.typeText("preserve draft")
        XCTAssertTrue(app.buttons["coach-latest"].exists, "Typing while reading must not jump")
        app.buttons["coach-send"].tap()
        let arrival = app.staticTexts["Synthetic arrival at the actual bottom."]
        XCTAssertTrue(arrival.waitForExistence(timeout: 8)); XCTAssertTrue(arrival.isHittable)
        let sent = XCTAttachment(screenshot: app.screenshot()); sent.name = "coach-history-own-send-bottom"; sent.lifetime = .keepAlways; add(sent)
        let earlier = app.buttons["coach-earlier"]
        for _ in 0..<18 {
            if earlier.isHittable && earlier.frame.minY >= app.navigationBars.firstMatch.frame.maxY + 4 { break }
            app.scrollViews.firstMatch.swipeDown()
        }
        XCTAssertTrue(earlier.isHittable)
        XCTAssertGreaterThanOrEqual(earlier.frame.height, 44)
        XCTAssertGreaterThanOrEqual(earlier.frame.minY, app.navigationBars.firstMatch.frame.maxY + 4)
        earlier.tap()
        XCTAssertTrue(app.staticTexts["Archived synthetic exercise 0"].waitForExistence(timeout: 5))
        let archived = XCTAttachment(screenshot: app.screenshot()); archived.name = "coach-history-earlier-revealed"; archived.lifetime = .keepAlways; add(archived)
        app.buttons["coach-latest"].tap(); XCTAssertTrue(arrival.isHittable)
    }
    @MainActor func testLargeArchiveHasBoundedRenderedPage() {
        for count in [200, 1000] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-history"
            app.launchEnvironment["KM_COACH_ARCHIVE_COUNT"] = String(count)
            app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
            let start = Date()
            app.launch(); XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10)); app.tabBars.buttons["Coach"].tap()
            XCTAssertTrue(app.textFields["coach-answer-history-waiting"].waitForExistence(timeout: 15))
            XCTAssertTrue(app.textFields["coach-answer-history-waiting"].isHittable)
            let initialSeconds = Date().timeIntervalSince(start)
            let earlier = app.buttons["coach-earlier"]
            for _ in 0..<20 {
                if earlier.isHittable && earlier.frame.minY >= app.navigationBars.firstMatch.frame.maxY + 4 { break }
                app.scrollViews.firstMatch.swipeDown()
            }
            XCTAssertGreaterThanOrEqual(earlier.frame.height, 44, "Earlier must have a real native hit target, not only external layout padding")
            XCTAssertGreaterThanOrEqual(earlier.frame.minY, app.navigationBars.firstMatch.frame.maxY + 4, "Never tap an AX-hittable label hidden under system navigation")
            let reveal = Date(); earlier.tap()
            XCTAssertTrue(app.staticTexts["Archived synthetic exercise \(count - 50)"].waitForExistence(timeout: 10))
            XCTAssertFalse(app.staticTexts["Archived synthetic exercise 0"].exists)
            XCTAssertFalse(app.textFields["coach-answer-history-archived-\(count - 50)"].exists, "Only the open exercise owns the composer")
            let measurement = XCTAttachment(string: "count=\(count) initial_seconds=\(initialSeconds) reveal_seconds=\(Date().timeIntervalSince(reveal)) page=50")
            measurement.name = "coach-benchmark-\(count)"; measurement.lifetime = .keepAlways; add(measurement)
            app.terminate()
        }
    }
}
