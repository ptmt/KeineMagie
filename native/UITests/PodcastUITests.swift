import XCTest

final class PodcastUITests: XCTestCase {
    @MainActor func testKM002PullRefreshPendingSuccessAndFailure() {
        for mode in ["podcast-populated", "podcast-refresh-coalesced", "podcast-refresh-failure"] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
            app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
            app.launch()
            app.tabBars.buttons["Podcasts"].tap()
            XCTAssertTrue(app.staticTexts["Synthetic episode one"].waitForExistence(timeout: 10))
            let list = app.collectionViews.firstMatch
            list.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.2))
                .press(forDuration: 0.1, thenDragTo: list.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)))
            // XCTest waits for native refresh-control animations to become idle.
            // Observe server-coalesced pending after the gesture returns, not a vanished spinner.
            if mode == "podcast-refresh-coalesced" {
                XCTAssertTrue(app.descendants(matching: .any)["podcast.refresh.pending"].firstMatch.waitForExistence(timeout: 3))
                let pending = XCTAttachment(screenshot: app.screenshot()); pending.name = "km002-coalesced-pending"; pending.lifetime = .keepAlways; add(pending)
            }
            if mode != "podcast-refresh-failure" {
                XCTAssertTrue(app.staticTexts["Synthetic refreshed episode"].waitForExistence(timeout: 20))
                XCTAssertTrue(app.staticTexts["Synthetic episode one"].exists)
            } else {
                XCTAssertTrue(app.staticTexts["podcast.refresh.error"].waitForExistence(timeout: 8))
                XCTAssertTrue(app.staticTexts["Synthetic episode one"].exists)
            }
            let result = XCTAttachment(screenshot: app.screenshot()); result.name = "km002-" + mode + "-result"; result.lifetime = .keepAlways; add(result)
            app.terminate()
        }
    }
    @MainActor private func launch(_ mode: String = "podcast-populated") -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Podcasts"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Podcasts"].tap()
        return app
    }
    @MainActor private func screenshot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
    @MainActor private func section(_ key: String, in app: XCUIApplication) {
        let button = app.navigationBars.buttons["episode-section-" + key]
        XCTAssertTrue(button.waitForExistence(timeout: 3)); button.tap()
    }
    @MainActor func testPreparedSummaryOpensReaderWhenLibraryIsEmpty() {
        let app = launch("podcast-wire-summary-only")
        let row = app.buttons["podcast-overview-synthetic-feed-000000001-episode-one"]
        XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
        XCTAssertTrue(app.staticTexts["podcast-detail-title"].waitForExistence(timeout: 3))
        XCTAssertEqual(app.staticTexts["podcast-detail-title"].label, "Synthetic saved episode title")
        XCTAssertFalse(app.buttons["podcast-prepare-episode-one"].exists)
        screenshot(app, "summary-only-reader-route")
    }
    @MainActor func testProductionWireShapeShowsFeedAndPreparedTitle() {
        let app = launch("podcast-wire")
        let feed = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic language podcast")).firstMatch
        XCTAssertTrue(feed.waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["podcast.error"].exists)
        screenshot(app, "podcast-wire-feed")
        feed.tap()
        XCTAssertTrue(app.staticTexts["Synthetic saved episode title"].waitForExistence(timeout: 3))
        app.buttons["subscription-imported-episode-one"].tap()
        XCTAssertEqual(app.staticTexts["podcast-detail-title"].label, "Synthetic saved episode title")
        XCTAssertTrue(app.staticTexts["Synthetic transcript"].exists)
        screenshot(app, "podcast-wire-prepared-title")
    }
    @MainActor func testProductionWirePartialDelayErrorAndReadOnlyRecovery() {
        let app = launch("podcast-wire-partial")
        let feed = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic language podcast")).firstMatch
        XCTAssertTrue(feed.waitForExistence(timeout: 3))
        XCTAssertFalse(app.staticTexts["podcast.error"].exists)
        screenshot(app, "podcast-wire-independent-feed")
        XCTAssertTrue(app.staticTexts["podcast.error"].waitForExistence(timeout: 75))
        XCTAssertTrue(app.staticTexts["podcast.error"].label.contains("Could not load the library."))
        XCTAssertTrue(feed.exists)
        screenshot(app, "podcast-wire-partial-error")
        app.buttons["Retry"].tap()
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["podcast.error"])
        waitForExpectations(timeout: 5)
        feed.tap()
        app.buttons["subscription-imported-episode-one"].tap()
        XCTAssertEqual(app.staticTexts["podcast-detail-title"].label, "Synthetic saved episode title")
        XCTAssertTrue(app.staticTexts["Synthetic transcript"].exists)
        screenshot(app, "podcast-wire-recovered")
    }
    @MainActor private func readerTools(_ app: XCUIApplication, field: String) {
        let control = app.buttons[field == "episode-time" ? "episode-open-time" : "episode-open-search"]
        let list = app.collectionViews.firstMatch
        for _ in 0..<30 {
            if control.exists && control.frame.minY >= list.frame.minY && control.frame.maxY <= list.frame.maxY { break }
            list.swipeDown(velocity: .fast)
        }
        XCTAssertTrue(control.isHittable)
        XCTAssertGreaterThanOrEqual(control.frame.minY, list.frame.minY)
        XCTAssertLessThanOrEqual(control.frame.maxY, list.frame.maxY)
        control.tap()
        XCTAssertTrue(app.textFields[field].exists)
    }
    @MainActor func testTimelineSearchSummaryCitationAndProfile() {
        let app = launch("podcast-timeline")
        let episode = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "episode-1.mp3")).firstMatch
        XCTAssertTrue(episode.waitForExistence(timeout: 8)); episode.tap()
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.sliders["episode-timeline"].exists)
        XCTAssertGreaterThanOrEqual(app.navigationBars.buttons["episode-section-transcript"].frame.height, 43.99)
        app.sliders["episode-timeline"].adjust(toNormalizedSliderPosition: 0.5)
        XCTAssertFalse(app.staticTexts["Synthetic segment 0"].isHittable)
        screenshot(app, "synthetic-timeline-initial")
        section("summary", in: app)
        XCTAssertTrue(app.staticTexts["Synthetic saved summary"].waitForExistence(timeout: 5))
        app.buttons["episode-citation-2012"].firstMatch.tap()
        XCTAssertTrue(app.staticTexts["Synthetic segment 2012"].waitForExistence(timeout: 5))
        readerTools(app, field: "episode-search")
        XCTAssertEqual(app.buttons["episode-open-time"].value as? String, "335:20")
        screenshot(app, "synthetic-timeline-citation")
        section("transcript", in: app)
        let search = app.textFields["episode-search"]
        search.tap(); search.typeText("Перевод 2050")
        app.buttons["episode-next-match"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic segment 2050"].waitForExistence(timeout: 5))
        screenshot(app, "synthetic-timeline-search")
        readerTools(app, field: "episode-time")
        let time = app.textFields["episode-time"]
        time.tap(); time.typeText("335:29")
        app.buttons["episode-jump"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic segment 2012"].waitForExistence(timeout: 5))
        section("vocabulary", in: app)
        XCTAssertTrue(app.staticTexts["Alltag"].waitForExistence(timeout: 5))
        screenshot(app, "synthetic-timeline-vocabulary")
        section("recommendations", in: app)
        app.buttons["episode-profile"].tap()
        XCTAssertTrue(app.buttons["profile-cefr"].waitForExistence(timeout: 5))
        app.buttons["profile-cefr"].tap()
        app.buttons["B2"].tap()
        XCTAssertTrue(app.buttons["profile-save"].isEnabled)
        app.buttons["profile-save"].tap()
        let assessment = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "B2, ")).firstMatch
        for _ in 0..<4 { if assessment.exists { break }; app.collectionViews.firstMatch.swipeUp() }
        XCTAssertTrue(assessment.waitForExistence(timeout: 5))
        screenshot(app, "synthetic-timeline-profile")
    }
    @MainActor func testSavedEpisodeSummaryAndProfileSurviveOfflineRelaunch() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "cache-populated"
        app.launchArguments = ["-AppleLanguages", "(en)"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Podcasts"].waitForExistence(timeout: 10)); app.tabBars.buttons["Podcasts"].tap()
        let episode = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "episode-1.mp3")).firstMatch
        XCTAssertTrue(episode.waitForExistence(timeout: 5)); episode.tap()
        section("summary", in: app)
        XCTAssertTrue(app.staticTexts["Synthetic saved summary"].waitForExistence(timeout: 5))
        section("recommendations", in: app)
        app.buttons["episode-profile"].tap()
        XCTAssertTrue(app.buttons["profile-cefr"].waitForExistence(timeout: 5))
        app.buttons["Done"].tap()
        app.terminate()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "cache-offline"
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Podcasts"].waitForExistence(timeout: 5)); app.tabBars.buttons["Podcasts"].tap()
        for _ in 0..<5 {
            if episode.exists && episode.frame.minY < 700 { break }
            app.collectionViews.firstMatch.swipeUp()
        }
        XCTAssertTrue(episode.waitForExistence(timeout: 5)); episode.tap()
        section("summary", in: app)
        XCTAssertTrue(app.staticTexts["Synthetic saved summary"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Retry"].exists)
        screenshot(app, "synthetic-offline-saved-summary")
        section("recommendations", in: app)
        app.buttons["episode-profile"].tap()
        XCTAssertTrue(app.buttons["profile-cefr"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["profile-cefr"].isEnabled)
        screenshot(app, "synthetic-offline-saved-profile")
    }
    @MainActor func testPopulatedListFeedDetailAndBottomSafeArea() {
        let app = launch()
        let feed = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic language podcast")).firstMatch
        XCTAssertTrue(feed.waitForExistence(timeout: 8))
        XCTAssertTrue(app.staticTexts["Synthetic episode one"].exists)
        XCTAssertTrue(app.navigationBars["Podcasts"].exists)
        XCTAssertFalse(app.navigationBars["Keine Magie"].exists)
        screenshot(app, "synthetic-podcasts-populated")
        feed.tap()
        XCTAssertTrue(app.staticTexts["Synthetic episode one"].waitForExistence(timeout: 5))
        screenshot(app, "synthetic-podcasts-feed-detail")
        app.navigationBars.buttons.element(boundBy: 0).tap()
        for _ in 0..<5 { app.swipeUp() }
        let last = app.staticTexts["episode-18.mp3"]
        XCTAssertTrue(last.waitForExistence(timeout: 3))
        XCTAssertLessThan(last.frame.maxY, app.tabBars.firstMatch.frame.minY)
        screenshot(app, "synthetic-podcasts-bottom")
    }
    @MainActor func testEpisodeDetailIdentifiesEpisodeAndActiveProgress() {
        let app = launch()
        let ready = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "episode-1.mp3")).firstMatch
        XCTAssertTrue(ready.waitForExistence(timeout: 8)); ready.tap()
        let before = XCTAttachment(screenshot: app.screenshot())
        before.name = "native-episode-ready"; before.lifetime = .keepAlways; add(before)
        XCTAssertTrue(app.staticTexts["podcast-detail-title"].exists)
        XCTAssertFalse(app.progressIndicators["podcast-detail-progress"].exists)
        XCTAssertTrue(app.staticTexts["Synthetic transcript"].exists)
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let active = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "episode-2.mp3")).firstMatch
        XCTAssertTrue(active.exists); active.tap()
        XCTAssertTrue(app.progressIndicators["podcast-detail-progress"].exists)
        let processing = XCTAttachment(screenshot: app.screenshot())
        processing.name = "native-episode-processing"; processing.lifetime = .keepAlways; add(processing)
    }

    @MainActor func testDetailRefreshUpdatesInPlaceAndShowsFailure() {
        let app = launch()
        let feed = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic language podcast")).firstMatch
        XCTAssertTrue(feed.waitForExistence(timeout: 8)); feed.tap()
        app.buttons["Refresh feed"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic refreshed episode"].waitForExistence(timeout: 8))
        screenshot(app, "synthetic-podcasts-refreshed-detail")
        app.terminate()
        let failure = launch("podcast-refresh-failure")
        let failedFeed = failure.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic language podcast")).firstMatch
        XCTAssertTrue(failedFeed.waitForExistence(timeout: 8)); failedFeed.tap()
        failure.buttons["Refresh feed"].tap()
        XCTAssertTrue(failure.staticTexts["podcast.error"].waitForExistence(timeout: 8))
        XCTAssertTrue(failure.staticTexts["Synthetic episode one"].exists)
        screenshot(failure, "synthetic-podcasts-refresh-error")
    }
    @MainActor func testEmptyPlusGuardAndFailedImportStaysVisible() {
        let app = launch("podcast-failure")
        XCTAssertTrue(app.staticTexts["No podcasts yet"].waitForExistence(timeout: 8))
        screenshot(app, "synthetic-podcasts-empty")
        app.buttons["podcast-add"].tap()
        let submit = app.buttons["podcast-submit"]
        XCTAssertTrue(submit.waitForExistence(timeout: 3))
        XCTAssertFalse(submit.isEnabled)
        screenshot(app, "synthetic-podcasts-add-sheet")
        let url = app.textFields["podcast-url"]
        url.tap(); url.typeText("file:///private/test")
        XCTAssertFalse(submit.isEnabled)
        // Clear the whole field without depending on a localized edit menu.
        url.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 100))
        url.typeText("https://audio.example/episode.mp3")
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: submit)
        waitForExpectations(timeout: 8)
        submit.tap()
        XCTAssertTrue(app.staticTexts["podcast-add-error"].waitForExistence(timeout: 5))
        XCTAssertTrue(url.exists)
        screenshot(app, "synthetic-podcasts-failed-import")
    }
    @MainActor func testAccountReplacementDismissesDraftAndRejectsLateImport() {
        let app = launch("account-change")
        XCTAssertTrue(app.staticTexts["No podcasts yet"].waitForExistence(timeout: 8))
        app.buttons["podcast-add"].tap()
        let url = app.textFields["podcast-url"]
        XCTAssertTrue(url.waitForExistence(timeout: 3))
        url.tap(); url.typeText("https://audio.example/old-account.mp3")
        app.buttons["podcast-submit"].tap()
        XCUIDevice.shared.press(.home)
        app.activate()
        XCTAssertTrue(app.tabBars.buttons["Translator"].waitForExistence(timeout: 10))
        // Root identity epoch reconstructs the tab subtree, including its presented sheet.
        let dismissed = NSPredicate(format: "exists == false")
        expectation(for: dismissed, evaluatedWith: app.textFields["podcast-url"])
        waitForExpectations(timeout: 12)
        app.tabBars.buttons["Podcasts"].tap()
        XCTAssertTrue(app.staticTexts["No podcasts yet"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.staticTexts["episode-1.mp3"].exists)
        XCTAssertFalse(app.staticTexts["podcast.error"].exists)
        screenshot(app, "synthetic-podcasts-account-replacement")
    }
    @MainActor func testPodcastLabelsAndSheetInFiveLocales() {
        for (locale, title, add) in [("de", "Podcasts", "Podcast hinzufügen"), ("en", "Podcasts", "Add podcast"), ("ru", "Подкасты", "Добавить подкаст"), ("es", "Podcasts", "Añadir podcast"), ("fr", "Podcasts", "Ajouter un podcast")] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "valid"
            app.launchArguments = ["-AppleLanguages", "(\(locale))", "-AppleLocale", locale]
            app.launch()
            XCTAssertTrue(app.tabBars.buttons[title].waitForExistence(timeout: 10))
            app.tabBars.buttons[title].tap()
            XCTAssertTrue(app.navigationBars[title].exists)
            app.buttons["podcast-add"].tap()
            XCTAssertTrue(app.navigationBars[add].waitForExistence(timeout: 5))
            screenshot(app, "synthetic-podcasts-add-\(locale)")
            app.terminate()
        }
    }
    @MainActor func testAllTabsHaveCompactTabNameHeaders() {
        let app = launch("valid")
        for title in ["Translator", "Dictation", "Podcasts", "Coach"] {
            app.tabBars.buttons[title].tap()
            XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 3))
            XCTAssertFalse(app.navigationBars["Keine Magie"].exists)
            screenshot(app, "synthetic-compact-header-\(title)")
        }
    }
}
