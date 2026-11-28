import XCTest

@MainActor final class DictationSwipeUITests: XCTestCase {
    @MainActor func testSwipeRequiresConfirmationAndDeletesExactDuplicate() async throws {
        _ = try await control("reset", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        XCTAssertEqual(rows.count, 3)
        rows.element(boundBy: 1).swipeLeft()
        let delete = app.buttons["dictation-swipe-delete"].firstMatch
        XCTAssertTrue(delete.waitForExistence(timeout: 3), "Native trailing swipe must reveal Delete")
        guard delete.exists else { return }
        XCTAssertFalse(app.buttons["dictation-menu"].exists)
        shot(app, "library-swipe")
        delete.tap()
        XCTAssertTrue(app.buttons["Delete attempt"].waitForExistence(timeout: 3))
        app.navigationBars.firstMatch.tap() // Native popover outside-tap cancellation.
        XCTAssertEqual(rows.count, 3)
        let before = try await deletes()
        XCTAssertEqual(before, [])
        rows.element(boundBy: 1).swipeLeft()
        delete.tap()
        app.buttons["Delete attempt"].tap()
        let removed = expectation(for: NSPredicate(format: "count == 2"), evaluatedWith: rows)
        await fulfillment(of: [removed], timeout: 10)
        let after = try await deletes()
        XCTAssertEqual(after.count, 1)
        XCTAssertTrue(after.first?.contains("swipe-2") == true)
        app.terminate(); app.launch()
        app.tabBars.buttons["Dictation"].tap()
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 10))
        XCTAssertEqual(rows.count, 2)
        shot(app, "library-after-relaunch")
    }

    @MainActor func testFailedDeletionRetainsRowAndRetry() async throws {
        _ = try await control("reset", method: "POST")
        _ = try await control("fail", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.element(boundBy: 1).swipeLeft()
        app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        let failure = app.staticTexts["Could not complete. Check your connection or speech-engine availability, then retry."]
        XCTAssertTrue(failure.waitForExistence(timeout: 8))
        XCTAssertEqual(rows.count, 3)
        XCTAssertTrue(app.tabBars.buttons["Dictation"].exists, "503 must not revoke identity")
        shot(app, "library-delete-failure-retained")
        _ = try await control("recover", method: "POST")
        rows.element(boundBy: 1).swipeLeft()
        app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        let removed = expectation(for: NSPredicate(format: "count == 2"), evaluatedWith: rows)
        await fulfillment(of: [removed], timeout: 10)
        let requests = try await deletes()
        XCTAssertEqual(requests.count, 2)
        XCTAssertTrue(requests.allSatisfy { $0.contains("swipe-2") })
    }

    func testOfflineDeletionRetainsRowWithoutFalse401() async throws {
        _ = try await control("reset", method: "POST")
        _ = try await control("offline", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.element(boundBy: 1).swipeLeft()
        app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        XCTAssertTrue(app.staticTexts["Could not complete. Check your connection or speech-engine availability, then retry."].waitForExistence(timeout: 10))
        XCTAssertEqual(rows.count, 3)
        XCTAssertTrue(app.tabBars.buttons["Dictation"].exists)
        shot(app, "offline-delete-retained")
    }

    func testActualHTTP401RevokesIdentityWithoutDeletingServerWork() async throws {
        _ = try await control("reset", method: "POST")
        _ = try await control("unauthorized", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.element(boundBy: 1).swipeLeft()
        app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        let revoked = expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.tabBars.buttons["Dictation"])
        await fulfillment(of: [revoked], timeout: 10)
        XCTAssertFalse(rows.firstMatch.exists)
        let state = try await control("state")
        XCTAssertEqual((state["items"] as? [[String: Any]])?.count, 3)
        let requests = try await deletes()
        XCTAssertEqual(requests.count, 1)
        XCTAssertTrue(requests[0].contains("swipe-2"))
        shot(app, "actual-401-owner-revoked")
    }

    func testBusyRowAndLogoutFenceLateDeletion() async throws {
        _ = try await control("reset", method: "POST")
        _ = try await control("hold", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.element(boundBy: 1).swipeLeft()
        app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        rows.element(boundBy: 1).tap()
        XCTAssertFalse(app.buttons["dictation-menu"].exists, "Pending deletion must not open its row")
        XCTAssertTrue(rows.element(boundBy: 2).isEnabled, "Deletion busy state is row scoped")
        let requests = try await deletes()
        XCTAssertEqual(requests.count, 1)
        app.buttons["main-settings"].tap()
        app.buttons["ChatGPT"].tap()
        let logout = app.buttons["Sign out"]
        XCTAssertTrue(logout.waitForExistence(timeout: 5)); logout.tap()
        _ = try await control("release", method: "POST")
        try await Task.sleep(for: .seconds(2))
        XCTAssertFalse(app.tabBars.buttons["Dictation"].exists)
        XCTAssertFalse(app.buttons["dictation-row"].exists)
        shot(app, "late-delete-after-logout")
    }

    func testLocalizedSwipePresentation() async throws {
        for (locale, label) in [("de", "Löschen"), ("en", "Delete"), ("ru", "Удалить"), ("es", "Eliminar"), ("fr", "Supprimer")] {
            _ = try await control("reset", method: "POST")
            let app = launch(locale: locale)
            let rows = app.buttons.matching(identifier: "dictation-row")
            XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
            rows.element(boundBy: 1).swipeLeft()
            let button = app.buttons["dictation-swipe-delete"].firstMatch
            XCTAssertTrue(button.waitForExistence(timeout: 3))
            XCTAssertEqual(button.label, label)
            XCTAssertTrue(button.isHittable)
            shot(app, "localized-swipe-" + locale)
            let requests = try await deletes()
            XCTAssertEqual(requests, [])
            app.terminate()
        }
    }

    func testDetailDeletionFailurePreservesDraftAcrossRelaunch() async throws {
        _ = try await control("reset", method: "POST")
        _ = try await control("hold", method: "POST")
        _ = try await control("fail", method: "POST")
        let app = launch()
        let rows = app.buttons.matching(identifier: "dictation-row")
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.firstMatch.tap()
        let draft = app.textFields["dictation-draft"]
        XCTAssertTrue(draft.waitForExistence(timeout: 5))
        XCTAssertEqual(draft.value as? String, "Preserved draft 1")
        app.buttons["dictation-menu"].tap()
        app.buttons["Delete attempt"].tap()
        app.buttons["Delete attempt"].tap()
        draft.tap()
        XCTAssertFalse(app.keyboards.firstMatch.exists, "Pending deletion cannot edit the draft")
        _ = try await control("release", method: "POST")
        XCTAssertTrue(app.staticTexts["Could not complete. Check your connection or speech-engine availability, then retry."].waitForExistence(timeout: 10))
        XCTAssertEqual(draft.value as? String, "Preserved draft 1")
        app.terminate(); app.launch()
        app.tabBars.buttons.element(boundBy: 1).tap()
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15))
        rows.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic draft")).firstMatch.tap()
        XCTAssertTrue(draft.waitForExistence(timeout: 5))
        XCTAssertEqual(draft.value as? String, "Preserved draft 1")
        shot(app, "detail-failure-draft-relaunch")
    }

    func testAccessibilitySizeSwipe() async throws {
        _ = try await control("reset", method: "POST")
        let app = launch(locale: "ru", accessibility: true)
        let row = app.buttons.matching(identifier: "dictation-row").firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 15))
        row.swipeLeft()
        let button = app.buttons["dictation-swipe-delete"].firstMatch
        XCTAssertTrue(button.waitForExistence(timeout: 3))
        XCTAssertEqual(button.label, "Удалить")
        XCTAssertTrue(button.isHittable)
        shot(app, "accessibility-swipe-ru")
    }

    @MainActor private func launch(locale: String = "en", accessibility: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "dictation-swipe"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(\(locale))", "-AppleLocale", locale]
        if accessibility { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        XCTAssertTrue(app.tabBars.buttons.element(boundBy: 1).waitForExistence(timeout: 10))
        app.tabBars.buttons.element(boundBy: 1).tap()
        return app
    }
    private func control(_ path: String, method: String = "GET") async throws -> [String: Any] {
        var request = URLRequest(url: URL(string: "http://127.0.0.1:18884/" + path)!)
        request.httpMethod = method
        let (data, _) = try await URLSession.shared.data(for: request)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
    private func deletes() async throws -> [String] {
        let state = try await control("state")
        return (state["requests"] as? [[Any]] ?? []).filter { $0[0] as? String == "DELETE" }.compactMap { $0[1] as? String }
    }
    @MainActor private func shot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot()); attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
}
