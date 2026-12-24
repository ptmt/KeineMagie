import XCTest

/// Combined SYNTHETIC session: actual Go stores/auth/handlers and decoded cached
/// PCM through the production player. No account data or provider requests.
final class ActiveReaderPlayerUITests: XCTestCase {
    private enum ProbeFailure: Error { case state }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let png = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        png.name = name; png.lifetime = .keepAlways; add(png)
        let ax = XCTAttachment(string: app.debugDescription)
        ax.name = name + "-AX"; ax.lifetime = .keepAlways; add(ax)
    }
    @MainActor private func wait(_ element: XCUIElement, _ predicate: String, timeout: Double = 20) throws {
        let result = XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: NSPredicate(format: predicate), object: element)], timeout: timeout)
        XCTAssertEqual(result, .completed)
        guard result == .completed else { throw ProbeFailure.state }
    }
    @MainActor private func control(_ path: String) async throws -> [String: Any] {
        let (data, response) = try await URLSession.shared.data(from: URL(string: "http://127.0.0.1:8799/_fixture/" + path)!)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
    @MainActor private func bottom(_ app: XCUIApplication) -> CGFloat {
        min(app.tabBars.firstMatch.frame.minY, app.otherElements["dictation-player"].frame.minY)
    }
    @MainActor private func visible(_ app: XCUIApplication, _ element: XCUIElement, reader: Bool = true, knownAbove: Bool = false) throws {
        let view = reader ? app.collectionViews.firstMatch
            : app.scrollViews.containing(.textField, identifier: "dictation-draft").firstMatch
        XCTAssertTrue(view.exists)
        guard view.exists else { throw ProbeFailure.state }
        var previous: CGRect?
        var diagnostics: [String] = []
        for attempt in 0..<32 {
            let viewport = view.frame
            let top = max(app.navigationBars.firstMatch.frame.maxY, viewport.minY) + 1
            var end = min(app.tabBars.firstMatch.frame.minY, viewport.maxY) - 2
            if app.otherElements["dictation-player"].exists { end = min(end, bottom(app) - 2) }
            if app.keyboards.firstMatch.exists { end = min(end, app.keyboards.firstMatch.frame.minY - 2) }
            let exists = element.exists
            let rect = exists ? element.frame : .null
            let hittable = exists && element.isHittable
            diagnostics.append("\(attempt): target=\(rect) viewport=\(viewport) top=\(top) bottom=\(end) hittable=\(hittable)")
            if hittable && rect.minY >= top && rect.maxY <= end { return }
            let earlier = exists ? rect.minY < top : knownAbove
            let needed = exists ? (earlier ? top - rect.minY : rect.maxY - end) : .infinity
            let stalled = previous.map { abs($0.minY - rect.minY) < 1 } ?? false
            if !exists || needed > (end - top) * 1.5 || stalled {
                // Lazily unloaded/stalled targets need the native container API.
                if earlier { view.swipeDown(velocity: .slow) } else { view.swipeUp(velocity: .slow) }
            } else {
                // A full-screen swipe can oscillate past a large SE control.
                // Align by its measured overflow, inside content and away from
                // both the scroll-indicator lane and native tab/keyboard chrome.
                let height = end - top
                let travel = min(max(44, needed + 8), height * 0.30)
                let y = top + height * (earlier ? 0.30 : 0.70)
                let origin = app.coordinate(withNormalizedOffset: .zero)
                let x = viewport.minX + viewport.width * 0.85
                let begin = origin.withOffset(CGVector(dx: x, dy: y))
                let finish = origin.withOffset(CGVector(dx: x, dy: y + (earlier ? travel : -travel)))
                begin.press(forDuration: 0.1, thenDragTo: finish, withVelocity: .slow, thenHoldForDuration: 0.2)
            }
            previous = rect
        }
        let trace = XCTAttachment(string: diagnostics.joined(separator: "\n"))
        trace.name = "failed-scroll-geometry"; trace.lifetime = .keepAlways; add(trace)
        capture(app, "failed-full-control-bounds")
        XCTFail("Complete target must clear navigation, keyboard, accessory and tabs: \(element)")
        throw ProbeFailure.state
    }
    @MainActor private func playing(_ app: XCUIApplication) throws {
        try wait(app.buttons["dictation-player-open"], "value == 'Playing'")
        XCTAssertFalse(app.sheets.firstMatch.exists)
        XCTAssertFalse(app.keyboards.firstMatch.exists)
        XCTAssertGreaterThanOrEqual(app.buttons["dictation-play"].frame.height, 43.999999)
        XCTAssertGreaterThanOrEqual(app.buttons["dictation-player-open"].frame.height, 43.999999)
    }
    @MainActor private func elapsed(_ app: XCUIApplication) throws -> Int {
        let value = try XCTUnwrap(app.otherElements["dictation-player"].value as? String)
        let clock = value.split(separator: "|")[0].split(separator: ":").compactMap { Int($0) }
        XCTAssertEqual(clock.count, 2)
        guard clock.count == 2 else { throw ProbeFailure.state }
        return clock[0] * 60 + clock[1]
    }
    @MainActor private func acceptance(_ family: String, large: Bool) async throws {
        _ = try await control(family)
        let fixture = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("evidence/native-active-player/current-fixture/fixture.json")
        let config = try JSONDecoder().decode([String: String].self, from: Data(contentsOf: fixture))
        let app = XCUIApplication()
        defer { app.terminate(); XCUIDevice.shared.orientation = .portrait }
        app.launchEnvironment = ["KM_SIMULATOR_SESSION_FIXTURE": "dictation-local", "KM_ACTIVE_READER_FIXTURE": "1",
                                 "KM_DICTATION_FIXTURE_TOKEN": config["native"]!, "KM_DICTATION_CLOCK_PROBE": "1",
                                 "KM_SIMULATOR_CACHE_NAMESPACE": UUID().uuidString]
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        XCTAssertTrue(app.textViews["translator-input"].waitForExistence(timeout: 15))
        sleep(2)
        app.tabBars.buttons["Dictation"].tap()
        XCTAssertTrue(app.buttons["dictation-add"].waitForExistence(timeout: 10)); app.buttons["dictation-add"].tap()
        let title = "Global reader " + UUID().uuidString.prefix(5)
        app.textFields["dictation-title"].tap(); app.textFields["dictation-title"].typeText(title)
        app.textViews["dictation-original"].tap(); app.textViews["dictation-original"].typeText("Die Katze wartet. Der Hund schläft.")
        app.buttons["dictation-create"].tap()
        let transport = app.buttons["dictation-manual-transport"]
        XCTAssertTrue(transport.waitForExistence(timeout: 10))
        let draft = app.textFields["dictation-draft"]
        try visible(app, draft, reader: false); draft.tap(); draft.typeText("Mein Entwurf bleibt.")
        app.navigationBars.buttons.firstMatch.tap()
        let row = app.buttons.matching(identifier: "dictation-row").matching(NSPredicate(format: "label CONTAINS %@", title)).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10)); row.tap()
        try visible(app, transport, reader: false); try wait(transport, "enabled == true")
        transport.tap(); try wait(transport, "label == 'Play' AND enabled == true")
        transport.tap(); try wait(transport, "label == 'Stop' AND enabled == true")
        app.tabBars.buttons["Podcasts"].tap()
        let podcast = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Synthetic active reader")).firstMatch
        XCTAssertTrue(podcast.waitForExistence(timeout: 15)); podcast.tap()
        XCTAssertTrue(app.navigationBars.buttons["episode-section-transcript"].waitForExistence(timeout: 10))
        try playing(app)
        let start = try elapsed(app)
        let list = app.collectionViews.firstMatch
        let initialTop = large ? app.navigationBars.firstMatch.frame.maxY : app.staticTexts["podcast-detail-title"].frame.maxY
        XCTAssertLessThanOrEqual(list.frame.minY, initialTop + (large ? 106 : 60))
        XCTAssertGreaterThanOrEqual(list.frame.maxY, bottom(app) - 16, "List must fill available height above actual player")
        XCTAssertLessThanOrEqual(app.otherElements["dictation-player"].frame.height, 48.000001)
        capture(app, "active-\(family)-\(large ? "largest" : "normal")-initial")
        if large {
            XCUIDevice.shared.orientation = .landscapeLeft
            for _ in 0..<80 {
                if app.windows.firstMatch.frame.width > app.windows.firstMatch.frame.height { break }
                try await Task.sleep(for: .milliseconds(100))
            }
            XCTAssertGreaterThan(app.windows.firstMatch.frame.width, app.windows.firstMatch.frame.height)
            try playing(app)
            XCTAssertLessThanOrEqual(list.frame.minY, app.navigationBars.firstMatch.frame.maxY + 106)
            XCTAssertGreaterThanOrEqual(list.frame.maxY, bottom(app) - 16)
            capture(app, "active-\(family)-largest-landscape")
            XCUIDevice.shared.orientation = .portrait
            for _ in 0..<80 {
                if app.windows.firstMatch.frame.width < app.windows.firstMatch.frame.height { break }
                try await Task.sleep(for: .milliseconds(100))
            }
            XCTAssertLessThan(app.windows.firstMatch.frame.width, app.windows.firstMatch.frame.height)
        }
        // Timestamp-jump, quote menu and a real star mutation under active audio.
        let openTime = app.buttons["episode-open-time"]
        try visible(app, openTime); openTime.tap()
        let time = app.textFields["episode-time"]
        try visible(app, time); time.tap(); time.typeText("0:00")
        let jump = app.buttons["episode-jump"]; try visible(app, jump); jump.tap()
        let star = app.buttons["episode-star-0"]
        try visible(app, star); XCTAssertEqual(star.frame.height, 44, accuracy: 0.000001)
        star.tap(); try wait(star, "value == 'Saved'")
        let quote = app.buttons["episode-unit-menu-0"]
        try visible(app, quote); XCTAssertEqual(quote.frame.height, 44, accuracy: 0.000001); quote.tap()
        XCTAssertTrue(app.buttons["Copy original"].waitForExistence(timeout: 5))
        capture(app, "active-\(family)-quote-menu")
        app.buttons["Copy original"].tap()
        XCTAssertFalse(app.buttons["Copy original"].exists)
        try playing(app)
        let openSearch = app.buttons["episode-open-search"]
        try visible(app, openSearch, knownAbove: true); openSearch.tap()
        let search = app.textFields["episode-search"]
        try visible(app, search, knownAbove: true); search.tap(); search.typeText("sentence 117.")
        let next = app.buttons["episode-next-match"]; try visible(app, next); next.tap()
        let last = app.staticTexts["Synthetic reader sentence 119."]
        let translation = app.staticTexts["Синтетический перевод 119."]
        try visible(app, last); try visible(app, translation)
        // Complete BOTH final source and translation must clear the accessory.
        XCTAssertTrue(last.isHittable); XCTAssertTrue(translation.isHittable)
        XCTAssertGreaterThanOrEqual(last.frame.minY, app.navigationBars.firstMatch.frame.maxY)
        XCTAssertLessThanOrEqual(last.frame.maxY, bottom(app))
        XCTAssertLessThanOrEqual(translation.frame.maxY, bottom(app))
        XCTAssertTrue(search.isHittable, "Search remains pinned above the final passage")
        try playing(app)
        capture(app, "active-\(family)-\(large ? "largest" : "normal")-final")
        let retainedY = translation.frame.minY
        let beforeTabs = try elapsed(app)
        for tab in ["Translator", "Coach", "Podcasts"] { app.tabBars.buttons[tab].tap(); try playing(app) }
        XCTAssertEqual(translation.frame.minY, retainedY, accuracy: 2, "Mounted reader keeps its free scroll position")
        sleep(2)
        XCTAssertGreaterThan(try elapsed(app), beforeTabs, "Actual decoded audio clock advances across tabs")
        XCTAssertGreaterThan(try elapsed(app), start)
        app.buttons["dictation-player-open"].tap()
        XCTAssertFalse(app.buttons["dictation-player-open"].exists)
        XCTAssertEqual(draft.value as? String, "Mein Entwurf bleibt.")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 1 of 4"].exists)
        XCTAssertEqual(transport.label, "Stop")
        app.tabBars.buttons["Podcasts"].tap(); try playing(app)
        XCTAssertEqual(translation.frame.minY, retainedY, accuracy: 2)
        // First real Stop ACK is deliberately lost after the real server write.
        app.buttons["dictation-play"].tap()
        try wait(app.buttons["dictation-player-open"], "value == 'Stopped'")
        XCTAssertEqual(try elapsed(app), 0)
        capture(app, "active-\(family)-lost-stop-ack")
        app.buttons["dictation-player-open"].tap()
        XCTAssertEqual(draft.value as? String, "Mein Entwurf bleibt.")
        try visible(app, transport, reader: false); try wait(transport, "label == 'Play' AND enabled == true")
        transport.tap(); try wait(transport, "label == 'Stop' AND enabled == true")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 2 of 4"].exists)
        transport.tap(); try wait(transport, "label == 'Play' AND enabled == true")
        app.tabBars.buttons["Podcasts"].tap()
        XCTAssertEqual(translation.frame.minY, retainedY, accuracy: 2)
        let state = try await control("state")
        XCTAssertEqual(state["owner"] as? String, config["owner"])
        XCTAssertEqual(state["provider_calls"] as? Int, 0)
        let marks = state["marks"] as? [String: Any]
        XCTAssertTrue((marks?["favorite_segment_ids"] as? [Int] ?? []).contains(0), "Star persisted in the same owner's real Go store")
        XCTAssertEqual((state["source_version"] as? String ?? "").isEmpty, family == "legacy")
        let commands = state["commands"] as? [[String: Any]] ?? []
        let starts = commands.filter { $0["action"] as? String == "start" }
        // Fixture is shared across cases: this case's commands share the new client.
        let client = try XCTUnwrap(starts.last?["client"] as? String)
        let own = commands.filter { $0["client"] as? String == client }
        XCTAssertEqual(own.filter { $0["action"] as? String == "start" }.count, 2)
        let stops = own.filter { $0["action"] as? String == "stop" }
        XCTAssertGreaterThanOrEqual(stops.count, 3, "Lost Stop ACK must retry before a new start")
        guard stops.count >= 2 else { throw ProbeFailure.state }
        XCTAssertEqual(stops[0]["id"] as? String, stops[1]["id"] as? String)
        XCTAssertFalse(own.contains { ["release", "resume", "ended"].contains($0["action"] as? String ?? "") }, "Tab/reader/menu navigation must not interrupt or replace the active admission")
        let actions = own.compactMap { $0["action"] as? String }.filter { ["start", "stop"].contains($0) }
        XCTAssertEqual(Array(actions.prefix(4)), ["start", "stop", "stop", "start"])
        let evidence = XCTAttachment(data: try JSONSerialization.data(withJSONObject: state, options: [.prettyPrinted, .sortedKeys]), uniformTypeIdentifier: "public.json")
        evidence.name = "active-\(family)-actual-handler-state"; evidence.lifetime = .keepAlways; add(evidence)
        capture(app, "active-\(family)-retained-reader")
    }
    @MainActor func testLegacyActiveReader() async throws { try await acceptance("legacy", large: false) }
    @MainActor func testCanonicalActiveReader() async throws { try await acceptance("canonical", large: false) }
    @MainActor func testLegacyLargestActiveReaderAndLandscape() async throws { try await acceptance("legacy", large: true) }
    @MainActor func testCanonicalLargestActiveReaderAndLandscape() async throws { try await acceptance("canonical", large: true) }
}
