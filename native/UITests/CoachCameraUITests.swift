import XCTest
import UIKit

/// Opt-in synthetic image transport through the production composer and AppModel.
/// Ready for parent-controlled serial execution; never launches a simulator itself.
final class CoachCameraUITests: XCTestCase {
    @MainActor func testPhotoPreviewRemoveRetakeSendAndHistoryDeletion() {
        let app = launchCamera()
        let input = app.textFields["coach-composer"]
        input.tap(); input.typeText("  Synthetic camera question  ")
        openCamera(app)
        XCTAssertTrue(app.buttons["coach-photo-synthetic"].waitForExistence(timeout: 5))
        app.buttons["coach-photo-synthetic"].tap()
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].exists)
        XCTAssertEqual(input.value as? String, "  Synthetic camera question  ")
        shot(app, "km004-native-photo-preview")
        app.buttons["coach-photo-remove"].tap()
        XCTAssertFalse(app.images["coach-photo-preview-image"].exists)
        XCTAssertEqual(input.value as? String, "  Synthetic camera question  ")
        openCamera(app); app.buttons["coach-photo-synthetic"].tap()
        app.buttons["coach-photo-retake"].tap()
        XCTAssertTrue(app.buttons["coach-photo-synthetic"].waitForExistence(timeout: 5))
        app.buttons["coach-photo-synthetic"].tap()
        app.buttons["coach-send"].tap()
        XCTAssertTrue(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].waitForExistence(timeout: 8))
        XCTAssertTrue(app.images.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-history-")).firstMatch.exists)
        XCTAssertTrue(app.staticTexts["  Synthetic camera question  "].exists)
        shot(app, "km004-native-photo-sent")
        app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-delete-")).firstMatch.tap()
        XCTAssertFalse(app.images.matching(NSPredicate(format: "identifier BEGINSWITH %@", "coach-photo-history-")).firstMatch.exists)
        XCTAssertTrue(app.staticTexts["  Synthetic camera question  "].exists)
    }
    @MainActor func testUnavailableCameraAndCancelPreserveDraft() {
        let app = launchCamera(); let input = app.textFields["coach-composer"]
        input.tap(); input.typeText("Keep literal draft")
        openCamera(app)
        XCTAssertTrue(app.buttons["Photo"].waitForExistence(timeout: 5), "Library fallback stays available")
        app.buttons["Cancel"].tap()
        XCTAssertEqual(input.value as? String, "Keep literal draft")
        XCTAssertFalse(app.images["coach-photo-preview-image"].exists)
    }
    @MainActor func testPhotoDraftSurvivesTabReturnAndColdRelaunch() {
        let app = launchCamera()
        let input = app.textFields["coach-composer"]
        input.tap(); input.typeText("Retain literal photo draft")
        openCamera(app); app.buttons["coach-photo-synthetic"].tap()
        app.terminate(); app.launch()
        let coach = app.tabBars.buttons["Coach"]
        enterCoach(app)
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 8))
        XCTAssertEqual(input.value as? String, "Retain literal photo draft")
        app.tabBars.buttons["Podcasts"].tap(); coach.tap()
        XCTAssertTrue(app.images["coach-photo-preview-image"].exists)
        XCTAssertEqual(input.value as? String, "Retain literal photo draft")
        XCTAssertFalse(app.staticTexts["Synthetic photo transport accepted. No real vision inference ran."].exists)
        shot(app, "km004-native-draft-restored")
    }
    @MainActor func testLargestPhotoPreviewAndControlsStayInViewport() {
        let app = launchCamera(large: true)
        openCamera(app); app.buttons["coach-photo-synthetic"].tap()
        XCTAssertTrue(app.images["coach-photo-preview-image"].waitForExistence(timeout: 5))
        let preview = app.images["coach-photo-preview-image"]
        XCTAssertGreaterThanOrEqual(preview.frame.minX, app.frame.minX + 16)
        XCTAssertLessThanOrEqual(preview.frame.maxX, app.frame.maxX - 16)
        let font = UIFont.preferredFont(forTextStyle: .body, compatibleWith: UITraitCollection(preferredContentSizeCategory: .accessibilityExtraExtraExtraLarge))
        for (id, word) in [("coach-photo-remove", "Remove"), ("coach-photo-retake", "Retake")] {
            let button = app.buttons[id]
            XCTAssertGreaterThanOrEqual(button.frame.width, (word as NSString).size(withAttributes: [.font: font]).width, "Keep whole action words readable at maximum text size")
            XCTAssertTrue(button.isHittable)
            XCTAssertGreaterThanOrEqual(button.frame.minX, app.frame.minX)
            XCTAssertLessThanOrEqual(button.frame.maxX, app.frame.maxX)
            XCTAssertGreaterThanOrEqual(button.frame.minY, app.navigationBars.firstMatch.frame.maxY)
            XCTAssertLessThanOrEqual(button.frame.maxY, app.frame.maxY)
        }
        let cg = app.screenshot().image.cgImage!
        var pixels = [UInt8](repeating: 0, count: cg.width * cg.height * 4)
        pixels.withUnsafeMutableBytes { bytes in
            let context = CGContext(data: bytes.baseAddress, width: cg.width, height: cg.height, bitsPerComponent: 8, bytesPerRow: cg.width * 4, space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue)!
            context.draw(cg, in: CGRect(x: 0, y: 0, width: cg.width, height: cg.height))
        }
        let redColumns = stride(from: 0, to: pixels.count, by: 4).compactMap { i -> Int? in
            pixels[i] > 240 && pixels[i + 1] < 40 && pixels[i + 2] < 40 ? (i / 4) % cg.width : nil
        }
        XCTAssertFalse(redColumns.isEmpty)
        XCTAssertGreaterThanOrEqual(CGFloat(redColumns.min() ?? 0), 16 * CGFloat(cg.width) / app.frame.width, "Rendered photo pixels must respect the preview inset, not merely its AX frame")
        let removeFrame = app.buttons["coach-photo-remove"].frame
        let scale = CGFloat(cg.width) / app.frame.width
        let crop = cg.cropping(to: CGRect(x: removeFrame.minX * scale, y: removeFrame.minY * scale, width: removeFrame.width * scale, height: removeFrame.height * scale))!
        var actionPixels = [UInt8](repeating: 0, count: crop.width * crop.height * 4)
        actionPixels.withUnsafeMutableBytes { bytes in
            let context = CGContext(data: bytes.baseAddress, width: crop.width, height: crop.height, bitsPerComponent: 8, bytesPerRow: crop.width * 4, space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue)!
            context.draw(crop, in: CGRect(x: 0, y: 0, width: crop.width, height: crop.height))
        }
        // Purple action text on the light preview must not mix with black
        // transcript glyphs bleeding through the fixed composer accessory.
        if ProcessInfo.processInfo.environment["KM_CAMERA_LIGHT_PIXEL_GATE"] == "1" {
            let darkInk = stride(from: 0, to: actionPixels.count, by: 4).filter { i in actionPixels[i] < 80 && actionPixels[i + 1] < 80 && actionPixels[i + 2] < 80 }.count
            XCTAssertEqual(darkInk, 0, "Transcript must not bleed through photo actions")
        }
        shot(app, "km004-native-photo-largest")
    }
    @MainActor private func launchCamera(large: Bool = false) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-camera"
        app.launchEnvironment["KM_SIMULATOR_COACH_PHOTO_FIXTURE"] = "1"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        if large { app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] }
        app.launch()
        enterCoach(app)
        return app
    }
    @MainActor private func enterCoach(_ app: XCUIApplication) {
        let tab = app.tabBars.buttons["Coach"]
        XCTAssertTrue(tab.waitForExistence(timeout: 10))
        // A cold synthetic owner's installation can replace the first tab tree.
        // Re-enter after that reset, and require the destination before acting.
        for _ in 0..<3 {
            tab.tap()
            if app.textFields["coach-composer"].waitForExistence(timeout: 3) { return }
        }
        XCTFail("Coach composer did not appear after owner installation")
    }
    @MainActor private func shot(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
    @MainActor private func openCamera(_ app: XCUIApplication) {
        app.buttons["coach-actions"].tap(); app.buttons["coach-camera"].tap()
    }
}
