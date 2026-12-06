import XCTest
import UIKit

final class TranscriptPresentationUITests: XCTestCase {
    @MainActor func testSentenceColumnsRotateAndKeepConstituentTargets() {
        let app = open()
        let original = app.staticTexts["episode-original-0"]
        let translated = app.staticTexts["episode-translation-0"]
        XCTAssertTrue(original.waitForExistence(timeout: 5))
        XCTAssertEqual(original.label, "Wir sprechen heute, weil Sprache verbindet.")
        XCTAssertEqual(translated.label, "Мы говорим сегодня, потому что язык объединяет.")
        XCTAssertGreaterThanOrEqual(glyphFrame(translated).minY, glyphFrame(original).maxY)
        XCTAssertTrue(app.buttons["episode-star-0"].exists)
        XCTAssertTrue(app.buttons["episode-star-1"].exists)
        capture(app, "transcript-narrow")
        XCUIDevice.shared.orientation = .landscapeLeft
        defer { XCUIDevice.shared.orientation = .portrait }
        XCTAssertGreaterThan(app.collectionViews.firstMatch.frame.height, 100)
        let wideOriginal = app.staticTexts["episode-original-2"]
        let wideTranslation = app.staticTexts["episode-translation-2"]
        reveal(wideOriginal, in: app)
        reveal(wideTranslation, in: app)
        let aligned = expectation(for: NSPredicate { _, _ in
            wideTranslation.frame.minX > wideOriginal.frame.maxX && abs(wideTranslation.frame.minY - wideOriginal.frame.minY) < 3
        }, evaluatedWith: wideOriginal)
        wait(for: [aligned], timeout: 8)
        XCTAssertTrue(app.collectionViews.firstMatch.frame.contains(glyphFrame(wideOriginal)))
        XCTAssertTrue(app.collectionViews.firstMatch.frame.contains(glyphFrame(wideTranslation)))
        capture(app, "transcript-wide")
        let star = app.buttons["episode-star-1"]
        reveal(star, in: app, selectable: false)
        XCTAssertTrue(star.isHittable); star.tap()
        XCTAssertEqual(app.buttons["episode-star-1"].label, "Unsave")
        XCTAssertEqual(app.buttons["episode-star-0"].label, "Save")
    }
    @MainActor func testAccessibilityAlwaysStacks() {
        let app = open(large: true)
        for _ in 0..<8 {
            if app.staticTexts["episode-original-0"].isHittable { break }
            app.collectionViews.firstMatch.swipeUp()
        }
        let original = app.staticTexts["episode-original-0"]
        let translated = app.staticTexts["episode-translation-0"]
        XCTAssertTrue(original.exists)
        XCUIDevice.shared.orientation = .landscapeLeft
        defer { XCUIDevice.shared.orientation = .portrait }
        let stacked = expectation(for: NSPredicate { _, _ in
            app.frame.width > app.frame.height &&
            self.glyphFrame(translated).minY >= self.glyphFrame(original).maxY &&
            abs(translated.frame.minX - original.frame.minX) < 3
        }, evaluatedWith: original)
        wait(for: [stacked], timeout: 8)
        reveal(original, in: app)
        XCTAssertTrue(app.collectionViews.firstMatch.frame.contains(glyphFrame(original)))
        capture(app, "transcript-accessibility-wide-stacked")
        reveal(translated, in: app)
        XCTAssertTrue(app.collectionViews.firstMatch.frame.contains(glyphFrame(translated)))
        capture(app, "transcript-accessibility-translation")
    }
    @MainActor private func reveal(_ element: XCUIElement, in app: XCUIApplication, selectable: Bool = true) {
        let list = app.collectionViews.firstMatch
        for _ in 0..<12 {
            if !element.exists { list.swipeUp(); continue }
            let viewport = list.frame
            let rect = selectable ? glyphFrame(element) : element.frame
            if viewport.contains(rect) { return }
            let delta = rect.minY < viewport.minY ? max(40, min(80, viewport.minY - rect.minY + 8)) : -max(40, min(80, rect.maxY - viewport.maxY + 8))
            let start = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: viewport.maxX - 8, dy: viewport.midY))
            start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: delta)), withVelocity: .slow, thenHoldForDuration: 0.2)
        }
        XCTFail("Element did not fit the real list viewport: \(element.identifier)")
    }
    /// UIKit's selectable Text AX frame includes 16pt selection padding per edge.
    /// Glyph bounds (confirmed against retained XCTest pixels) exclude that halo.
    @MainActor private func glyphFrame(_ element: XCUIElement) -> CGRect {
        element.frame.insetBy(dx: 16, dy: 16)
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot()); shot.name = name; shot.lifetime = .keepAlways; add(shot)
        let tree = XCTAttachment(string: app.debugDescription); tree.name = name + "-AX"; tree.lifetime = .keepAlways; add(tree)
    }
    @MainActor private func open(large: Bool = false) -> XCUIApplication {
        XCUIDevice.shared.orientation = .portrait
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "episode-review-parallel"
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        let tab = app.tabBars.buttons["Podcasts"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Montag ist frei'")).firstMatch
        for _ in 0..<3 { tab.tap(); if row.waitForExistence(timeout: 3) { break } }
        row.tap()
        let tree = XCTAttachment(string: app.debugDescription); tree.name = "transcript-open-AX"; tree.lifetime = .keepAlways; add(tree)
        return app
    }
}
