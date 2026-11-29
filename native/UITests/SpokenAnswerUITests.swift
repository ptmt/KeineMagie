import XCTest

final class SpokenAnswerUITests: XCTestCase {
    @MainActor func testSpokenEntryKeepsTextFallback() {
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "coach-assessment"
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10))
        app.tabBars.buttons["Coach"].tap()
        XCTAssertTrue(app.textFields["coach-answer-synthetic-coach"].waitForExistence(timeout: 10))
        let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "spoken-early-entry"; shot.lifetime = .keepAlways; add(shot)
        XCTAssertTrue(app.buttons["coach-spoken-synthetic-coach"].exists, "Separate spoken-answer exercise entry")
    }
}

extension SpokenAnswerUITests {
    @MainActor func launchLocal(expiry: Bool = false, storageFailure: Bool = false) throws -> XCUIApplication {
        let url = URL(fileURLWithPath: "/Users/tinyserve/.hermes/cache/scratch/km003/runtime/ready.json")
        let data = try Data(contentsOf: url)
        let info = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: String])
        let reset = try XCTUnwrap(URL(string: try XCTUnwrap(info["url"]) + "/__fixture/reset"))
        _ = try Data(contentsOf: reset)
        let app = XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"] = "spoken-local"
        app.launchEnvironment["KM_SPOKEN_FIXTURE_URL"] = info["url"]
        app.launchEnvironment["KM_SPOKEN_SYNTHETIC_INPUT"] = "1"
        if storageFailure { app.launchEnvironment["KM_SPOKEN_SYNTHETIC_STORAGE_FAILURE"] = "1" }
        if expiry { app.launchEnvironment["KM_SPOKEN_SYNTHETIC_EXPIRY_SECONDS"] = "10" }
        app.launchEnvironment["KM_SPOKEN_FIXTURE_TOKEN"] = info["token"]
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"] = UUID().uuidString
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["Coach"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["coach-profile"].waitForExistence(timeout: 12))
        return app
    }
    @MainActor func testLocalAVCaptureAndExplicitTranscription() throws {
        let app = try launchLocal()
        let entry = app.buttons["coach-spoken-one"]
        XCTAssertTrue(entry.waitForExistence(timeout: 12))
        entry.tap()
        let record = app.buttons["spoken-record"]
        XCTAssertTrue(record.waitForExistence(timeout: 12))
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record)
        waitForExpectations(timeout: 12)
        capture(app, "spoken-early-native-sheet")
        record.tap()
        let stop = app.buttons["spoken-stop"]
        XCTAssertTrue(stop.waitForExistence(timeout: 10), "Synthetic native AV input did not reach recording")
        Thread.sleep(forTimeInterval: 1.5)
        stop.tap()
        XCTAssertTrue(app.buttons["spoken-play"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["spoken-original-transcript"].exists, "Stop never automatically uploads")
        capture(app, "spoken-native-recording-preview")
        let play = app.buttons["spoken-play"]
        XCTAssertEqual(play.label, "Play recording", "No autoplay")
        play.tap()
        expectation(for: NSPredicate(format: "label == 'Play recording'"), evaluatedWith: play)
        waitForExpectations(timeout: 8)
        app.buttons["spoken-transcribe"].tap()
        XCTAssertTrue(app.staticTexts["spoken-original-transcript"].waitForExistence(timeout: 15))
        XCTAssertEqual(app.staticTexts["spoken-original-transcript"].label, "Ich warte auf den Bus.")
        XCTAssertTrue(app.textViews["spoken-preview"].exists)
        capture(app, "spoken-native-transcription-preview")
        app.buttons["spoken-apply"].tap()
        XCTAssertFalse(app.buttons["spoken-apply"].waitForExistence(timeout: 2))
        let draft = app.textFields.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-answer-' AND value == 'Ich warte auf den Bus.'")).firstMatch
        XCTAssertTrue(draft.waitForExistence(timeout: 8))
        XCTAssertFalse(app.staticTexts["coach-feedback"].exists, "Applying never automatically checks")
        let id = draft.identifier.replacingOccurrences(of: "coach-answer-", with: "")
        app.buttons["coach-check-" + id].tap()
        XCTAssertTrue(app.staticTexts["coach-feedback"].waitForExistence(timeout: 15))
        capture(app, "spoken-native-explicit-assessment")
    }
    @MainActor private func capture(_ app: XCUIApplication, _ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot()); attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
}

extension SpokenAnswerUITests {
    @MainActor func testLocalCancelAfterStopKeepsTextFallback() throws {
        let app = try launchLocal()
        let original = app.textFields["coach-answer-one"]
        XCTAssertTrue(original.waitForExistence(timeout: 12)); original.tap(); original.typeText("Existing typed answer")
        app.buttons["coach-spoken-one"].tap()
        let record = app.buttons["spoken-record"]; XCTAssertTrue(record.waitForExistence(timeout: 12))
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record); waitForExpectations(timeout: 12)
        record.tap(); XCTAssertTrue(app.buttons["spoken-stop"].waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 0.5); app.buttons["spoken-stop"].tap()
        XCTAssertTrue(app.buttons["spoken-transcribe"].waitForExistence(timeout: 5))
        app.buttons["spoken-cancel"].tap()
        XCTAssertFalse(app.buttons["spoken-play"].exists)
        XCTAssertFalse(app.buttons["spoken-transcribe"].exists)
        capture(app, "spoken-native-canceled-before-upload")
        app.buttons["Close"].tap()
        XCTAssertEqual(original.value as? String, "Existing typed answer")
    }
    @MainActor func testLocalMicrophoneDenialKeepsTextFallback() throws {
        let app = try launchLocal()
        XCTAssertTrue(app.buttons["coach-spoken-one"].waitForExistence(timeout: 12)); app.buttons["coach-spoken-one"].tap()
        let record = app.buttons["spoken-record"]; XCTAssertTrue(record.waitForExistence(timeout: 12))
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record); waitForExpectations(timeout: 12)
        record.tap()
        XCTAssertTrue(app.staticTexts["Microphone access was denied. You can type your answer."].waitForExistence(timeout: 10))
        XCTAssertFalse(app.buttons["spoken-transcribe"].exists)
        capture(app, "spoken-native-permission-denied")
        app.buttons["Close"].tap()
        XCTAssertTrue(app.textFields["coach-answer-one"].exists)
    }
}

extension SpokenAnswerUITests {
    @MainActor func testLocalEditedPreviewReopensAndAcknowledgedRevisionCanApplyAgain() throws {
        let app = try launchLocal()
        let original = app.buttons["coach-spoken-one"]; XCTAssertTrue(original.waitForExistence(timeout: 12)); original.tap()
        let record = app.buttons["spoken-record"]; XCTAssertTrue(record.waitForExistence(timeout: 12)); expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record); waitForExpectations(timeout: 12)
        record.tap(); XCTAssertTrue(app.buttons["spoken-stop"].waitForExistence(timeout: 10)); Thread.sleep(forTimeInterval: 0.5); app.buttons["spoken-stop"].tap()
        XCTAssertTrue(app.buttons["spoken-transcribe"].waitForExistence(timeout: 5)); app.buttons["spoken-transcribe"].tap()
        let preview = app.textViews["spoken-preview"]; XCTAssertTrue(preview.waitForExistence(timeout: 15)); preview.tap(); preview.typeText(" Hier.")
        let edited = try XCTUnwrap(preview.value as? String)
        XCTAssertEqual(app.staticTexts["spoken-original-transcript"].label, "Ich warte auf den Bus.")
        app.buttons["Close"].tap()
        let entry = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-spoken-' AND identifier != 'coach-spoken-one'")).firstMatch
        XCTAssertTrue(entry.waitForExistence(timeout: 8)); entry.tap(); XCTAssertTrue(preview.waitForExistence(timeout: 10)); XCTAssertEqual(preview.value as? String, edited)
        app.buttons["spoken-apply"].tap(); XCTAssertFalse(app.buttons["spoken-apply"].waitForExistence(timeout: 2))
        let draft = app.textFields.matching(NSPredicate(format: "identifier BEGINSWITH 'coach-answer-' AND value == %@", edited)).firstMatch
        XCTAssertTrue(draft.waitForExistence(timeout: 8))
        let stableDraft = app.textFields[draft.identifier]
        stableDraft.tap()
        stableDraft.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        stableDraft.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: edited.utf16.count + 10))
        XCTAssertTrue((stableDraft.value as? String) == "" || (stableDraft.value as? String) == "Answer", "Clear the existing draft before testing a repeated Apply")
        XCTAssertTrue(entry.exists); entry.tap(); XCTAssertTrue(preview.waitForExistence(timeout: 10)); app.buttons["spoken-apply"].tap()
        XCTAssertFalse(app.buttons["spoken-apply"].waitForExistence(timeout: 2), "Acknowledged revision must survive reopening")
        XCTAssertEqual(stableDraft.value as? String, edited)
        capture(app, "spoken-native-edit-reopen-second-apply")
    }
}


extension SpokenAnswerUITests {
    @MainActor func testLocalActiveSheetExpiresAudioAndTranscript() throws {
        let app = try launchLocal(expiry: true)
        let entry = app.buttons["coach-spoken-one"]; XCTAssertTrue(entry.waitForExistence(timeout: 12)); entry.tap()
        let record = app.buttons["spoken-record"]; XCTAssertTrue(record.waitForExistence(timeout: 12))
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record); waitForExpectations(timeout: 12)
        record.tap(); XCTAssertTrue(app.buttons["spoken-stop"].waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 0.5); app.buttons["spoken-stop"].tap()
        XCTAssertTrue(app.buttons["spoken-transcribe"].waitForExistence(timeout: 5)); app.buttons["spoken-transcribe"].tap()
        XCTAssertTrue(app.textViews["spoken-preview"].waitForExistence(timeout: 10))
        app.buttons["spoken-play"].tap()
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.textViews["spoken-preview"]); waitForExpectations(timeout: 14)
        XCTAssertFalse(app.staticTexts["spoken-original-transcript"].exists)
        XCTAssertFalse(app.buttons["spoken-play"].exists)
        XCTAssertFalse(app.buttons["spoken-apply"].exists)
        app.buttons["Close"].tap(); XCTAssertTrue(app.textFields["coach-answer-one"].exists)
    }
}


extension SpokenAnswerUITests {
    @MainActor func testLocalStopStorageFailureRetainsPlayableRecordingUntilCancel() throws {
        let app = try launchLocal(storageFailure: true)
        let entry = app.buttons["coach-spoken-one"]; XCTAssertTrue(entry.waitForExistence(timeout: 12)); entry.tap()
        let record = app.buttons["spoken-record"]; XCTAssertTrue(record.waitForExistence(timeout: 12))
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: record); waitForExpectations(timeout: 12)
        record.tap(); XCTAssertTrue(app.buttons["spoken-stop"].waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 0.5); app.buttons["spoken-stop"].tap()
        let play = app.buttons["spoken-play"]
        XCTAssertTrue(play.waitForExistence(timeout: 5), "Failed storage must retain the stopped recording")
        XCTAssertFalse(app.buttons["spoken-stop"].exists)
        XCTAssertTrue(app.staticTexts["spoken-error"].exists)
        if play.exists { play.tap(); expectation(for: NSPredicate(format: "label == 'Play recording'"), evaluatedWith: play); waitForExpectations(timeout: 8) }
        app.buttons["spoken-cancel"].tap(); XCTAssertFalse(play.exists)
        app.buttons["Close"].tap(); XCTAssertTrue(app.textFields["coach-answer-one"].exists)
    }
}
