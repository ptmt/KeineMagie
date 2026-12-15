import XCTest
@testable import KeineMagieCore

final class PodcastRecoveryTests: XCTestCase {
    private func job(_ fields: String) throws -> PodcastJob {
        try JSONDecoder().decode(PodcastJob.self, from: Data("{\"id\":\"Job_A\",\"url\":\"https://example.com/a\",\"source_language\":\"de\",\"target_language\":\"ru\",\"progress\":98,\(fields)}".utf8))
    }
    func testProjectionNeverEnablesLegacyRetry() throws {
        let fields = #"""
        "state":"failed","translation_recovery":{"token":"a","blocked":[{"batch_id":"b","positions":[0,1,3],"cause":"unknown"}],"continue_batches":0,"historical_uncertainty":true}
        """#
        XCTAssertFalse(try job(fields).canRetry)
    }
    func testRecoveredJobRetainsDeleteFence() throws {
        let saved = try job(#""state":"completed","deletion_prohibited":true"#)
        XCTAssertFalse(saved.canDelete)
        XCTAssertFalse(saved.canRetry)
        XCTAssertTrue(try job(#""state":"completed""#).canDelete)
    }
    func testGoProjection() throws {
        guard let path = ProcessInfo.processInfo.environment["KM_RECOVERY_JSON"] else { throw XCTSkip("Run Go projection overlay first") }
        let job = try JSONDecoder().decode(PodcastJob.self, from: Data(contentsOf: URL(fileURLWithPath: path)))
        let offer = try XCTUnwrap(job.translationRecovery)
        XCTAssertEqual(offer.continueBatches, 5)
        XCTAssertEqual(offer.blocked.map(\.passages), ["878–941"])
        XCTAssertEqual(job.summary?.state, "completed")
        func wire(_ suffix: String) throws -> PodcastJob {
            try JSONDecoder().decode(PodcastJob.self, from: Data(contentsOf: URL(fileURLWithPath: path + suffix)))
        }
        let old = try XCTUnwrap(wire(".historical").translationRecovery)
        XCTAssertEqual(old.continueBatches, 0)
        XCTAssertEqual(old.blocked.count, 9)
        XCTAssertTrue(old.blocked.allSatisfy { !old.isDefinite($0) })
        XCTAssertEqual(old.blocked.first?.passages, "878–941")
        let legacy = try XCTUnwrap(wire(".legacy").translationRecovery)
        XCTAssertEqual(legacy.continueBatches, 0)
        XCTAssertEqual(legacy.blocked.count, 8)
        XCTAssertTrue(legacy.blocked.allSatisfy { legacy.warningKey($0) == "podcast.duplicate" })
        let invalid = try XCTUnwrap(wire(".invalid").translationRecovery)
        XCTAssertEqual(invalid.blocked.map(\.passages), ["942–1005"])
        XCTAssertEqual(invalid.blocked.map(invalid.warningKey), ["podcast.invalid_batch"])
        let rejected = try XCTUnwrap(wire(".definite").translationRecovery)
        XCTAssertEqual(rejected.continueBatches, 0)
        XCTAssertEqual(rejected.blocked.map(\.passages), ["942–1005"])
        XCTAssertTrue(rejected.blocked.allSatisfy(rejected.isDefinite))
        let done = try wire(".completed")
        XCTAssertEqual(done.id, job.id)
        XCTAssertFalse(done.canDelete)
        XCTAssertNil(done.translationRecovery)
    }
    func testHistoricalAndMalformedProjection() throws {
        let fields = #"""
        "state":"failed","segments":[{"text":"a","start":0,"end":1},{"text":"b","start":1,"end":2},{"text":"c","start":2,"end":3},{"text":"d","start":3,"end":4}],
        "translation_recovery":{"token":"a","blocked":[{"batch_id":"b","positions":[0,1,3],"cause":"unknown"}],"continue_batches":2,"historical_uncertainty":true}
        """#
        let offer = try XCTUnwrap(job(fields).translationRecovery)
        XCTAssertEqual(offer.blocked.first?.passages, "1–2, 4")
        XCTAssertEqual(offer.continueBatches, 0)
        for invalid in ["0,1,4", "1,0", "-1", "1,1", ""] {
            XCTAssertNil(try job(fields.replacingOccurrences(of: "0,1,3", with: invalid)).translationRecovery)
        }
    }
    func testRecoveryAndUncertaintyAreDistinct() throws {
        XCTAssertTrue(try job("\"state\":\"queued\",\"recovery_at\":\"2026-12-01T00:00:00Z\"").recovering)
        XCTAssertFalse(try job("\"state\":\"queued\",\"recovery_at\":\"invalid\"").recovering)
        XCTAssertFalse(try job("\"state\":\"failed\",\"translation_pending\":true").canDelete)
        XCTAssertTrue(try job("\"state\":\"failed\"").canDelete)
        XCTAssertFalse(try job("\"state\":\"queued\"").canDelete)
        XCTAssertFalse(try job("\"state\":\"failed\",\"translation_pending\":true").canRetry)
        XCTAssertFalse(try job("\"state\":\"failed\",\"attempts\":3").canRetry)
        XCTAssertTrue(try job("\"state\":\"failed\",\"attempts\":1,\"error_code\":\"provider_invalid_output\"").canRetry)
        XCTAssertTrue(try job("\"state\":\"failed\",\"error_code\":\"provider_rejected\"").canRetry)
    }
}
