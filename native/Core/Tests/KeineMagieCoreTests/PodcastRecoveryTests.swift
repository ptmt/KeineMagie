import XCTest
@testable import KeineMagieCore

final class PodcastRecoveryTests: XCTestCase {
    private func job(_ fields: String) throws -> PodcastJob {
        try JSONDecoder().decode(PodcastJob.self, from: Data("{\"id\":\"Job_A\",\"url\":\"https://example.com/a\",\"source_language\":\"de\",\"target_language\":\"ru\",\"progress\":98,\(fields)}".utf8))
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
