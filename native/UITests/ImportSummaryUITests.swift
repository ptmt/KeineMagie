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
            let title = "Краткое Содержание"
            let option = app.navigationBars.buttons[title]
            XCTAssertTrue(option.waitForExistence(timeout: 3))
            // Cross different phases of the real three-second preparation refresh.
            RunLoop.current.run(until: Date().addingTimeInterval(Double(index % 4)))
            if index == 0 {
                let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "native-section-selection-largest"; shot.lifetime = .keepAlways; add(shot)
            }
            option.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "selected == true"), object: option)
            let committed = XCTWaiter.wait(for: [changed], timeout: 5) == .completed
            if !committed {
                let tree = XCTAttachment(string: app.debugDescription); tree.name = "selection-failed-\(index)"; tree.lifetime = .keepAlways; add(tree)
                let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "selection-failed-\(index)"; shot.lifetime = .keepAlways; add(shot)
            }
            XCTAssertTrue(committed, "Single section selection must commit at iteration \(index)")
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
            let summary = app.navigationBars.buttons["Краткое Содержание"]
            XCTAssertTrue(summary.waitForExistence(timeout: 3))
            summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            XCTAssertTrue(summary.isSelected)
            XCTAssertGreaterThanOrEqual(summary.frame.height, 44)
            let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = mode + "-accessible-empty"; shot.lifetime = .keepAlways; add(shot)
            app.terminate()
        }
    }

    @MainActor func testFinalReduction() { verifyRetry("final") }
    @MainActor func testCompletedSummaryContinuation() { verifyRetry("continuation") }
    @MainActor func testCompletedSummaryRecovery() { verifyRetry("recovery") }

    @MainActor private func verifyRetry(_ mode: String) {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-summary-" + mode
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(ru)", "-AppleLocale", "ru_RU"]
        app.launch()
        let tab = app.tabBars.buttons["Подкасты"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10)); tab.tap()
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Montag ist frei")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 5)); row.tap()
        let summary = app.navigationBars.buttons["Краткое Содержание"]
        XCTAssertTrue(summary.waitForExistence(timeout: 3))
        summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        let retry = app.buttons[mode == "final" ? "episode-final-reduction" : "episode-summary-retry"]
        XCTAssertTrue(retry.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["episode-summary-create"].exists)
        XCTAssertFalse(app.staticTexts["Ещё не создано."].exists)
        XCTAssertFalse(app.staticTexts["Сохранённые данные не загружены"].exists)
        XCTAssertTrue(app.staticTexts[mode == "recovery" ? "Не удалось завершить краткое содержание." : "Результат не сохранён. Неизвестно, завершилась ли попытка."].exists)
        retry.tap()
        let alert = app.alerts.firstMatch
        XCTAssertTrue(alert.waitForExistence(timeout: 5))
        XCTAssertEqual(alert.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "повторно")).firstMatch.exists, mode != "recovery")
        if mode != "final" {
            XCTAssertTrue(alert.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "квоту")).firstMatch.exists)
        }
        let shot = XCTAttachment(screenshot: app.screenshot()); shot.lifetime = .keepAlways; add(shot)
        alert.buttons["Отменить"].tap()
        XCTAssertTrue(retry.waitForExistence(timeout: 3))
        retry.tap()
        alert.buttons["Повторить один раз"].tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Синтетическое краткое содержание")).firstMatch.waitForExistence(timeout: 6))
        XCTAssertFalse(retry.exists)
        XCTAssertTrue(summary.isSelected)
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
        let summary = app.navigationBars.buttons["Краткое Содержание"]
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
                let summary = app.navigationBars.buttons["Краткое Содержание"]
                XCTAssertTrue(summary.waitForExistence(timeout: 3))
                summary.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
                let expected = state == "ready" ? "Синтетическое краткое содержание (Synthetic passage 0)." : state == "running" ? "Создаётся краткое содержание…" : state == "attention" ? "Результат не сохранён. Неизвестно, завершилась ли попытка." : "Создать краткое содержание"
                let text = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", expected)).firstMatch
                XCTAssertTrue(summary.isSelected)
                XCTAssertTrue(app.navigationBars.firstMatch.frame.contains(summary.frame))
                XCTAssertGreaterThanOrEqual(summary.frame.height, 44)
                reveal(text, in: app)
                if state == "attention" || state == "running" { XCTAssertFalse(app.buttons["episode-summary-create"].exists) }
                if state == "attention" && !large {
                    XCTAssertTrue(app.buttons["Проверить статус"].waitForExistence(timeout: 5))
                    XCTAssertFalse(app.buttons["episode-summary-retry"].exists)
                    XCTAssertFalse(app.staticTexts["Ещё не создано."].exists)
                }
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
