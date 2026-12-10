import XCTest

final class SubscriptionDetailUITests: XCTestCase {
    @MainActor private func open(_ style: String, large: Bool = false, mode: String = "subscription-detail", locale: String = "en", playerToken: String? = nil) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SUBSCRIPTION_TRACE"] = "1"
        app.launchEnvironment["KM_SUBSCRIPTION_AUTH_DELAY"] = "1"
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        if let playerToken { app.launchEnvironment["KM_DICTATION_FIXTURE_TOKEN"] = playerToken }
        app.launchEnvironment["KM_SUBSCRIPTION_UI_APPEARANCE"] = style
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(\(locale))", "-AppleLocale", locale, "-UIUserInterfaceStyle", style]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        let tab = app.tabBars.buttons[locale == "ru" ? "Подкасты" : "Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
        let row = app.buttons["podcast-overview-synthetic-feed-000000001-episode-one"]
        XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
        XCTAssertTrue(app.navigationBars["Radio RTW"].waitForExistence(timeout: 5))
        return app
    }
    @MainActor func testCompositionCaptures() {
        for (style, large) in [("Dark", false), ("Light", false), ("Dark", true)] {
            let app = open(style, large: large)
            let shot = XCTAttachment(screenshot: app.screenshot())
            shot.name = "candidate-\(style)-\(large ? "AXXXL" : "normal")"
            shot.lifetime = .keepAlways; add(shot)
            app.terminate()
        }
    }
    @MainActor func testContentFirstHierarchyAndOverflow() {
        let app = open("Dark")
        let latest = app.staticTexts["Latest episode"]
        XCTAssertTrue(latest.exists)
        guard latest.exists else { return }
        let title = app.staticTexts["Das große Werkzeugwichteln"]
        XCTAssertLessThan(title.frame.minY, 220)
        let date = app.staticTexts["subscription-publication-episode-one"]
        XCTAssertTrue(date.exists)
        XCTAssertFalse(date.label.contains("+0100"))
        XCTAssertTrue(date.label.contains("2026"))
        let action = app.buttons["podcast-prepare-episode-one"]
        XCTAssertTrue(action.isEnabled)
        XCTAssertGreaterThanOrEqual(action.frame.height, 44)
        XCTAssertTrue(app.buttons["subscription-all-episodes"].isHittable)
        XCTAssertFalse(app.buttons["Refresh feed"].exists)
        app.buttons["subscription-actions"].tap()
        XCTAssertTrue(app.buttons["Refresh feed"].exists)
        app.buttons["Unsubscribe"].tap()
        XCTAssertTrue(app.buttons["Cancel"].waitForExistence(timeout: 3))
        app.buttons["Cancel"].tap()
        XCTAssertTrue(title.exists)
        XCTAssertEqual(app.tabBars.buttons.count, 4)
    }

    @MainActor func testEarlyCandidateCapture() {
        let app = open("Dark")
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = "early-candidate-full-composition"; shot.lifetime = .keepAlways; add(shot)
        XCTAssertTrue(app.staticTexts["Latest episode"].exists)
    }

    @MainActor private func audit(_ app: XCUIApplication, prepares: Int = 0, deletes: Int = 0) {
        XCTAssertEqual(app.staticTexts["subscription-fixture-audit"].label,
                       "owner=synthetic-ui-fixture;prepares=\(prepares);deletes=\(deletes);unexpected=0")
    }

    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = name; shot.lifetime = .keepAlways; add(shot)
    }
    @MainActor func testImportPendingDuplicateAndImportedReader() {
        let app = open("Dark")
        let action = app.buttons["podcast-prepare-episode-one"]
        action.tap()
        XCTAssertTrue(action.exists)
        XCTAssertFalse(action.isEnabled)
        XCTAssertTrue(action.label.contains("Queued"))
        capture(app, "pending-import")
        // Re-enter while the store's request is in flight; this route owns no task.
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let row = app.buttons["podcast-overview-synthetic-feed-000000001-episode-one"]
        XCTAssertTrue(row.waitForExistence(timeout: 3)); row.tap()
        let imported = app.buttons["subscription-imported-episode-one"]
        XCTAssertTrue(imported.waitForExistence(timeout: 10))
        XCTAssertEqual(imported.label, "Imported")
        XCTAssertFalse(action.exists)
        capture(app, "imported")
        app.buttons["subscription-all-episodes"].tap()
        XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["podcast-prepare-episode-one"].exists)
        XCTAssertTrue(app.buttons["podcast-prepare-episode-older"].exists)
        app.buttons["subscription-imported-episode-one"].tap()
        XCTAssertTrue(app.staticTexts["podcast-detail-title"].waitForExistence(timeout: 3))
        XCTAssertEqual(app.staticTexts["podcast-detail-title"].label, "Das große Werkzeugwichteln")
        XCTAssertEqual(app.tabBars.buttons.count, 4)
    }
    @MainActor func testRefreshSuccessFailureAndListNavigation() {
        for mode in ["subscription-detail", "subscription-detail-refresh-failure"] {
            let app = open("Light", mode: mode)
            let before = app.staticTexts["subscription-updated"].label
            app.buttons["subscription-actions"].tap()
            app.buttons["Refresh feed"].tap()
            if mode.hasSuffix("failure") {
                XCTAssertTrue(app.staticTexts["podcast.error"].waitForExistence(timeout: 5))
                XCTAssertEqual(app.staticTexts["subscription-updated"].label, before)
            } else {
                expectation(for: NSPredicate(format: "label != %@", before), evaluatedWith: app.staticTexts["subscription-updated"])
                waitForExpectations(timeout: 5)
            }
            XCTAssertTrue(app.staticTexts["Das große Werkzeugwichteln"].exists)
            capture(app, mode + "-refresh")
            app.buttons["subscription-all-episodes"].tap()
            XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].waitForExistence(timeout: 3))
            app.navigationBars.buttons.element(boundBy: 0).tap()
            XCTAssertTrue(app.buttons["subscription-all-episodes"].waitForExistence(timeout: 3))
            app.terminate()
        }
    }
    @MainActor func testImportFailureAndCapabilityGate() {
        for mode in ["subscription-detail-import-failure", "subscription-detail-unavailable"] {
            let app = open("Dark", mode: mode)
            let action = app.buttons["podcast-prepare-episode-one"]
            if mode.hasSuffix("unavailable") { XCTAssertFalse(action.isEnabled) }
            else {
                action.tap()
                expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: action)
                waitForExpectations(timeout: 10)
                XCTAssertTrue(app.staticTexts["Could not load or update podcasts. Please try again."].exists)
            }
            capture(app, mode)
            app.terminate()
        }
    }
    @MainActor func testConfirmedUnsubscribeReturnsAndEmptyFeed() {
        let app = open("Light")
        app.buttons["subscription-actions"].tap(); app.buttons["Unsubscribe"].tap()
        capture(app, "unsubscribe-confirmation")
        app.buttons["Unsubscribe"].tap()
        XCTAssertTrue(app.buttons["podcast-add"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.navigationBars["Radio RTW"].exists)
        audit(app, deletes: 1)
        app.terminate()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "subscription-detail-empty"
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Podcasts"].waitForExistence(timeout: 10)); app.tabBars.buttons["Podcasts"].tap()
        let feed = app.buttons["podcast-all-synthetic-feed-000000001"]
        XCTAssertTrue(feed.waitForExistence(timeout: 5)); feed.tap()
        XCTAssertTrue(app.staticTexts["No episodes imported."].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["subscription-actions"].exists)
        XCTAssertFalse(app.buttons["podcast-prepare-episode-one"].exists)
        capture(app, "empty-feed")
        audit(app)
    }

    @MainActor func testNestedAllEpisodesUnsubscribeCancelThenConfirm() {
        let app = open("Light")
        app.buttons["subscription-all-episodes"].tap()
        XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["subscription-all-episodes"].exists)
        audit(app)
        app.buttons["subscription-actions"].tap(); app.buttons["Unsubscribe"].tap()
        app.buttons["Cancel"].tap()
        XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].exists)
        XCTAssertTrue(app.navigationBars["Radio RTW"].exists)
        XCTAssertFalse(app.buttons["subscription-all-episodes"].exists)
        audit(app)
        capture(app, "nested-unsubscribe-cancel")
        app.buttons["subscription-actions"].tap(); app.buttons["Unsubscribe"].tap()
        app.buttons["Unsubscribe"].tap()
        XCTAssertTrue(app.buttons["podcast-add"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.navigationBars["Radio RTW"].exists)
        XCTAssertFalse(app.buttons["subscription-actions"].exists)
        XCTAssertFalse(app.buttons["podcast-all-synthetic-feed-000000001"].exists)
        XCTAssertEqual(app.tabBars.buttons.count, 4)
        audit(app, deletes: 1)
        capture(app, "nested-unsubscribe-confirm")
    }

    @MainActor private func openOlderFromOverview(_ app: XCUIApplication) {
        // Leave All episodes and the latest-episode destination. Open the older
        // episode's own overview route instead of treating visibility as a tap.
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let older = app.buttons["podcast-overview-synthetic-feed-000000001-episode-older"]
        for _ in 0..<4 { if older.isHittable { break }; app.swipeUp() }
        XCTAssertTrue(older.isHittable); older.tap()
        XCTAssertTrue(app.navigationBars["Radio RTW"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].exists)
        XCTAssertTrue(app.buttons["podcast-prepare-episode-older"].exists)
        XCTAssertFalse(app.buttons["podcast-prepare-episode-one"].exists)
        XCTAssertFalse(app.staticTexts["Das große Werkzeugwichteln"].exists)
        // Largest type on the SE places this separate List section below the
        // viewport. Materialize it through the same bounded user scroll as entry.
        let all = app.buttons["subscription-all-episodes"]
        for _ in 0..<6 {
            if all.isHittable && all.frame.maxY < app.tabBars.firstMatch.frame.minY - 8 { break }
            app.swipeUp()
        }
        XCTAssertTrue(app.buttons["subscription-all-episodes"].exists)
        XCTAssertTrue(all.isHittable)
        XCTAssertLessThan(all.frame.maxY, app.tabBars.firstMatch.frame.minY)
        XCTAssertEqual(app.tabBars.buttons.count, 4)
        audit(app)
    }

    @MainActor func testOlderEpisodeOpensWithoutPreparation() {
        let app = open("Dark")
        app.buttons["subscription-all-episodes"].tap()
        XCTAssertTrue(app.staticTexts["Older Radio RTW episode"].waitForExistence(timeout: 3))
        openOlderFromOverview(app)
        capture(app, "older-episode-opened")
    }

    @MainActor func testFiveLocalesAtLargestType() {
        let titles = ["de": "Neueste Folge", "en": "Latest episode", "ru": "Последний выпуск", "es": "Último episodio", "fr": "Dernier épisode"]
        for locale in ["de", "en", "ru", "es", "fr"] {
            let app = open("Dark", large: true, locale: locale)
            XCTAssertTrue(app.staticTexts[titles[locale]!].exists)
            let date = app.staticTexts["subscription-publication-episode-one"]
            XCTAssertTrue(date.exists)
            XCTAssertFalse(date.label.contains("+0100"))
            let action = app.buttons["podcast-prepare-episode-one"]
            for _ in 0..<4 { if action.isHittable { break }; app.swipeUp() }
            XCTAssertTrue(action.isHittable)
            XCTAssertGreaterThanOrEqual(action.frame.height, 44)
            XCTAssertLessThanOrEqual(action.frame.maxX, app.frame.maxX)
            capture(app, "largest-" + locale)
            let all = app.buttons["subscription-all-episodes"]
            for _ in 0..<6 {
                if all.isHittable && all.frame.maxY < app.tabBars.firstMatch.frame.minY - 8 { break }
                app.swipeUp()
            }
            XCTAssertTrue(all.isHittable)
            XCTAssertLessThan(all.frame.maxY, app.tabBars.firstMatch.frame.minY)
            capture(app, "largest-all-episodes-" + locale)
            all.tap()
            XCTAssertFalse(app.buttons["subscription-all-episodes"].exists)
            let older = app.staticTexts["Older Radio RTW episode"]
            // Native List materializes this row only after scrolling past the
            // first episode's large-type content on the SE.
            for _ in 0..<8 { if older.exists { break }; app.swipeUp() }
            XCTAssertTrue(older.waitForExistence(timeout: 3))
            openOlderFromOverview(app)
            capture(app, "largest-older-opened-" + locale)
            app.terminate()
        }
    }

    @MainActor func testRootPlayerRemainsOnSubscriptionDetail() throws {
        guard let root = ProcessInfo.processInfo.environment["KM_SUBSCRIPTION_PLAYER_FIXTURE"] else {
            throw XCTSkip("Requires the existing local generated-WAV fixture")
        }
        let data = try Data(contentsOf: URL(fileURLWithPath: root).appendingPathComponent("fixture.json"))
        let info = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: String])
        let app = open("Dark", mode: "subscription-detail-player", playerToken: try XCTUnwrap(info["native"]))
        app.tabBars.buttons["Dictation"].tap()
        app.buttons["dictation-add"].tap()
        let title = app.textFields["dictation-title"]
        XCTAssertTrue(title.waitForExistence(timeout: 5)); title.tap(); title.typeText("Subscription player fixture")
        let original = app.textViews["dictation-original"]
        original.tap(); original.typeText("Heute scheint die Sonne.")
        app.buttons["dictation-create"].tap()
        let transport = app.buttons["dictation-manual-transport"]
        XCTAssertTrue(transport.waitForExistence(timeout: 10))
        for _ in 0..<6 {
            if transport.frame.maxY < app.tabBars.firstMatch.frame.minY - 8 { break }
            app.swipeUp()
        }
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: transport)
        waitForExpectations(timeout: 10)
        transport.tap()
        expectation(for: NSPredicate(format: "label == 'Play' AND enabled == true"), evaluatedWith: transport)
        waitForExpectations(timeout: 15)
        transport.tap()
        expectation(for: NSPredicate(format: "label == 'Stop'"), evaluatedWith: transport)
        waitForExpectations(timeout: 5)
        app.tabBars.buttons["Podcasts"].tap()
        XCTAssertTrue(app.staticTexts["Das große Werkzeugwichteln"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.otherElements["dictation-player"].exists)
        XCTAssertEqual(app.buttons["dictation-player-open"].value as? String, "Playing")
        XCTAssertTrue(app.buttons["subscription-all-episodes"].isHittable)
        XCTAssertLessThan(app.buttons["subscription-all-episodes"].frame.maxY, app.otherElements["dictation-player"].frame.minY)
        XCTAssertEqual(app.tabBars.buttons.count, 4)
        capture(app, "subscription-with-root-player")
        app.buttons["dictation-play"].tap()
        expectation(for: NSPredicate(format: "value == 'Stopped'"), evaluatedWith: app.buttons["dictation-player-open"])
        waitForExpectations(timeout: 5)
        app.buttons["dictation-player-open"].tap()
        XCTAssertTrue(app.textViews["dictation-draft"].exists || app.textFields["dictation-draft"].exists)
    }

}
