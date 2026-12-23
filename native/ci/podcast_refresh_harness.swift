import Foundation
import Testing
import KeineMagieCore
@testable import Lifecycle

// Opt-in loopback Go fixture: real authenticated library and summary handlers.
@Test @MainActor func finalReductionHTTP() async throws {
    guard let base = ProcessInfo.processInfo.environment["KM_FINAL_LOOPBACK"],
          base.hasPrefix("http://127.0.0.1:"), let port = UInt16(base.dropFirst("http://127.0.0.1:".count)) else { return }
    let gate = FeedRefreshGate()
    let auth: AuthClient.Transport = { try await gate.send($0) }
    let session = SessionController(serverURL: "https://synthetic.invalid", readToken: { "synthetic" }, saveToken: { _ in }, transport: auth)
    await session.restore()
    let endpoint = try ServerEndpoint("http://127.0.0.1:\(port)", allowLocalHTTP: true)
    let api = PodcastAPI(endpoint: endpoint, token: "synthetic")
    let model = AppModel(session: session, client: APIClient(endpoint: endpoint, token: "synthetic", transport: auth), podcastClient: api)
    await model.refreshPodcasts()
    let job = try #require(model.podcasts.jobs.first)
    #expect(job.finalReductionCandidate && !job.canRetry && !job.canCreateSummary)
    let stale = try #require(try await model.summaryConsent(job))
    model.resetSessionContent()
    await model.refreshPodcasts()
    await model.confirmSummary(stale) // same job ID after content reset cannot reuse the old consent
    _ = try #require(try await model.summaryConsent(job)) // canceled
    let consent = try #require(try await model.summaryConsent(job))
    await model.confirmSummary(consent)
    await model.confirmSummary(consent)
    let saved = try #require(model.podcasts.jobs.first)
    #expect(saved.state == "failed" && saved.translationPending == true)
    #expect(saved.summary?.state == "completed" && saved.summary?.result?.narrative.isEmpty == false)
    #expect(saved.segments.map(\.text) == job.segments.map(\.text))
    #expect(saved.segments.map(\.translation) == job.segments.map(\.translation))
    #expect(try await model.summaryConsent(job) == nil)
}

@Test @MainActor func podcastSummaryConsentIsSingleUseEvenAfterRefusalOrLostReply() async throws {
    for code in ["summary_outcome_unknown", "summary_invalid_output"] {
        let gate = FeedRefreshGate()
        gate.summaryCode = code
        let model = try await gate.model()
        await model.refreshPodcasts()
        let job = try #require(model.podcasts.jobs.first)
        _ = try #require(try await model.summaryConsent(job)) // discover
        _ = try #require(try await model.summaryConsent(job)) // cancel
        #expect(gate.summaryPosts == 0)
        gate.summaryCode = code == "summary_outcome_unknown" ? "summary_invalid_output" : "summary_outcome_unknown"
        #expect(try await model.summaryConsent(job) == nil) // mismatched offer
        gate.summaryCode = code
        for status in [409, 0] {
            gate.status = status
            let consent = try #require(try await model.summaryConsent(job))
            let posts = gate.summaryPosts, reads = gate.libraryReads
            await model.confirmSummary(consent)
            await model.confirmSummary(consent)
            #expect(gate.summaryPosts == posts + 1)
            #expect(gate.libraryReads == reads + 1)
        }
    }
}

@MainActor final class FeedRefreshGate {
    var requests: [URLRequest] = []
    var hold = true
    var status = 200
    var summaryCode: String?
    var summaryPosts = 0
    var summaryReads = 0
    var libraryReads = 0
    var recovery = false
    var recoveryCause = "gateway"
    var release: CheckedContinuation<Void, Never>?
    let reads = PodcastReadGate()
    func send(_ request: URLRequest) async throws -> AuthResponse {
        requests.append(request)
        if let summaryCode, request.url!.path == "/v1/podcasts" {
            libraryReads += 1
            let json = #"{"items":[{"id":"synthetic-job-000000001","url":"https://audio.example/raw.mp3","source_language":"de","target_language":"ru","state":"completed","progress":100,"summary":{"state":"attention","error_code":"\#(summaryCode)"},"segments":[{"text":"a","translation":"b","start":0,"end":1}]}],"worker_available":true}"#
            return AuthResponse(data: Data(json.utf8), status: 200)
        }
        if let summaryCode, request.url!.path.hasSuffix("/summary") {
            let key = summaryCode == "summary_outcome_unknown" ? "continuation_token" : "recovery_token"
            if request.httpMethod == "GET" {
                summaryReads += 1
                #expect(request.value(forHTTPHeaderField: "Authorization") == "Bearer synthetic")
                #expect(request.cachePolicy == .reloadIgnoringLocalCacheData)
                let token = String(repeating: String(summaryReads), count: 64)
                let json = #"{"job_state":"completed","state":"attention","error_code":"\#(summaryCode)","\#(key)":"\#(token)"}"#
                return AuthResponse(data: Data(json.utf8), status: 200)
            }
            summaryPosts += 1
            let body = try JSONSerialization.jsonObject(with: #require(request.httpBody)) as? NSDictionary
            #expect(body?[key] as? String == String(repeating: String(summaryReads), count: 64))
            if status == 0 { throw URLError(.networkConnectionLost) }
            return AuthResponse(data: Data(), status: status)
        }
        if recovery, request.url!.path == "/v1/podcasts" {
            let json = #"{"items":[{"id":"synthetic-job-000000001","url":"https://audio.example/raw.mp3","source_language":"de","target_language":"ru","state":"failed","progress":50,"translation_pending":true,"translation_recovery":{"token":"a","blocked":[{"batch_id":"b","positions":[0],"cause":"\#(recoveryCause)"}],"continue_batches":\#(recoveryCause == "gateway" ? 1 : 0),"historical_uncertainty":\#(recoveryCause == "historical_uncertainty")},"segments":[{"text":"a","start":0,"end":1}]}],"worker_available":true}"#
            let body = status == 200 ? json.replacingOccurrences(of: #"[{"batch_id":"b","positions":[0],"cause":"gateway"}]"#, with: "[]") : json
            return AuthResponse(data: Data(body.utf8), status: reads.libraryStatus)
        }
        if recovery, request.url!.path.hasSuffix("/translation-recovery") {
            await withCheckedContinuation { release = $0 }
            if status == 0 { throw URLError(.networkConnectionLost) }
            return AuthResponse(data: Data(), status: status)
        }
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
@Test @MainActor func scopedRecoveryCoalescesAndOnlyReadsAfterUncertainty() async throws {
    for status in [409, 0, 401, 202, 200] {
        let gate = FeedRefreshGate(); gate.recovery = true; gate.status = status
        if status == 409 { gate.recoveryCause = "provider_invalid_output" }
        if status == 0 { gate.recoveryCause = "historical_uncertainty" }
        let model = try await gate.model()
        await model.refreshPodcasts()
        #expect(!gate.requests.contains { $0.httpMethod == "POST" })
        let job = try #require(model.podcasts.jobs.first)
        let offer = try #require(job.translationRecovery)
        #expect(offer.blocked.isEmpty == (status == 200))
        gate.requests = []
        let generation = model.session.generation
        let stale = try JSONDecoder().decode(PodcastTranslationRecovery.self, from: Data(#"{"token":"stale","blocked":[],"continue_batches":1}"#.utf8))
        #expect(model.confirmTranslation(job.id, offer: stale, generation: generation) == nil)
        #expect(model.confirmTranslation(job.id, offer: offer, generation: generation + 1) == nil)
        #expect(gate.requests.isEmpty)
        let first = try #require(model.confirmTranslation(job.id, offer: offer, generation: generation))
        #expect(model.confirmTranslation(job.id, offer: offer, generation: generation) == nil)
        for _ in 0..<1000 where gate.release == nil { await Task.yield() }
        let release = try #require(gate.release)
        #expect(gate.requests.count == 1)
        let body = try JSONSerialization.jsonObject(with: #require(gate.requests.first?.httpBody)) as? NSDictionary
        if status == 200 {
            #expect(body == ["action": "continue", "token": "a"] as NSDictionary)
        } else {
            #expect(body == ["action": "retry_remaining", "token": "a", "confirm_duplicate_quota": true] as NSDictionary)
        }
        if status == 202 { model.resetSessionContent() }
        if status == 0 { gate.reads.libraryStatus = 503 }
        release.resume(); await first.value
        if status == 202 || status == 401 {
            #expect(model.podcasts.jobs.isEmpty)
            #expect(gate.requests.count == 1)
        } else {
            #expect(gate.requests.map { $0.httpMethod! } == ["POST", "GET", "GET"])
            #expect(model.podcasts.jobs.first?.segments.count == 1)
            if status == 0 { #expect(model.confirmTranslation(job.id, offer: offer, generation: generation) == nil) }
        }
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
