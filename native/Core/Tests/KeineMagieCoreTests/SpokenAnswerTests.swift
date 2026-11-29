import XCTest
@testable import KeineMagieCore

final class SpokenAnswerTests: XCTestCase {
    func testPreviewCannotOverwriteAnExistingAnswerDraft() throws {
        let record = try JSONDecoder().decode(SpokenAnswerRecord.self, from: Data(#"{"id":"s","turn_id":"s","original_turn_id":"one","state":"completed","transcript":"Original answer","preview":"Edited answer","revision":1,"created_at":"now","expires_at":"later"}"#.utf8))
        XCTAssertEqual(try record.applying(to: ""), "Edited answer")
        XCTAssertThrowsError(try record.applying(to: "Existing answer"))
        XCTAssertEqual(record.transcript, "Original answer")
    }
    func testMultipartUsesOwnerAndOriginalAudioWithoutSubscriptionFallback() async throws {
        let audio = Data([0,1,2,3])
        let client = APIClient(endpoint: try ServerEndpoint("https://example.com"), token: "synthetic", transport: { request in
            XCTAssertEqual(request.url?.path, "/v1/learning/coach/spoken")
            XCTAssertEqual(request.httpMethod, "POST")
            XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer synthetic")
            XCTAssertTrue(request.value(forHTTPHeaderField: "Content-Type")?.hasPrefix("multipart/form-data; boundary=") == true)
            let body = try XCTUnwrap(request.httpBody)
            XCTAssertNotNil(body.range(of: audio))
            XCTAssertTrue(String(decoding: body, as: UTF8.self).contains("name=\"owner_id\"\r\n\r\nowner"))
            return AuthResponse(data: Data(#"{"id":"s","turn_id":"s","original_turn_id":"one","state":"completed","transcript":"Original","preview":"Original","revision":1,"created_at":"now","expires_at":"later"}"#.utf8), status: 200)
        })
        let result = try await client.transcribeSpoken(id: "s", owner: "owner", audio: audio)
        XCTAssertEqual(result.transcript, "Original")
    }
}

extension SpokenAnswerTests {
    func testRecordingStoreIsPrivateOwnerScopedAndExpires() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let store = SpokenRecordingStore(root: root)
        try store.save(audio: Data([1,2,3]), origin: "https://example.com", owner: "one", exercise: "s", now: Date(timeIntervalSince1970: 100))
        XCTAssertEqual(try store.load(origin: "https://example.com", owner: "one", exercise: "s", now: Date(timeIntervalSince1970: 101)), Data([1,2,3]))
        XCTAssertNil(try store.load(origin: "https://example.com", owner: "two", exercise: "s", now: Date(timeIntervalSince1970: 101)))
        for url in try FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: nil) {
            let attributes = try FileManager.default.attributesOfItem(atPath: url.path)
            XCTAssertEqual((attributes[.posixPermissions] as? NSNumber)?.intValue, 0o600)
        }
        XCTAssertNil(try store.load(origin: "https://example.com", owner: "one", exercise: "s", now: Date(timeIntervalSince1970: 90000)))
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: root.path).count, 0)
    }
}

@MainActor private final class TestSpokenRecorder: SpokenRecorder {
    var permissionContinuation: CheckedContinuation<Bool, Never>?
    var stops = 0
    var starts = 0
    var cancels = 0
    func permission() async -> Bool { await withCheckedContinuation { permissionContinuation = $0 } }
    func start() throws { starts += 1 }
    func stop() throws -> Data { stops += 1; return Data([1,2,3]) }
    func cancel() { cancels += 1 }
}
extension SpokenAnswerTests {
    @MainActor func testLatePermissionDoesNotRecordForAReplacementOwner() async throws {
        let recorder = TestSpokenRecorder()
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let capture = SpokenCaptureCoordinator(recorder: recorder, store: SpokenRecordingStore(root: root))
        capture.identity(origin: "https://example.com", owner: "one", exercise: "s")
        let task = Task { await capture.record() }
        while recorder.permissionContinuation == nil { await Task.yield() }
        capture.identity(origin: "https://example.com", owner: "two", exercise: "s")
        recorder.permissionContinuation?.resume(returning: true)
        await task.value
        XCTAssertEqual(recorder.starts, 0)
        XCTAssertEqual(capture.phase, .idle)
        XCTAssertNil(capture.audio)
    }
    @MainActor func testStopPreservesRecordingAndExplicitCancelDeletesIt() async throws {
        let recorder = TestSpokenRecorder()
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let store = SpokenRecordingStore(root: root)
        let capture = SpokenCaptureCoordinator(recorder: recorder, store: store)
        capture.identity(origin: "https://example.com", owner: "one", exercise: "s")
        let task = Task { await capture.record() }
        while recorder.permissionContinuation == nil { await Task.yield() }
        recorder.permissionContinuation?.resume(returning: true)
        await task.value
        try capture.stop()
        XCTAssertEqual(capture.phase, .preview)
        XCTAssertEqual(try store.load(origin: "https://example.com", owner: "one", exercise: "s"), Data([1,2,3]))
        try capture.cancel()
        XCTAssertNil(try store.load(origin: "https://example.com", owner: "one", exercise: "s"))
        XCTAssertNil(capture.audio)
    }
}

extension SpokenAnswerTests {
    func testProviderAuthenticationFailureIsDistinctFromLearnerSessionExpiry() async throws {
        let client = APIClient(endpoint: try ServerEndpoint("https://example.com"), token: "synthetic", transport: { _ in
            AuthResponse(data: Data(#"{"code":"coach_spoken_provider_auth","error":"upstream private content must never surface"}"#.utf8), status: 401)
        })
        do { _ = try await client.transcribeSpoken(id: "s", owner: "one", audio: Data([1])); XCTFail("Expected structured failure") }
        catch let error as SpokenAnswerServiceError { XCTAssertEqual(error.status, 401); XCTAssertEqual(error.code, "coach_spoken_provider_auth") }
    }
}

extension SpokenAnswerTests {
    func testSavedPreviewKeepsOriginalTranscriptAndBaseRevision() throws {
        let draft = SpokenPreviewDraft(transcript: "Original", preview: "My edit", revision: 3)
        let restored = try JSONDecoder().decode(SpokenPreviewDraft.self, from: JSONEncoder().encode(draft))
        XCTAssertEqual(restored.transcript, "Original")
        XCTAssertEqual(restored.preview, "My edit")
        XCTAssertEqual(restored.revision, 3)
    }
}

extension SpokenAnswerTests {
    func testAbandonedAudioIsSweptBeforeAnotherDraftUsesCapacity() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let store = SpokenRecordingStore(root: root)
        for id in 0..<50 { try store.save(audio: Data([1]), origin: "https://example.com", owner: "old", exercise: String(id), now: Date(timeIntervalSince1970: 100)) }
        try store.save(audio: Data([2]), origin: "https://example.com", owner: "new", exercise: "fresh", now: Date(timeIntervalSince1970: 90000))
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: root.path).count, 1)
    }
    func testPreviewExpiryIsFixedWhenAcknowledgingAnEdit() throws {
        let first = SpokenPreviewDraft(transcript: "Original", preview: "Edit", revision: 1, expiresAt: Date(timeIntervalSince1970: 200))
        let next = first.acknowledging(preview: "Edit", revision: 2)
        XCTAssertEqual(next.expiresAt, first.expiresAt)
        XCTAssertEqual(next.revision, 2)
    }
}

extension SpokenAnswerTests {
    func testCancelAndGlobalSweepDeletePrivatePreviewWithAudio() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let store = SpokenRecordingStore(root: root)
        let draft = SpokenPreviewDraft(transcript: "Original private transcript", preview: "Edit", revision: 1, expiresAt: Date(timeIntervalSince1970: 200))
        try store.savePreview(draft, origin: "origin", owner: "old", exercise: "one", now: Date(timeIntervalSince1970: 100))
        try store.sweep(now: Date(timeIntervalSince1970: 201))
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: root.path).count, 0)
        try store.savePreview(draft, origin: "origin", owner: "old", exercise: "one", now: Date(timeIntervalSince1970: 100))
        try store.remove(origin: "origin", owner: "old", exercise: "one")
        XCTAssertNil(try store.loadPreview(origin: "origin", owner: "old", exercise: "one", now: Date(timeIntervalSince1970: 101)))
    }
}

extension SpokenAnswerTests {
    func testLegacyUnexpiredPreviewCacheCannotRetainPrivateTranscriptsForever() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let cache = ContentCache(root: root)
        try cache.save(Data(#"{"s":{"transcript":"Private original","preview":"Edited","revision":1}}"#.utf8), dataset: "coach-spoken-previews", server: "origin", owner: "abandoned-owner")
        try cache.purgeLegacySpokenPreviews()
        XCTAssertNil(try cache.loadImmediately(dataset: "coach-spoken-previews", server: "origin", owner: "abandoned-owner"))
    }
}

extension SpokenAnswerTests {
    func testOnlyProvenReadyRecoveryAllowsAnExplicitUpload() throws {
        for state in ["ready", "dispatched", "unknown", "completed", "expired", "canceled"] {
            let data = try JSONSerialization.data(withJSONObject: ["id":"s", "turn_id":"s", "original_turn_id":"one", "state":state, "transcript":"", "preview":"", "revision":0, "created_at":"now", "expires_at":"later"])
            let record = try JSONDecoder().decode(SpokenAnswerRecord.self, from: data)
            XCTAssertEqual(record.mayUpload, state == "ready")
        }
    }
}

extension SpokenAnswerTests {
    func testAcknowledgmentRetainsUnsavedTypingAgainstItsNewBaseRevision() {
        let local = SpokenPreviewDraft(transcript: "Original", preview: "Later typing", revision: 1, serverPreview: "Before typing")
        let accepted = local.acknowledging(preview: "Submitted text", revision: 2)
        XCTAssertEqual(accepted.preview, "Later typing")
        XCTAssertEqual(accepted.serverPreview, "Submitted text")
        XCTAssertEqual(accepted.revision, 2)
        XCTAssertTrue(accepted.hasUnsavedEdits)
    }
}

extension SpokenAnswerTests {
    func testAbandonedTemporaryCaptureFilesExpireWithoutTouchingOtherFiles() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let files = FileManager.default, now = Date()
        for directory in ["KMSpokenCapture", "KMSpokenSynthetic"] {
            let folder = root.appendingPathComponent(directory)
            try files.createDirectory(at: folder, withIntermediateDirectories: true)
            for name in ["old.wav", "fresh.wav", "other.txt"] {
                let url = folder.appendingPathComponent(name)
                try Data([1,2,3]).write(to: url)
                try files.setAttributes([.modificationDate: name == "fresh.wav" ? now : now.addingTimeInterval(-86401)], ofItemAtPath: url.path)
            }
        }
        try SpokenRecordingStore.sweepAbandonedCaptures(in: root, now: now)
        for directory in ["KMSpokenCapture", "KMSpokenSynthetic"] {
            let folder = root.appendingPathComponent(directory)
            XCTAssertFalse(files.fileExists(atPath: folder.appendingPathComponent("old.wav").path))
            XCTAssertTrue(files.fileExists(atPath: folder.appendingPathComponent("fresh.wav").path))
            XCTAssertTrue(files.fileExists(atPath: folder.appendingPathComponent("other.txt").path))
        }
    }
}

extension SpokenAnswerTests {
    @MainActor func testActiveRecordingExpiresAtStoredPreviewDeadline() async throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let store = SpokenRecordingStore(root: root)
        try store.save(audio: Data([1,2,3]), origin: "origin", owner: "one", exercise: "s")
        try store.savePreview(SpokenPreviewDraft(transcript: "Private", preview: "Edit", revision: 1, expiresAt: Date().addingTimeInterval(0.3)), origin: "origin", owner: "one", exercise: "s")
        let capture = SpokenCaptureCoordinator(recorder: TestSpokenRecorder(), store: store)
        capture.identity(origin: "origin", owner: "one", exercise: "s")
        XCTAssertNotNil(capture.audio)
        try await Task.sleep(for: .seconds(0.5))
        XCTAssertNil(capture.audio, "An active capture must release expired private audio without another storage access")
        XCTAssertEqual(capture.phase, .idle)
    }
}


extension SpokenAnswerTests {
    @MainActor func testStopStorageFailureRetainsBoundedAudioAndCanRetryWithoutStoppingTwice() async throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        try Data([0]).write(to: root) // Real ENOTDIR storage failure.
        let store = SpokenRecordingStore(root: root), recorder = TestSpokenRecorder()
        let capture = SpokenCaptureCoordinator(recorder: recorder, store: store)
        capture.identity(origin: "origin", owner: "one", exercise: "s")
        let recording = Task { await capture.record() }
        while recorder.permissionContinuation == nil { await Task.yield() }
        recorder.permissionContinuation?.resume(returning: true); await recording.value
        XCTAssertThrowsError(try capture.stop())
        XCTAssertEqual(capture.phase, .preview)
        XCTAssertEqual(capture.audio, Data([1,2,3]))
        XCTAssertEqual(capture.error, "storage")
        let deadline = capture.expiresAt
        try FileManager.default.removeItem(at: root)
        try capture.stop() // Explicit retry saves the retained bytes.
        XCTAssertEqual(recorder.stops, 1)
        XCTAssertEqual(try store.expiry(origin: "origin", owner: "one", exercise: "s"), deadline)
        XCTAssertNil(capture.error)
        XCTAssertEqual(try store.load(origin: "origin", owner: "one", exercise: "s"), Data([1,2,3]))
        try capture.cancel(); XCTAssertNil(capture.audio)
    }
}
