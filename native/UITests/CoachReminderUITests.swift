import XCTest

final class CoachReminderUITests: XCTestCase {
    // Opt in on a disposable simulator to exercise iOS permission and delivery.
    @MainActor func testLocalReminderOpensCoach() throws {
        let mode = ProcessInfo.processInfo.environment["KM_COACH_REMINDER_TEST"]
        guard mode == "allow" || mode == "deny" else {
            throw XCTSkip("Set TEST_RUNNER_KM_COACH_REMINDER_TEST on a fresh simulator.")
        }
        continueAfterFailure = false
        let app = XCUIApplication()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let time = Calendar.current.dateComponents([.hour, .minute], from: Date().addingTimeInterval(110))
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-next"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_SIMULATOR_REMINDER_MINUTE"] = String(time.hour! * 60 + time.minute!)
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        let settings = app.buttons["main-settings"]
        XCTAssertTrue(settings.waitForExistence(timeout: 20))
        settings.tap()
        let toggle = app.switches["coach-reminder-toggle"].firstMatch
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        XCTAssertEqual(toggle.value as? String, "0")
        XCTAssertFalse(springboard.alerts.firstMatch.exists)
        toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        let alert = springboard.alerts.firstMatch
        if alert.waitForExistence(timeout: 5) {
            let action = mode == "allow" ? alert.buttons["Allow"] : alert.buttons.firstMatch
            action.tap()
        }
        if mode == "deny" {
            XCTAssertTrue(app.buttons["coach-reminder-settings"].waitForExistence(timeout: 8))
            XCTAssertEqual(toggle.value as? String, "0")
            return
        }
        XCTAssertTrue(app.datePickers["coach-reminder-time"].waitForExistence(timeout: 8))
        let settingsShot = XCTAttachment(screenshot: app.screenshot())
        settingsShot.name = "reminders"; settingsShot.lifetime = .keepAlways; add(settingsShot)
        app.buttons["Done"].tap()
        XCUIDevice.shared.press(.home)
        let banner = springboard.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "Time for a quick German exercise")).firstMatch
        XCTAssertTrue(banner.waitForExistence(timeout: 120))
        banner.tap()
        XCTAssertTrue(app.buttons["coach-skip-synthetic-coach"].waitForExistence(timeout: 15))
        settings.tap()
        XCTAssertTrue(app.datePickers["coach-reminder-time"].waitForExistence(timeout: 5))
        toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertFalse(app.datePickers["coach-reminder-time"].waitForExistence(timeout: 2))
    }
}
