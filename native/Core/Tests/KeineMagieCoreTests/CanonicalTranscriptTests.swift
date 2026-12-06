import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import KeineMagieCore

final class CanonicalTranscriptTests: XCTestCase {
    func decode(_ extra: String = "") throws -> PodcastJob {
        try JSONDecoder().decode(PodcastJob.self, from: Data((#"{"id":"synthetic-job-000000001","url":"https://example.org/a","source_language":"de","target_language":"ru","state":"completed","progress":100,"segments":[{"start":0,"end":1,"text":"Echo","translation":"Один"},{"start":1,"end":2,"text":"Echo.","translation":"Два"}]"# + extra + "}").utf8))
    }
    func testOldServerSingletonFallback() throws {
        let job = try decode()
        XCTAssertEqual(job.readingUnits.map(\.segmentIDs), [[0], [1]])
        XCTAssertNil(job.transcriptUnits)
    }
    func testServerMembershipAndMixedMarksPreserveConstituents() throws {
        let job = try decode(#", "transcript_units":[{"id":"lv1_opaque","kind":"legacy-view-v1","segment_ids":[0,1]}]"#)
        XCTAssertEqual(job.readingUnits.count, 1)
        XCTAssertEqual(job.readingUnits[0].markState([1]), .mixed)
        XCTAssertEqual(job.readingUnits[0].segmentIDs.map { job.segments[$0].translation }, ["Один", "Два"])
    }
    func testRejectInvalidMembershipAndTimestamp() throws {
        for extra in [#", "transcript_units":[{"id":"x","kind":"legacy-view-v1","segment_ids":[1,0]}]"#, #", "source_version":42"#, #", "transcript_units":{}"#] {
            XCTAssertThrowsError(try decode(extra))
        }
        let bad = #"{"start":2,"end":1,"text":"invalid"}"#
        XCTAssertThrowsError(try JSONDecoder().decode(PodcastSegment.self, from: Data(bad.utf8)))
    }
}

extension CanonicalTranscriptTests {
    func testAtomicOpaqueUnitRoute() throws {
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        let request = try api.transcriptUnitRequest(id: "synthetic-job-000000001", unitID: "cs1_opaque.u0", favorite: true, owner: "owner")
        XCTAssertEqual(request.url?.path, "/v1/learning/episodes/synthetic-job-000000001/transcript-units/cs1_opaque.u0")
        XCTAssertEqual(request.httpMethod, "PUT")
        XCTAssertEqual(try JSONSerialization.jsonObject(with: request.httpBody!) as? [String: Bool], ["favorite": true])
        XCTAssertThrowsError(try api.transcriptUnitRequest(id: "synthetic-job-000000001", unitID: "../escape", favorite: true, owner: "owner"))
    }
}
extension CanonicalTranscriptTests {
    func testExactCanonicalEquivalentSearchKeepsOriginalUTF16() {
        let source = "😀 Cafe\u{301} Echo Echo"
        XCTAssertEqual(TranscriptSelection.matches("Café", in: source), [NSRange(location: 3, length: 5)])
        XCTAssertEqual(TranscriptSelection.matches("Echo", in: source), [NSRange(location: 9, length: 4), NSRange(location: 14, length: 4)])
    }
    func testVocabularySelectionBindsNonfirstMemberAndVersion() throws {
        let job = try decode(#", "transcript_units":[{"id":"lv1_opaque","kind":"legacy-view-v1","segment_ids":[0,1]}]"#)
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        let request = try api.vocabularySaveRequest(job: job, unit: job.readingUnits[0], segment: 1, term: "Echo", range: NSRange(location: 0, length: 4), translated: false)
        let payload = try XCTUnwrap(JSONSerialization.jsonObject(with: request.httpBody!) as? [String: Any])
        XCTAssertEqual(payload["segment_id"] as? Int, 1)
        XCTAssertEqual(payload["source_text"] as? String, "Echo.")
        XCTAssertEqual(payload["from_utf16"] as? Int, 0)
        XCTAssertThrowsError(try api.vocabularySaveRequest(job: job, unit: job.readingUnits[0], segment: 1, term: "Echo", range: nil, translated: false))
        XCTAssertThrowsError(try api.vocabularySaveRequest(job: job, unit: job.readingUnits[0], segment: 1, term: "Echo", range: NSRange(location: 0, length: 4), translated: true))
    }
}
extension CanonicalTranscriptTests {
    func testActualGoCanonicalLegacyMixedAndReload() throws {
        guard let directory = ProcessInfo.processInfo.environment["KM_CANONICAL_WIRE_DIR"] else { throw XCTSkip("Run native/ci/verify_canonical_wire.py") }
        func bytes(_ name: String) throws -> Data { try Data(contentsOf: URL(fileURLWithPath: directory).appendingPathComponent(name + ".json")) }
        let raw = try JSONDecoder().decode(PodcastJob.self, from: bytes("raw"))
        XCTAssertFalse(raw.annotationReady)
        XCTAssertEqual(raw.readingUnits.count, 3)
        XCTAssertTrue(raw.readingUnits.allSatisfy { $0.id.isEmpty && $0.kind == "raw-recognition-v1" })
        let canonical = try JSONDecoder().decode(PodcastJob.self, from: bytes("canonical"))
        XCTAssertEqual(canonical.readingUnits.count, 2)
        XCTAssertEqual(canonical.segments[0].text, "Dr. Ada sieht 😀 é.")
        XCTAssertEqual(canonical.segments[1].translation, "Второй точный перевод")
        XCTAssertEqual(canonical.rawSegments?.count, 3)
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        let manual = try api.vocabularySaveRequest(job: canonical, unit: canonical.readingUnits[0], segment: 0, term: "Ada", range: nil, translated: false)
        let payload = try JSONSerialization.jsonObject(with: manual.httpBody!) as! [String: Any]
        XCTAssertEqual(payload["source_version"] as? String, canonical.sourceVersion)
        XCTAssertNil(payload["from_utf16"])
        var corrupted = try JSONSerialization.jsonObject(with: bytes("canonical")) as! [String: Any]
        var segments = corrupted["segments"] as! [[String: Any]]
        segments[0]["start"] = 0.1
        corrupted["segments"] = segments
        XCTAssertThrowsError(try JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: corrupted)))

        let checkpoint = try JSONDecoder().decode(PodcastJob.self, from: bytes("protected-checkpoint"))
        XCTAssertTrue(checkpoint.annotationReady)
        XCTAssertEqual(checkpoint.readingUnits[0].kind, "legacy-view-v1")
        XCTAssertEqual(checkpoint.segments[1].translation, "Два")
        let legacy = try JSONDecoder().decode(PodcastJob.self, from: bytes("legacy"))
        let mixed = try JSONDecoder().decode(PassageGroups.self, from: bytes("mixed"))
        XCTAssertEqual(legacy.readingUnits.count, 1)
        XCTAssertEqual(legacy.readingUnits[0].markState(mixed.starredIDs), .mixed)
        let reload = try JSONDecoder().decode(PodcastJob.self, from: bytes("reload"))
        let marked = try JSONDecoder().decode(PassageGroups.self, from: bytes("marked"))
        XCTAssertEqual(reload.readingUnits[0].markState(marked.starredIDs), .all)
        let old = try JSONDecoder().decode(PodcastJob.self, from: bytes("old-server"))
        XCTAssertNil(old.transcriptUnits)
        XCTAssertEqual(old.readingUnits.count, 2)
    }
}
extension CanonicalTranscriptTests {
    func testRawRecognitionCannotAnnotate() throws {
        let raw = try decode(#", "segmentation_version":"canonical-v1", "transcript_units":[{"id":"","kind":"raw-recognition-v1","segment_ids":[0]},{"id":"","kind":"raw-recognition-v1","segment_ids":[1]}]"#)
        XCTAssertFalse(raw.annotationReady)
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        XCTAssertThrowsError(try api.vocabularySaveRequest(job: raw, unit: raw.readingUnits[0], segment: 0, term: "Echo", range: NSRange(location: 0, length: 4), translated: false))
    }
    func testNonfirstMemberSecondOccurrenceIsExactAndSurrogateSafe() throws {
        let original = try decode(#", "transcript_units":[{"id":"lv1_opaque","kind":"legacy-view-v1","segment_ids":[0,1]}]"#)
        var object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(original)) as! [String: Any]
        var segments = object["segments"] as! [[String: Any]]
        segments[1]["text"] = "😀 é Echo Echo"
        object["segments"] = segments
        let job = try JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: object))
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        let request = try api.vocabularySaveRequest(job: job, unit: job.readingUnits[0], segment: 1, term: "Echo", range: NSRange(location: 11, length: 4), translated: false)
        let body = try JSONSerialization.jsonObject(with: request.httpBody!) as! [String: Any]
        XCTAssertEqual(body["segment_id"] as? Int, 1)
        XCTAssertEqual(body["from_utf16"] as? Int, 11)
        XCTAssertEqual(body["to_utf16"] as? Int, 15)
        XCTAssertEqual(body["source_text"] as? String, "😀 é Echo Echo")
        XCTAssertNil(PodcastJob.exactUTF16("😀", 1, 2))
        XCTAssertThrowsError(try api.vocabularySaveRequest(job: job, unit: job.readingUnits[0], segment: 1, term: "Echo", range: NSRange(location: 11, length: 8), translated: false))
    }
}
extension CanonicalTranscriptTests {
    func testCanonicalMetadataWithoutSourceVersionIsRejected() throws {
        let original = try decode()
        var object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(original)) as! [String: Any]
        var segments = object["segments"] as! [[String: Any]]
        segments[0]["canonical_id"] = "cs1_missing.u0"
        object["segments"] = segments
        XCTAssertThrowsError(try JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: object)))
    }
}
extension CanonicalTranscriptTests {
    func testProtectedHistoricalCheckpointUsesExplicitLegacyUnits() throws {
        let legacy = try decode(#", "segmentation_version":"canonical-v1", "transcript_units":[{"id":"lv1_checkpoint","kind":"legacy-view-v1","segment_ids":[0,1]}]"#)
        XCTAssertTrue(legacy.annotationReady, "An admission policy alone must not reinterpret a protected historical translation checkpoint")
        XCTAssertEqual(legacy.readingUnits[0].segmentIDs, [0,1])
    }
}
extension CanonicalTranscriptTests {
    @MainActor func testNativeVocabularyWritesThroughActualGoHTTP() async throws {
        guard let address = ProcessInfo.processInfo.environment["KM_CANONICAL_LIVE_URL"], let base = URL(string: address) else { throw XCTSkip("Run native/ci/verify_canonical_wire.py") }
        func get(_ path: String) async throws -> Data {
            let (data, response) = try await URLSession.shared.data(from: base.appendingPathComponent(path))
            XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
            return data
        }
        _ = try await get("_fixture/legacy")
        let session = try JSONSerialization.jsonObject(with: await get("v1/auth/session")) as! [String: Any]
        let owner = (session["user"] as! [String: Any])["id"] as! String
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://native.invalid"), token: "synthetic", transport: { request in
            var local = request
            var url = URLComponents(url: base, resolvingAgainstBaseURL: false)!
            url.path = request.url!.path; url.query = request.url!.query
            local.url = url.url
            let (data, response) = try await URLSession.shared.data(for: local)
            return AuthResponse(data: data, status: (response as! HTTPURLResponse).statusCode)
        })
        let legacyLibrary = try await api.library()
        let legacy = try XCTUnwrap(legacyLibrary.items.first)
        let request = try api.vocabularySaveRequest(job: legacy, unit: legacy.readingUnits[0], segment: 1, term: "Echo", range: NSRange(location: 5, length: 4), translated: false)
        let saved = try await api.saveVocabulary(request, owner: owner)
        XCTAssertEqual(saved.segmentID, 1)
        XCTAssertEqual(saved.quote, "Echo Echo.")
        XCTAssertEqual(saved.fromUTF16, 5)
        XCTAssertEqual(saved.toUTF16, 9)
        _ = try await get("_fixture/canonical")
        let canonicalLibrary = try await api.library()
        let canonical = try XCTUnwrap(canonicalLibrary.items.first)
        let manual = try api.vocabularySaveRequest(job: canonical, unit: canonical.readingUnits[0], segment: 0, term: "Ada", range: nil, translated: false)
        let contextual = try await api.saveVocabulary(manual, owner: owner)
        XCTAssertEqual(contextual.sourceVersion, canonical.sourceVersion)
        XCTAssertNil(contextual.fromUTF16)
        XCTAssertNil(contextual.toUTF16)
    }
}

extension CanonicalTranscriptTests {
    func testActualGoCanonicalSubscriptionPreparationIsReadOnlySummary() throws {
        guard let directory = ProcessInfo.processInfo.environment["KM_CANONICAL_WIRE_DIR"] else { throw XCTSkip("Run native/ci/verify_canonical_wire.py") }
        let data = try Data(contentsOf: URL(fileURLWithPath: directory).appendingPathComponent("subscriptions.json"))
        let feeds = try JSONDecoder().decode(PodcastSubscriptions.self, from: data)
        let summary = try XCTUnwrap(feeds.items.first?.episodes.first?.preparation)
        XCTAssertTrue(summary.segments.isEmpty)
        XCTAssertNotNil(summary.sourceVersion)
        XCTAssertFalse(try XCTUnwrap(summary.rawSegments).isEmpty)
        let full = try JSONDecoder().decode(PodcastJob.self, from: Data(contentsOf: URL(fileURLWithPath: directory).appendingPathComponent("canonical.json")))
        XCTAssertEqual(summary.sourceVersion, full.sourceVersion)
        XCTAssertEqual(summary.rawSegments?.map(\.text), full.rawSegments?.map(\.text))
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        XCTAssertThrowsError(try api.vocabularySaveRequest(job: summary, unit: full.readingUnits[0], segment: 0, term: "Ada", range: nil, translated: false))
        XCTAssertFalse(summary.annotationReady)
        XCTAssertTrue(summary.readingUnits.isEmpty)
        // Identical truncated bytes remain invalid as a full job response.
        XCTAssertThrowsError(try JSONDecoder().decode(PodcastJob.self, from: JSONEncoder().encode(summary)))
        var object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(full)) as! [String: Any]
        var episode: [String: Any] = ["id":"episode", "title":"Episode", "url":full.url]
        var segments = object["segments"] as! [[String: Any]]
        segments[0]["start"] = 0.1
        object["segments"] = segments
        episode["preparation"] = object
        // The nested context cannot bypass validation when transcript bytes are present.
        XCTAssertThrowsError(try JSONDecoder().decode(PodcastEpisode.self, from: JSONSerialization.data(withJSONObject: episode)))
        object["segments"] = NSNull()
        episode["preparation"] = object
        let typed = try XCTUnwrap(JSONDecoder().decode(PodcastEpisode.self, from: JSONSerialization.data(withJSONObject: episode)).preparation)
        XCTAssertEqual(typed.transcriptUnits?.count, full.transcriptUnits?.count)
        XCTAssertTrue(typed.readingUnits.isEmpty)
        XCTAssertFalse(typed.annotationReady)
    }
}

extension CanonicalTranscriptTests {
    func testOverlappingOccurrencesKeepEmojiAndDecomposedOffsets() {
        XCTAssertEqual(TranscriptSelection.matches("ana", in: "banana banana"), [NSRange(location: 1, length: 3), NSRange(location: 3, length: 3), NSRange(location: 8, length: 3), NSRange(location: 10, length: 3)])
        XCTAssertEqual(TranscriptSelection.matches("😀😀", in: "😀😀😀"), [NSRange(location: 0, length: 4), NSRange(location: 2, length: 4)])
        XCTAssertEqual(TranscriptSelection.matches("👩", in: "👩‍👩‍👧"), [NSRange(location: 0, length: 2), NSRange(location: 3, length: 2)])
        XCTAssertEqual(TranscriptSelection.matches("éé", in: "😀 e\u{301}e\u{301}e\u{301}"), [NSRange(location: 3, length: 4), NSRange(location: 5, length: 4)])
    }
    func testReaderSearchUsesFullSourceAndOneNavigationStopPerMatchingRow() throws {
        let source = "😀 e\u{301} " + String(repeating: "unrelated ", count: 800) + "banana banana"
        let segment = try JSONDecoder().decode(PodcastSegment.self, from: JSONSerialization.data(withJSONObject: ["start":0, "end":1, "text":source, "translation":"Текст"]))
        let segments = Array(repeating: try decode().segments[0], count: 2113) + [segment, segment]
        // This is the reader's actual navigation input, independent of its row window.
        XCTAssertEqual(EpisodeNavigation.matches("ana", segments: segments), [2113, 2114])
        let ranges = TranscriptSelection.matches("ana", in: segments[2113].text)
        XCTAssertEqual(ranges.count, 4)
        XCTAssertTrue(ranges.allSatisfy { PodcastJob.exactUTF16(source, $0.location, NSMaxRange($0)) == "ana" })
        XCTAssertEqual(EpisodeNavigation.matches("Текст", segments: segments), [2113, 2114])
        XCTAssertEqual(EpisodeNavigation.matches("  ", segments: segments), [])
    }
}

extension CanonicalTranscriptTests {
    func testImportAdvertisesCanonicalCapabilityWithoutConsent() throws {
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.org"), token: "token")
        let request = try api.importRequest(url: "https://example.org/a.mp3", source: "de")
        XCTAssertEqual(request.value(forHTTPHeaderField: "X-Transcript-Capability"), "canonical-v1")
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: request.httpBody!) as? [String: String])
        XCTAssertEqual(body, ["url": "https://example.org/a.mp3", "source_language": "de"])
    }
}
