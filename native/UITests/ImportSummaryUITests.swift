import XCTest

final class ImportSummaryUITests: XCTestCase {
    @MainActor func testRepeatedAccessibleSectionSelection() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-preparing"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru_RU", "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        for index in 0..<20 {
            app.launch()
            let tab = app.tabBars.buttons["Подкасты"]
            XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
            let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
            XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
            let picker = app.buttons["episode-section-picker"]
            let title = "Краткое Содержание"
            reveal(picker, in: app)
            picker.tap()
            let option = app.collectionViews.buttons[title]
            XCTAssertTrue(option.waitForExistence(timeout: 3))
            // Cross different phases of the real three-second preparation refresh.
            RunLoop.current.run(until: Date().addingTimeInterval(Double(index % 4)))
            if index == 0 {
                let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "native-section-selection-largest"; shot.lifetime = .keepAlways; add(shot)
            }
            option.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label CONTAINS %@", title), object: picker)
            let committed = XCTWaiter.wait(for: [changed], timeout: 5) == .completed
            if !committed {
                let tree = XCTAttachment(string: app.debugDescription); tree.name = "menu-failed-\(index)"; tree.lifetime = .keepAlways; add(tree)
                let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "menu-failed-\(index)"; shot.lifetime = .keepAlways; add(shot)
            }
            XCTAssertTrue(committed, "Single menu selection must commit at iteration \(index)")
            if !committed { break }
        }
    }

    @MainActor func testEmptyTranscriptKeepsAccessibleHeaderAndSections() {
        for mode in ["episode-review-preparing", "episode-review-error", "episode-review-empty"] {
            let app = XCUIApplication()
            app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = mode
            app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
            app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru_RU", "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
            app.launch()
            let tab = app.tabBars.buttons["Подкасты"]
            XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
            let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
            XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
            let picker = app.buttons["episode-section-picker"]
            reveal(picker, in: app)
            guard picker.exists else { XCTFail("Empty transcript lost section navigation"); app.terminate(); continue }
            XCTAssertGreaterThanOrEqual(picker.frame.height, 44)
            picker.tap()
            let summary = app.collectionViews.buttons["Краткое Содержание"]
            XCTAssertTrue(summary.waitForExistence(timeout: 3))
            summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            reveal(picker, in: app)
            XCTAssertTrue(picker.label.contains("Краткое Содержание"))
            let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = mode + "-accessible-empty"; shot.lifetime = .keepAlways; add(shot)
            app.terminate()
        }
    }

    @MainActor func testStoppedSummaryAllowsExplicitCreationWithoutTranslationRetry() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-summary-stopped"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru_RU"]
        app.launch()
        let tab = app.tabBars.buttons["Подкасты"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
        let picker = app.buttons["episode-section-picker"]
        reveal(picker, in: app); picker.tap()
        let summary = app.collectionViews.buttons["Краткое Содержание"]
        XCTAssertTrue(summary.waitForExistence(timeout: 3))
        summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        let create = app.buttons["episode-summary-create"]
        XCTAssertTrue(create.waitForExistence(timeout: 5))
        XCTAssertTrue(create.isEnabled)
        XCTAssertFalse(app.buttons["Продолжить перевод"].exists)
        let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "summary-stopped-explicit-only"; shot.lifetime = .keepAlways; add(shot)
    }

    @MainActor func testImportedSummaryStatesAndBackNavigation() {
        for large in [false, true] {
            for state in ["ready", "running", "attention", "empty"] {
                let app = XCUIApplication()
                app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-summary-" + state
                app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
                app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru_RU"]
                if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
                app.launch()
                let tab = app.tabBars.buttons["Подкасты"]
                XCTAssertTrue(tab.waitForExistence(timeout: 10))
                let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
                for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
                XCTAssertTrue(row.exists); row.tap()
                let picker = app.buttons["episode-section-picker"]
                reveal(picker, in: app)
                picker.tap()
                let summary = app.collectionViews.buttons["Краткое Содержание"]
                XCTAssertTrue(summary.waitForExistence(timeout: 3))
                summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
                let expected = state == "ready" ? "Синтетическое краткое содержание (Synthetic passage 0)." : state == "running" ? "Создаётся краткое содержание…" : state == "attention" ? "Не удалось завершить краткое содержание." : "Создать краткое содержание"
                let text = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", expected)).firstMatch
                reveal(picker, in: app)
                let heading = picker.staticTexts.firstMatch
                if heading.exists {
                    XCTAssertGreaterThanOrEqual(heading.frame.minY, picker.frame.minY)
                    XCTAssertLessThanOrEqual(heading.frame.maxY, picker.frame.maxY)
                    XCTAssertGreaterThanOrEqual(heading.frame.minX, picker.frame.minX)
                    XCTAssertLessThanOrEqual(heading.frame.maxX, picker.frame.maxX)
                }
                XCTAssertGreaterThanOrEqual(picker.frame.height, 44)
                reveal(text, in: app)
                if state == "attention" || state == "running" { XCTAssertFalse(app.buttons["episode-summary-create"].exists) }
                if state == "empty" {
                    XCTAssertTrue(app.buttons["episode-summary-create"].isEnabled)
                    XCTAssertGreaterThanOrEqual(app.buttons["episode-summary-create"].frame.height, 44)
                }
                let screenshot = XCTAttachment(screenshot: app.screenshot())
                screenshot.name = "summary-\(state)-\(large ? "largest" : "normal")"
                screenshot.lifetime = .keepAlways; add(screenshot)
                app.navigationBars.buttons.element(boundBy: 0).tap()
                XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
                reveal(text, in: app)
                app.terminate()
            }
        }
    }

    /// Hittability alone also passes for text mostly hidden behind native chrome.
    @MainActor private func reveal(_ element: XCUIElement, in app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        for _ in 0..<18 {
            let top = app.navigationBars.firstMatch.frame.maxY + 2
            let bottom = app.tabBars.firstMatch.frame.minY - 2
            let frame = element.exists ? element.frame : .zero
            if element.exists && frame.minY >= top && frame.maxY <= bottom {
                XCTAssertGreaterThanOrEqual(frame.minX, 0, file: file, line: line)
                XCTAssertLessThanOrEqual(frame.maxX, app.frame.width, file: file, line: line)
                return
            }
            // Oversized prose may scroll, but both its beginning and end must be reachable.
            if element.exists && frame.height > bottom - top {
                if frame.minY >= top && frame.minY < bottom { break }
            }
            let dy: CGFloat = element.exists && frame.height > bottom - top
                ? (frame.minY < top ? 90 : -90)
                : (!element.exists || frame.maxY > bottom ? -90 : 90)
            let start = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: app.frame.midX, dy: (top + bottom) / 2))
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: dy)), withVelocity: .slow, thenHoldForDuration: 0.2)
        }
        XCTAssertTrue(element.exists, file: file, line: line)
        let top = app.navigationBars.firstMatch.frame.maxY + 2
        let bottom = app.tabBars.firstMatch.frame.minY - 2
        if element.frame.height <= bottom - top {
            XCTAssertGreaterThanOrEqual(element.frame.minY, top, file: file, line: line)
            XCTAssertLessThanOrEqual(element.frame.maxY, bottom, file: file, line: line)
        } else {
            XCTAssertGreaterThanOrEqual(element.frame.minY, top, file: file, line: line)
            for _ in 0..<18 {
                if element.frame.maxY <= bottom { break }
                let start = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: app.frame.midX, dy: (top + bottom) / 2))
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -90)), withVelocity: .slow, thenHoldForDuration: 0.2)
            }
            XCTAssertLessThanOrEqual(element.frame.maxY, bottom, file: file, line: line)
            XCTAssertGreaterThan(element.frame.maxY, top, file: file, line: line)
        }
    }
}
