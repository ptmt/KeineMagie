import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import KeineMagieCore

final class IntegratedCapabilityTests: XCTestCase {
    func testActualGoSameOwnerNewAndInstalledRequestShapes() async throws {
        guard let path = ProcessInfo.processInfo.environment["KM_INTEGRATED_WIRE_READY"] else {
            throw XCTSkip("Run scripts/verify_integrated_capability.py")
        }
        let config = try JSONDecoder().decode([String:String].self, from: Data(contentsOf: URL(fileURLWithPath:path)))
        let api = PodcastAPI(endpoint: try ServerEndpoint(try XCTUnwrap(config["url"]), allowLocalHTTP:true), token: try XCTUnwrap(config["token"]))
        let newRequest = try api.importRequest(url:"https://example.invalid/new.mp3",source:"de")
        let (newData,newResponse) = try await URLSession.shared.data(for:newRequest)
        XCTAssertEqual((newResponse as? HTTPURLResponse)?.statusCode,202)
        let canonical = try JSONDecoder().decode(PodcastJob.self,from:newData)
        XCTAssertEqual(canonical.segmentationVersion,"canonical-v1")
        var installed = try api.importRequest(url:"https://example.invalid/installed.mp3",source:"de")
        installed.setValue(nil,forHTTPHeaderField:"X-Transcript-Capability")
        let (oldData,oldResponse) = try await URLSession.shared.data(for:installed)
        XCTAssertEqual((oldResponse as? HTTPURLResponse)?.statusCode,202)
        let legacy = try JSONDecoder().decode(PodcastJob.self,from:oldData)
        XCTAssertNil(legacy.segmentationVersion)
        XCTAssertNotEqual(canonical.id,legacy.id)
        var read = newRequest
        read.httpMethod = "GET"; read.httpBody = nil
        read.url = URL(string: try XCTUnwrap(config["url"]) + "/v1/podcasts/" + (try XCTUnwrap(config["whitespace_id"])))
        let (sourceData,sourceResponse) = try await URLSession.shared.data(for:read)
        XCTAssertEqual((sourceResponse as? HTTPURLResponse)?.statusCode,200)
        let source = try JSONDecoder().decode(PodcastJob.self,from:sourceData)
        XCTAssertEqual(source.rawSegments?.count,6)
        XCTAssertEqual(source.segments.map(\.text),[" \nHello. \n\t","😀 next.\n"])
        XCTAssertTrue(source.segments.allSatisfy { !$0.text.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty })
    }
}
