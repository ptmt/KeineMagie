import Foundation
import Testing
import KeineMagieCore
@testable import Lifecycle

@MainActor final class FeedRefreshGate {
    var requests: [URLRequest] = []
    var hold = true
    var status = 200
    var release: CheckedContinuation<Void, Never>?
    let reads = PodcastReadGate()
    func send(_ request: URLRequest) async throws -> AuthResponse {
        requests.append(request)
        if request.url!.path == "/v1/podcasts/subscriptions/refresh" {
            #expect(request.httpMethod == "POST")
            if hold { await withCheckedContinuation { release = $0 } }
            return AuthResponse(data: Data(#"{"failed":0}"#.utf8), status: status)
        }
        return try await reads.send(request)
    }
    func model() async throws -> AppModel {
        let transport: AuthClient.Transport = { try await self.send($0) }
        let session = SessionController(serverURL: "https://synthetic.invalid", readToken: { "synthetic" }, saveToken: { _ in }, transport: transport)
        await session.restore()
        let endpoint = try ServerEndpoint("https://synthetic.invalid")
        return AppModel(session: session, client: APIClient(endpoint: endpoint, token: "synthetic", transport: transport), podcastClient: PodcastAPI(endpoint: endpoint, token: "synthetic", transport: transport))
    }
}
@Test @MainActor func km002ManualRefreshPOSTBeforeGETCoalescesAndRetainsRows() async throws {
    let gate = FeedRefreshGate(); let model = try await gate.model()
    await model.refreshPodcasts(); gate.requests = []
    let first = Task { await model.refreshPodcastFeeds() }
    while gate.release == nil { await Task.yield() }
    let second = Task { await model.refreshPodcastFeeds() }
    for _ in 0..<20 { await Task.yield() }
    #expect(gate.requests.count == 1)
    #expect(model.podcasts.subscriptions.count == 1)
    #expect(model.podcasts.feedRefreshing)
    gate.release?.resume(); gate.release = nil
    await first.value; await second.value
    #expect(gate.requests.map { $0.httpMethod! } == ["POST", "GET", "GET"])
    #expect(!model.podcasts.feedRefreshing)
    gate.hold = false; gate.status = 502
    await model.refreshPodcastFeeds()
    #expect(model.podcasts.subscriptions.count == 1)
    #expect(model.podcasts.feedRefreshMessage != nil)
}
@Test @MainActor func km002LateRefreshCannotCrossOwnerAndReadinessMakesNoFalse401() async throws {
    let gate = FeedRefreshGate(); let model = try await gate.model()
    await model.refreshPodcasts()
    let first = Task { await model.refreshPodcastFeeds() }
    while gate.release == nil { await Task.yield() }
    model.resetSessionContent()
    gate.release?.resume(); gate.release = nil; await first.value
    #expect(model.podcasts.subscriptions.isEmpty)
    #expect(!model.podcasts.feedRefreshing)
    #expect(gate.requests.filter { $0.httpMethod == "POST" }.count == 1)
}

@Test @MainActor func km002ServerPendingAndLastSuccessAreDecodedWithoutInventingDate() async throws {
    let known = try JSONDecoder().decode(PodcastSubscription.self, from: Data(#"{"id":"feed","url":"https://example.com/feed","title":"Saved","episodes":[],"refreshed_at":"2026-11-29T12:00:00.123456789Z","refresh_error":"unavailable","refreshing":true}"#.utf8))
    #expect(known.lastRefresh != nil)
    #expect(known.refreshError == "unavailable")
    #expect(known.refreshing)
    let old = try JSONDecoder().decode(PodcastSubscription.self, from: Data(#"{"id":"feed","url":"https://example.com/feed","title":"Saved","episodes":[]}"#.utf8))
    #expect(old.lastRefresh == nil)
    #expect(!old.refreshing)
}
