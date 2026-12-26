import XCTest

/// Synthetic transport only; exercises the actual Release view and recheck confirmation.
final class CoachClueReleaseUITests: XCTestCase {
    @MainActor func testClueRemainsVisibleAcrossCheckAndExplicitRecheck() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-stable"
        app.launchEnvironment["KM_COACH_STABLE_CLUE"] = "1"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Coach"].tap()
        let clue = app.staticTexts["coach-clue-stable-word"]
        XCTAssertTrue(clue.waitForExistence(timeout: 10))
        guard clue.exists else { return }
        XCTAssertEqual(clue.label, "a period of practical work experience")
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == %@", clue.label)).count, 1)
        let answer = app.textFields["coach-answer-stable-word"]
        XCTAssertTrue(answer.waitForExistence(timeout: 5))
        answer.tap(); answer.typeText("  Traineeship  ")
        app.buttons["coach-check-stable-word"].tap()
        XCTAssertTrue(app.buttons["coach-stop"].waitForExistence(timeout: 3))
        XCTAssertTrue(clue.exists)
        let retry = app.buttons["Retry checking"]
        guard retry.waitForExistence(timeout: 15) else { return XCTFail("Missing visible retry") }
        XCTAssertTrue(retry.isHittable)
        XCTAssertLessThan(retry.frame.maxY, app.textFields["coach-composer"].frame.minY)
        XCTAssertTrue(app.staticTexts["Assessment unavailable"].exists)
        XCTAssertTrue(app.staticTexts["Your answer is saved. No skill evidence was added."].exists)
        XCTAssertEqual(app.staticTexts.matching(identifier: "Your answer").count, 2)
        XCTAssertEqual(app.staticTexts["coach-submitted-stable-word"].label, "  Traineeship  ")
        XCTAssertTrue(clue.exists)
        XCTAssertFalse(app.staticTexts["Complete the sentence."].exists)
        let source = app.buttons["coach-source-menu-stable-word"]
        XCTAssertTrue(source.exists)
        XCTAssertGreaterThanOrEqual(source.frame.width, 80)
        XCTAssertLessThan(source.frame.minY - clue.frame.maxY, 18)
        capture(app, "clue-checked")
        retry.tap()
        let confirmation = app.buttons["Check again with AI"]
        XCTAssertFalse(app.buttons["coach-stop"].exists)
        XCTAssertTrue(confirmation.waitForExistence(timeout: 5))
        confirmation.tap()
        XCTAssertTrue(app.buttons["coach-stop"].waitForExistence(timeout: 3))
        XCTAssertTrue(clue.exists)
        XCTAssertTrue(app.staticTexts["Recheck kept the exact answer and clue."].waitForExistence(timeout: 15))
        XCTAssertEqual(app.staticTexts["coach-submitted-stable-word"].label, "  Traineeship  ")
        XCTAssertTrue(clue.exists)
        XCTAssertFalse(retry.exists)
        capture(app, "clue-rechecked")
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = name; shot.lifetime = .keepAlways; add(shot)
    }
}
