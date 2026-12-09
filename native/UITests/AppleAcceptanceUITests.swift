import XCTest

/// Rendered production RootView with explicit synthetic transport and injected presenter.
final class AppleAcceptanceUITests: XCTestCase {
    private func launch(real: Bool = false) -> XCUIApplication {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "apple-acceptance"
        if real { app.launchEnvironment["KM_APPLE_REAL_PRESENTATION"] = "1" }
        app.launchArguments = ["-AppleLanguages", "(de)", "-AppleLocale", "de_DE"]
        app.launch()
        XCTAssertTrue(app.buttons["Mit Apple anmelden"].waitForExistence(timeout: 10))
        XCTAssertNotEqual(owner(app), "owner0")
        return app
    }
    private func owner(_ app: XCUIApplication) -> String {
        let value = app.staticTexts["apple-status"].label.split(separator: " ").first { $0.hasPrefix("owner") }
        XCTAssertNotNil(value)
        return value.map(String.init) ?? "missing-owner"
    }
    private func status(_ app: XCUIApplication, _ value: String, timeout: Double = 5) {
        let element = app.staticTexts["apple-status"]
        XCTAssertTrue(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: NSPredicate(format: "label CONTAINS %@", value), object: element)], timeout: timeout) == .completed, element.label)
    }
    private func shot(_ app: XCUIApplication, _ name: String) {
        let a = XCTAttachment(screenshot: app.screenshot()); a.name = name; a.lifetime = .keepAlways; add(a)
    }
    func testRootStateOwnerSurvivesNativeButtonGenerationReplacement() {
        let app = launch()
        let initialOwner = owner(app)
        app.buttons["Mit Apple anmelden"].tap()
        status(app, "preparing"); status(app, "c1 p0")
        XCTAssertEqual(owner(app), initialOwner)
        app.buttons["Challenge"].tap()
        status(app, "authorizing"); status(app, "c1 p1 e0 t0 i0")
        XCTAssertEqual(owner(app), initialOwner)
        app.buttons["Abbrechen"].tap(); status(app, "signedOut")
        XCTAssertEqual(owner(app), initialOwner)
        shot(app, "Root-State-owner-survives-native-button-generation-replacement")
    }
    func testFreshUnsavedUnicodeSurvivesRenderedGenerationReplacement() {
        let app = launch()
        let draft = app.textViews["translator-input"]
        draft.tap()
        let text = "Frisch Привет café 🧪 漢字 e\u{301}"
        draft.typeText(text)
        XCTAssertEqual(draft.value as? String, text)
        // Fixture holds the exact final typed snapshot until explicitly released.
        app.buttons["Burst"].tap()
        status(app, "preparing"); status(app, "c1 p0")
        XCTAssertEqual(draft.value as? String, text)
        app.buttons["Challenge"].tap()
        status(app, "authorizing"); status(app, "c1 p1 e0 t0 i0")
        XCTAssertEqual(draft.value as? String, text)
        app.buttons["Abbrechen"].tap()
        status(app, "signedOut")
        XCTAssertEqual(draft.value as? String, text)
        shot(app, "synthetic-fresh-unsaved-Unicode-after-cancel")
        app.buttons["Release writes"].tap()
    }
    func testNavigationReplacementRapidTapsCancelRetryAndOldCallbacks() {
        let app = launch()
        let initialOwner = owner(app)
        app.buttons["Synthetic destination"].tap()
        XCTAssertTrue(app.staticTexts["apple-destination"].waitForExistence(timeout: 3))
        app.buttons["Burst"].tap()
        status(app, "preparing"); status(app, "c1 p0")
        XCTAssertFalse(app.staticTexts["apple-destination"].exists)
        XCTAssertTrue(app.textViews["translator-input"].exists)
        app.buttons["Abbrechen"].tap(); status(app, "signedOut")
        app.buttons["Challenge"].tap(); status(app, "p0 e0 t0 i0")
        app.buttons["Burst"].tap(); status(app, "c2 p0")
        app.buttons["Challenge"].tap(); status(app, "authorizing"); status(app, "p1 e0")
        XCTAssertEqual(owner(app), initialOwner)
        app.buttons["Abbrechen"].tap(); status(app, "signedOut")
        app.buttons["Burst"].tap(); status(app, "c3 p1")
        app.buttons["Challenge"].tap(); status(app, "p2 e0")
        app.buttons["Old callback"].tap(); status(app, "authorizing"); status(app, "p2 e0 t0 i0")
        app.buttons["Credential"].tap(); status(app, "exchanging"); status(app, "e1 t0 i0")
        app.buttons["Abbrechen"].tap(); status(app, "signedOut")
        app.buttons["Exchange"].tap(); status(app, "signedOut"); status(app, "e1 t0 i0")
        shot(app, "synthetic-navigation-retry-old-callback-exchange-fence")
    }
    func testInactivePreservesAuthorizationBackgroundCancelsAndAllowsRetry() {
        let app = launch()
        app.buttons["Burst"].tap(); status(app, "c1 p0")
        app.buttons["Challenge"].tap(); status(app, "authorizing")
        app.buttons["Inactive"].tap(); status(app, "authorizing"); status(app, "p1 e0 t0 i0")
        app.buttons["Active"].tap(); status(app, "authorizing")
        app.buttons["Background"].tap(); status(app, "signedOut")
        app.buttons["Active"].tap()
        app.buttons["Burst"].tap(); status(app, "c2 p1")
        app.buttons["Challenge"].tap(); status(app, "authorizing"); status(app, "p2 e0")
        app.buttons["Actual scene"].tap()
        XCUIDevice.shared.press(.home); app.activate()
        status(app, "signedOut")
        app.buttons["Old callback"].tap(); status(app, "e0 t0 i0")
        shot(app, "synthetic-scene-transitions-and-actual-home-background")
    }
    func testDelayedChallengeRejectsWindowDetachedDuringChallenge() {
        let app = launch()
        app.buttons["Secondary window"].tap()
        app.buttons["Burst"].tap(); status(app, "preparing"); status(app, "c1 p0")
        status(app, "anchor=eligible")
        shot(app, "UIKit-window-attached-and-eligible-during-held-challenge")
        app.buttons["Detach now"].tap()
        status(app, "preparing"); status(app, "anchor=detached")
        shot(app, "UIKit-window-scene-detached-before-challenge-release")
        app.buttons["Challenge"].tap()
        status(app, "signedOut"); status(app, "p0 e0 t0 i0")
        app.buttons["Attached"].tap()
        app.buttons["Burst"].tap(); status(app, "c2 p0")
        app.buttons["Challenge"].tap(); status(app, "authorizing"); status(app, "p1 e0")
        app.buttons["Abbrechen"].tap()
        shot(app, "synthetic-detached-window-rejected-attached-retry")
    }
    func testActualRootDisappearanceCancelsAndFencesCallback() {
        let app = launch()
        app.buttons["Burst"].tap(); status(app, "c1 p0")
        app.buttons["Challenge"].tap(); status(app, "authorizing"); status(app, "p1 e0")
        app.buttons["Remove root"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic root removed"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.textViews["translator-input"].exists)
        app.buttons["Restore root"].tap(); status(app, "signedOut")
        app.buttons["Old callback"].tap(); status(app, "e0 t0 i0")
        app.buttons["Burst"].tap(); status(app, "c2 p1")
        app.buttons["Challenge"].tap(); status(app, "authorizing"); status(app, "p2 e0")
        app.buttons["Abbrechen"].tap()
        shot(app, "synthetic-actual-SwiftUI-root-disappearance-retry")
    }
    func testBoundedRealApplePresentationAttempt() throws {
        guard ProcessInfo.processInfo.environment["KM_RUN_REAL_APPLE_ATTEMPT"] == "1" else {
            throw XCTSkip("Real Apple presentation requires explicit opt-in; synthetic UI is the default")
        }
        let app = launch(real: true)
        app.buttons["Mit Apple anmelden"].tap(); status(app, "preparing")
        app.buttons["Challenge"].tap()
        // Observation only: do not enter credentials or accept system actions.
        let system = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        _ = system.buttons["Cancel"].waitForExistence(timeout: 8)
        status(app, "t0 i0")
        shot(app, "REAL-presenter-app-observation")
        let a = XCTAttachment(screenshot: XCUIScreen.main.screenshot()); a.name = "REAL-presenter-full-screen"; a.lifetime = .keepAlways; add(a)
        let tree = XCTAttachment(string: "APP\n" + app.debugDescription + "\nSYSTEM\n" + system.debugDescription)
        tree.name = "REAL-presenter-accessibility-observation"; tree.lifetime = .keepAlways; add(tree)
        app.terminate()
    }
}
