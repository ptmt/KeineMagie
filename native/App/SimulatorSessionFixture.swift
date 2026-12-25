#if targetEnvironment(simulator)
import Foundation
import Observation
import SwiftUI
import UIKit
import AVFAudio
import KeineMagieCore

/// Simulator-only filesystem latency, not a UI delay or frame guarantee.
final class SimulatorTranslationJournalProbe: @unchecked Sendable {
    let root = URL.applicationSupportDirectory.appendingPathComponent("UITestOutbox").appendingPathComponent(UUID().uuidString)
    private let lock = NSLock()
    private var entered = false
    private let fail: Bool
    init(fail: Bool) { self.fail = fail }
    func beforeSave(_ value: TranslationOutbox) {
        guard !value.items.isEmpty else { return }
        let first = lock.withLock { if entered { return false }; entered = true; return true }
        guard first else { return }
        // Deliberately blocks the actual storage executor while the UI remains free.
        print("TRANSLATE_STORE_BEGIN main=\(Thread.isMainThread) time=\(Date().timeIntervalSince1970)")
        Thread.sleep(forTimeInterval: 8)
        if fail { try? FileManager.default.removeItem(at: root); try? Data().write(to: root) }
        print("TRANSLATE_STORE_END time=\(Date().timeIntervalSince1970)")
    }
}

/// Test transport only. Device builds do not contain this fixture.
/// Opt-in synthetic acceptance counters; never included in device builds.
@MainActor @Observable final class SubscriptionAudit {
    static let shared = SubscriptionAudit()
    var prepares = 0
    var deletes = 0
    var unexpected = 0
    func record(_ request: URLRequest) {
        let path = request.url?.path ?? ""
        let method = request.httpMethod ?? "GET"
        if method == "POST", path == "/v1/podcasts" { prepares += 1 }
        else if method == "DELETE", path == "/v1/podcasts/subscriptions/synthetic-feed-000000001" { deletes += 1 }
        else if method != "GET", !(method == "POST" && path == "/v1/podcasts/subscriptions/synthetic-feed-000000001/refresh") { unexpected += 1 }
    }
    func value(owner: String?) -> String {
        let expected = ["synthetic-ui-fixture", "dictation-local-fixture"].contains(owner ?? "")
        return "owner=\(expected ? owner! : "unexpected");prepares=\(prepares);deletes=\(deletes);unexpected=\(unexpected)"
    }
}

/// A transparent, opt-in AX probe avoids toolbar adapters dropping audit values.
struct SubscriptionAuditOverlay: ViewModifier {
    @Environment(AppModel.self) private var model
    func body(content: Content) -> some View {
        content.overlay(alignment: .topLeading) {
            if ProcessInfo.processInfo.environment["KM_SUBSCRIPTION_TRACE"] == "1" {
                Text(verbatim: SubscriptionAudit.shared.value(owner: model.session.user?.id))
                    .font(.system(size: 1)).foregroundStyle(.clear)
                    .frame(width: 1, height: 1)
                    .accessibilityIdentifier("subscription-fixture-audit")
                    .allowsHitTesting(false)
            }
        }
    }
}

enum SubscriptionTrace {
    private static let lock = NSLock()
    private nonisolated(unsafe) static var count = 0
    static func event(_ event: String) {
        guard ProcessInfo.processInfo.environment["KM_SUBSCRIPTION_TRACE"] == "1" else { return }
        lock.withLock {
            guard count < 512 else { return }; count += 1
            let line = "\(ProcessInfo.processInfo.processIdentifier) \(Date().timeIntervalSince1970) \(event)\n"
            let url = URL.documentsDirectory.appendingPathComponent("subscription-trace.log")
            if !FileManager.default.fileExists(atPath: url.path) { FileManager.default.createFile(atPath: url.path, contents: nil) }
            if let file = try? FileHandle(forWritingTo: url) {
                defer { try? file.close() }
                guard let end = try? file.seekToEnd(), end < 1_048_576 else { return }
                try? file.write(contentsOf: Data(line.utf8))
            }
        }
    }
}

actor SimulatorSessionFixture {
    private let stableCoach = SimulatorCoachStableFixture()
    private var cameraTurns: [[String: Any]] = []
    private var cameraAnswer: [String: Any]?
    private var cameraRequests: Set<String> = []
    private let episodeReview = SimulatorEpisodeReviewFixture()
    private var coachAnswered = false
    private var coachAnswer = ""
    private var coachAttemptID = ""
    private var coachOutcome = "correct"
    private var coachPending = false
    private var coachCanceled = false
    private var coachClarified = false
    private var coachRevealed = false
    private var coachAnswerReveals = 0
    private var coachSeenVersion = ""
    private var coachArrivalSeenVersion = ""
    private var coachProgressShown = false
    private var coachEntryCount = 0
    private var coachNextID: String?
    private var coachActionJournal: [String] = []
    private var balancedSourceStarted = false
    private var balancedReplacementOwner = false
    private var validations = 0
    private var dictationHistoryReads = 0
    private var activeReaderStopAckDropped = false
    private var profileLevels: [String: String] = [:]
    private var subscriptionDeleted = false
    private var podcastRefreshed = false
    private var podcastRefreshPendingUntil: Date?
    private var overviewState = "transcribing"
    private var preparedJob: [String: Any]?
    private var prepareRequests = 0
    private var wireLibraryReads = 0
    private func wireJob(summary: Bool) -> [String: Any] {
        var job = Self.job(1)
        job["title"] = "Synthetic saved episode title"
        job["feed_id"] = "synthetic-feed-000000001"
        job["episode_id"] = "episode-one"
        if summary {
            job["segments"] = NSNull()
        } else {
            let segments: [[String: Any]] = (0..<2113).map { index in
                let text = index == 0 ? "Synthetic transcript" : "Synthetic segment \(index)"
                return ["start": Double(index), "end": Double(index + 1), "text": text, "translation": "Synthetic translation"]
            }
            job["segments"] = segments
        }
        return job
    }
    private let mode: String
    private func podcastFeed() -> [String: Any] {
        if mode.hasPrefix("subscription-detail") {
            let episodes: [[String: Any]] = mode.hasSuffix("empty") ? [] : [
                ["id": "episode-one", "title": "Das große Werkzeugwichteln", "url": "https://audio.example/episode.mp3", "published": "Tue, 08 Dec 2026 00:01:00 +0100"],
                ["id": "episode-older", "title": "Older Radio RTW episode", "url": "https://audio.example/older.mp3", "published": "2026-12-01"]]
            return ["id": "synthetic-feed-000000001", "url": "https://audio.example/feed.xml", "title": "Radio RTW", "refreshed_at": podcastRefreshed ? "2026-12-10T22:09:00Z" : "2026-12-10T21:07:00Z", "episodes": episodes]
        }
        var episodes: [[String: Any]] = [["id": "episode-one", "title": "Synthetic episode one", "url": "https://audio.example/episode.mp3", "published": "2026-11-10"]]
        if podcastRefreshed {
            episodes.insert(["id": "episode-new", "title": "Synthetic refreshed episode", "url": "https://audio.example/new.mp3", "published": "2026-11-29"], at: 0)
        }
        return ["id": "synthetic-feed-000000001", "url": "https://audio.example/feed.xml", "title": "Synthetic language podcast", "artwork_url": "https://audio.example/cover.png?v=5", "latest_episode_title": "Synthetic latest episode", "refreshed_at": podcastRefreshed ? "2026-11-29T12:00:00Z" : "2026-11-28T12:00:00Z", "refreshing": podcastRefreshPendingUntil != nil, "episodes": episodes]
    }
    private var historyItems: [[String: Any]] = (1...4).map { index in
        ["id": "synthetic-history-\(index)", "created_at": "2026-11-10T12:00:00Z", "text": "Synthetic history \(index)", "source_language": "de", "target_language": "ru", "translation": "Синтетический перевод \(index)", "favorite": false, "idioms": [], "patterns": [], "vocabulary": []]
    }
    init(mode: String) { self.mode = mode }
    static let copyTranslation = "  Übersetzung 👩🏽‍💻 Привет e\u{0301}\n\n" + String(repeating: "Zeile 日本語\t  {\"nested\":{\"literal\":\"\\n\",\"items\":[1,2]}}\n", count: 1200) + "  Ende\n "
    static let historyCopyTranslation = "  Привет 👩🏽‍💻 e\u{0301}\n日本語\t  \n "
    private static let record = #"{"id":"synthetic-account-A-record","created_at":"2026-11-09T12:00:00Z","text":"Synthetic account A history","source_language":"de","target_language":"ru","translation":"Synthetic stale account A result","idioms":[],"patterns":[],"vocabulary":[]}"#
    private var followupRecord: [String: Any]?
    private var followupAttempts = 0
    private var followupRequestID: String?
    func send(_ request: URLRequest) async throws -> AuthResponse {
        guard mode.hasPrefix("subscription-detail") else { return try await sendResponse(request) }
        await SubscriptionAudit.shared.record(request)
        let traceID = UUID().uuidString
        SubscriptionTrace.event("request id=\(traceID) mode=\(mode) method=\(request.httpMethod ?? "GET") path=\(request.url?.path ?? "")")
        do {
            let response = try await sendResponse(request)
            SubscriptionTrace.event("response id=\(traceID) status=\(response.status) cancelled=\(Task.isCancelled)")
            return response
        } catch {
            SubscriptionTrace.event("response id=\(traceID) error=\(error is CancellationError ? "cancelled" : "transport") cancelled=\(Task.isCancelled)")
            throw error
        }
    }
    private func sendResponse(_ request: URLRequest) async throws -> AuthResponse {
        // Explicit simulator-only loopback integration with actual Go source,
        // translation, dictation and episode handlers. Preserve query and owner.
        if mode == "coach-balanced-local", let path = request.url?.path,
           path.hasPrefix("/v1/"),
           let raw = ProcessInfo.processInfo.environment["KM_BALANCED_FIXTURE_URL"],
           let base = URL(string: raw), base.scheme == "http", base.host == "127.0.0.1", base.path.isEmpty {
            func response(_ object: [String: Any]) throws -> AuthResponse {
                AuthResponse(data: try JSONSerialization.data(withJSONObject: object), status: 200)
            }
            if path == "/v1/auth/logout" { return AuthResponse(data: Data(), status: 204) }
            if path == "/v1/auth/session", balancedSourceStarted,
               ProcessInfo.processInfo.environment["KM_BALANCED_LATE_SOURCE"] == "1" {
                balancedReplacementOwner = true
                return try response(["user": ["id": "synthetic-balanced-replacement"], "expires_at": "2099-12-01T12:00:00Z"])
            }
            if balancedReplacementOwner {
                if path == "/v1/learning/coach" { return try response(["turns": [], "observations": [], "actions": [], "model": "synthetic-only"]) }
                // The replacement owner has no saved datasets. Never replay A's data.
                return AuthResponse(data: Data(), status: 403)
            }
            var local = request
            local.url = URL(string: raw + path + (request.url?.query.map { "?" + $0 } ?? ""))
            let response = try await AuthClient.network(local)
            if path == "/v1/learning/coach", request.httpMethod == "GET",
               URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems?.contains(where: { $0.name == "source_turn_id" }) == true,
               ProcessInfo.processInfo.environment["KM_BALANCED_LATE_SOURCE"] == "1" {
                balancedSourceStarted = true
                // Deliver a real captured old-owner reply despite cancellation.
                await Task.detached { try? await Task.sleep(for: .seconds(15)) }.value
            }
            return response
        }
        // Reuse the existing local generated-WAV fixture only for explicit player acceptance.
        if mode == "subscription-detail-player", let path = request.url?.path,
           path == "/v1/auth/session" || path.hasPrefix("/v1/learning/dictations"),
           let token = ProcessInfo.processInfo.environment["KM_DICTATION_FIXTURE_TOKEN"] {
            var local = request
            local.url = URL(string: "http://127.0.0.1:8799" + path)
            local.setValue("Bearer " + token, forHTTPHeaderField: "Authorization")
            return try await AuthClient.network(local)
        }
        if mode.hasPrefix("subscription-detail"), let path = request.url?.path {
            if path == "/v1/podcasts", request.httpMethod == "POST" {
                prepareRequests += 1
                // A duplicate dispatch or implicit consent field fails the synthetic gate.
                let body = try JSONSerialization.jsonObject(with: request.httpBody ?? Data()) as? [String: Any] ?? [:]
                guard prepareRequests == 1, !body.keys.contains(where: { $0.contains("consent") || $0.contains("paid") }) else { return AuthResponse(data: Data(), status: 409) }
                try await Task.sleep(for: .seconds(6))
                if mode.hasSuffix("import-failure") { return AuthResponse(data: Data(), status: 503) }
                var job = Self.job(1)
                job["feed_id"] = "synthetic-feed-000000001"; job["episode_id"] = "episode-one"
                job["url"] = "https://audio.example/episode.mp3"; job["title"] = "Das große Werkzeugwichteln"
                preparedJob = job
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: job), status: 202)
            }
            if path == "/v1/podcasts", request.httpMethod == "GET" {
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": preparedJob.map { [$0] } ?? [], "worker_available": !mode.hasSuffix("unavailable")]), status: 200)
            }
            if path == "/v1/podcasts/subscriptions/synthetic-feed-000000001", request.httpMethod == "DELETE" {
                subscriptionDeleted = true
                return AuthResponse(data: Data(), status: 204)
            }
            if path.hasSuffix("/refresh"), request.httpMethod == "POST" {
                try await Task.sleep(for: .seconds(2))
                if mode.hasSuffix("refresh-failure") { return AuthResponse(data: Data(), status: 503) }
                podcastRefreshed = true
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: podcastFeed()), status: 200)
            }
        }
        if mode.hasPrefix("episode-review"), let response = try await episodeReview.send(request, mode: mode) { return response }
        if mode == "dictation-swipe", let path = request.url?.path,
           path.hasPrefix("/v1/learning/dictations") {
            var local = request
            local.url = URL(string: "http://127.0.0.1:18884" + path)
            return try await AuthClient.network(local)
        }
        if mode == "translation-deadline", request.url?.path == "/v1/translations", request.httpMethod == "POST" {
            let server = try SimulatorTranslationDeadlineServer()
            var local = request
            local.url = try await server.url()
            let response = try await AuthClient.network(local)
            withExtendedLifetime(server) {}
            return response
        }
        if mode == "translation-history-controls", request.url?.path == "/v1/translations", request.httpMethod == "GET" {
            let records: [[String: Any]] = (1...2).map { index in
                ["id": "history-control-\(index)", "created_at": "2026-11-16T12:00:00Z", "text": "Source \(index)", "translation": index == 1 ? Self.historyCopyTranslation : "Second exact translation", "source_language": "ru", "target_language": "de", "idioms": [], "patterns": [], "vocabulary": []]
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": records]), status: 200)
        }
        // Explicit synthetic-only loopback transport; no production account or provider.
        // Keep the real APIClient request path, body and expected-owner header intact.
        if mode == "profile-http", let path = request.url?.path,
           path == "/v1/auth/session" || path == "/v1/translation-profiles" {
            var local = request
            local.url = URL(string: "http://127.0.0.1:18880" + path)
            let configuration = URLSessionConfiguration.ephemeral
            configuration.urlCache = nil
            let session = URLSession(configuration: configuration)
            defer { session.invalidateAndCancel() }
            let (data, response) = try await session.data(for: local)
            let status = (response as? HTTPURLResponse)?.statusCode ?? 500
            // Seed only this explicitly named synthetic simulator namespace.
            if path == "/v1/auth/session", status == 200,
               ProcessInfo.processInfo.environment["KM_PROFILE_UI_SEED"] == "1",
               let namespace = ProcessInfo.processInfo.environment["KM_SIMULATOR_CACHE_NAMESPACE"], UUID(uuidString: namespace) != nil,
               !UserDefaults.standard.bool(forKey: "profile-ui-seeded:" + namespace),
               let object = try JSONSerialization.jsonObject(with: data) as? [String: Any],
               let user = object["user"] as? [String: Any], let owner = user["id"] as? String {
                let legacy = try TranslationShortcut(id: UUID(uuidString: "00000000-0000-0000-0000-000000000007")!, title: "Legacy native", instruction: "Literal legacy instruction e\u{0301}")
                try TranslationShortcutStore().save([legacy], server: "https://fixture.invalid", owner: owner)
                UserDefaults.standard.set(true, forKey: "profile-ui-seeded:" + namespace)
            }
            return AuthResponse(data: data, status: status)
        }
        if mode == "canonical-http", let path = request.url?.path,
           path == "/v1/auth/session" || path.hasPrefix("/v1/podcasts") || path.hasPrefix("/v1/learning") {
            var local = request
            local.url = URL(string: "http://127.0.0.1:18881" + path + (request.url?.query.map { "?" + $0 } ?? ""))
            let configuration = URLSessionConfiguration.ephemeral
            configuration.urlCache = nil
            let session = URLSession(configuration: configuration)
            defer { session.invalidateAndCancel() }
            let (data, response) = try await session.data(for: local)
            return AuthResponse(data: data, status: (response as? HTTPURLResponse)?.statusCode ?? 500)
        }
        if mode == "passage-http", let path = request.url?.path,
           path == "/v1/auth/session" || path.hasPrefix("/v1/podcasts") || path.contains("/passage") || path.contains("/transcript-units/") || path.hasSuffix("/studied") || path == "/v1/learning/activity" {
            var local = request
            local.url = URL(string: "http://127.0.0.1:18879" + path + (request.url?.query.map { "?" + $0 } ?? ""))
            let configuration = URLSessionConfiguration.ephemeral
            configuration.urlCache = nil
            let session = URLSession(configuration: configuration)
            defer { session.invalidateAndCancel() }
            let (data, response) = try await session.data(for: local)
            return AuthResponse(data: data, status: (response as? HTTPURLResponse)?.statusCode ?? 500)
        }
        if mode.hasPrefix("translation-followup") {
            if mode == "translation-followup-accessibility", followupRecord == nil {
                followupRecord = ["id": "followup-synthetic", "created_at": "2026-11-16T12:00:00Z", "text": "Фрагмент", "translation": "Fragment", "source_language": "ru", "target_language": "de", "idioms": [], "patterns": [], "vocabulary": []]
            }
            if request.url?.path == "/v1/translations", request.httpMethod == "POST" {
                let input = try JSONSerialization.jsonObject(with: request.httpBody!) as! [String: Any]
                let record: [String: Any] = ["id": "followup-synthetic", "created_at": "2026-11-16T12:00:00Z", "text": input["text"]!, "translation": "Fragment", "source_language": input["source_language"]!, "target_language": input["target_language"]!, "idioms": [], "patterns": [], "vocabulary": [], "followups": NSNull()]
                followupRecord = record
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: record), status: 201)
            }
            if request.url?.path == "/v1/translation-followups" {
                followupAttempts += 1
                let input = try JSONDecoder().decode(TranslationFollowupInput.self, from: request.httpBody!)
                if let previous = followupRequestID, previous != input.requestID { return AuthResponse(data: Data(), status: 409) }
                followupRequestID = input.requestID
                try await Task.sleep(for: .seconds(2))
                if mode == "translation-followup-retry", followupAttempts == 1 { return AuthResponse(data: Data(), status: 502) }
                guard var record = followupRecord else { throw APIError.invalidResponse }
                record["followups"] = [["request_id": input.requestID, "question": input.question, "answer": "Short explanation: this means an appointment.", "current_source": input.currentSource, "current_translation": input.currentTranslation, "revised_source_text": "У меня встреча.", "revised_text": "Ich habe einen Termin.", "created_at": "2026-11-16T12:01:00Z"]]
                if let selection = input.selection {
                    var turns = record["followups"] as! [[String: Any]]
                    turns[0]["selection"] = try JSONSerialization.jsonObject(with: JSONEncoder().encode(selection))
                    record["followups"] = turns
                }
                followupRecord = record
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: record), status: 201)
            }
            if request.url?.path == "/v1/translations", request.httpMethod == "GET", let record = followupRecord {
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": [record]]), status: 200)
            }
        }
        if mode.hasPrefix("translation-geometry"), request.url?.path == "/v1/provider" {
            try await Task.sleep(for: .seconds(12))
            if mode == "translation-geometry-error" { return AuthResponse(data: Data(), status: 503) }
        }
        if request.url?.path == "/v1/podcasts/subscriptions/refresh" {
            guard request.httpMethod == "POST" else { return AuthResponse(data: Data(), status: 405) }
            if mode == "podcast-refresh-coalesced" {
                podcastRefreshPendingUntil = Date().addingTimeInterval(12)
                return AuthResponse(data: Data(#"{"failed":0,"pending":1}"#.utf8), status: 200)
            }
            try await Task.sleep(for: .seconds(2))
            if mode == "podcast-refresh-failure" { return AuthResponse(data: Data(), status: 502) }
            podcastRefreshed = true
            return AuthResponse(data: Data(#"{"failed":0,"pending":0}"#.utf8), status: 200)
        }
        let rejectedBatch = mode == "podcast-overview-recovery-rejected"
        let invalidBatch = mode == "podcast-overview-recovery-invalid"
        let batchFixture = invalidBatch || rejectedBatch || mode == "podcast-overview-recovery-old"
        if batchFixture, request.httpMethod == "GET" {
            switch request.url?.path {
            case "/v1/learning/episodes/synthetic-overview-job-0/analysis":
                return AuthResponse(data: Data(#"{"state":"idle"}"#.utf8), status: 200)
            case "/v1/learning/episodes/synthetic-overview-job-0/passage-groups":
                return AuthResponse(data: Data(#"{"version":1,"revision":1,"job_id":"synthetic-overview-job-0","groups":[],"favorite_segment_ids":[]}"#.utf8), status: 200)
            default: break
            }
        }
        if batchFixture, request.url?.path == "/v1/podcasts/synthetic-overview-job-0/translation-recovery" {
            guard request.httpMethod == "POST", let body = request.httpBody,
                  let value = try JSONSerialization.jsonObject(with: body) as? NSDictionary,
                  value.isEqual(to: ["action": "retry_remaining", "token": "old", "confirm_duplicate_quota": true]),
                  overviewState == "transcribing" else { return AuthResponse(data: Data(), status: 409) }
            overviewState = "queued"
            try await Task.sleep(for: .seconds(4))
            return AuthResponse(data: Data("{}".utf8), status: 202)
        }
        if (mode == "podcast-overview-actions" || mode == "podcast-overview-recovery-failed"), let path = request.url?.path, path.hasPrefix("/v1/podcasts/synthetic-overview-job-0/") {
            guard request.httpMethod == "POST" else { return AuthResponse(data: Data(), status: 405) }
            if path.hasSuffix("/cancel") { overviewState = "canceled" }
            else if path.hasSuffix("/retry") { overviewState = "queued" }
            else { return AuthResponse(data: Data(), status: 404) }
            return AuthResponse(data: Data("{}".utf8), status: 200)
        }
        if mode.hasPrefix("podcast-overview"), let path = request.url?.path, path == "/v1/podcasts" || path == "/v1/podcasts/subscriptions" {
            guard request.httpMethod == "GET" else { return AuthResponse(data: Data(), status: 405) }
            let feedID = "synthetic-feed-000000001"
            let episodes: [[String: Any]] = (0..<4).map { index in
                ["id": "overview-\(index)", "title": ["Synthetic saved conversation", "Synthetic failed episode", "Synthetic unknown coverage", "Older fourth episode"][index], "url": "https://audio.example/overview-\(index).mp3", "published": "2026-11-\(16-index)T12:00:00Z", "artwork_url": "https://audio.example/synthetic-episode-\(index).png"]
            }
            if path.hasSuffix("subscriptions") {
                var feed = podcastFeed(); feed["episodes"] = episodes; feed["author"] = "Synthetic source author"
                let other: [String: Any] = ["id": "synthetic-feed-000000002", "url": "https://audio.example/other.xml", "title": "Second synthetic podcast", "episodes": [episodes[0]]]
                let empty: [String: Any] = ["id": "synthetic-feed-000000003", "url": "https://audio.example/empty.xml", "title": "Empty synthetic podcast", "episodes": []]
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": [feed, other, empty]]), status: 200)
            }
            wireLibraryReads += 1
            if mode == "podcast-overview-error", wireLibraryReads > 1 { return AuthResponse(data: Data(), status: 503) }
            let items: [[String: Any]] = (0..<3).map { index in
                var job: [String: Any] = ["id": "synthetic-overview-job-\(index)", "url": episodes[index]["url"]!, "feed_id": feedID, "episode_id": episodes[index]["id"]!, "title": episodes[index]["title"]!, "source_language": "de", "target_language": "ru", "state": ["completed", "failed", "canceled"][index], "progress": index == 0 ? 100 : 0, "segments": index == 0 ? [["start": 0, "end": 8, "text": "Synthetic saved passage at zero", "translation": "Сохранённый отрывок"], ["start": 8, "end": 16, "text": "Synthetic second passage"]] : []]
                if index == 0 { job["coverage"] = ["recognized_segments": 2, "translated_segments": 1, "favorite_passages": wireLibraryReads > 1 ? 2 : 1] }
                if index == 1 { job["coverage"] = ["recognized_segments": 0, "translated_segments": 0, "favorite_passages": 0] }
                if index == 0 && mode == "podcast-overview-studied" { job["coverage"] = ["recognized_segments": 2, "translated_segments": 2, "favorite_passages": 1, "studied_at": "2026-11-20T09:00:00Z"] }
                if index == 0 && mode == "podcast-overview-actions" { job["state"] = overviewState; job["progress"] = overviewState == "transcribing" ? 35 : 0 }
                if index == 0 && mode.hasPrefix("podcast-overview-recovery-") {
                    job["coverage"] = ["recognized_segments": 1848, "translated_segments": 1816, "favorite_passages": 0]
                    job["state"] = mode.hasSuffix("recovering") || overviewState == "queued" ? "queued" : "failed"
                    job["recovery_attempts"] = 3
                    job["error_code"] = "provider_invalid_output"
                    job["error"] = "personal translation returned invalid segment mapping; saved progress retained"
                    if batchFixture {
                        job["coverage"] = ["recognized_segments": 5, "translated_segments": 2]
                        var segments = job["segments"] as? [[String: Any]] ?? []
                        segments.append(["start": 16, "end": 24, "text": "Third passage"])
                        segments.append(["start": 24, "end": 32, "text": "Fourth passage", "translation": "Четвёртый отрывок"])
                        segments.append(["start": 32, "end": 40, "text": "Last passage"])
                        job["segments"] = segments
                        job["summary"] = ["state": "completed", "result": ["narrative": [["text": "Saved summary", "citations": []]], "topics": [], "recommendations": []]] as [String: Any]
                        job.removeValue(forKey: "error")
                        job["translation_pending"] = true
                        if overviewState != "queued" {
                            job["translation_recovery"] = ["token": "old", "continue_batches": 0, "historical_uncertainty": !rejectedBatch && !invalidBatch,
                                "blocked": [["batch_id": "one", "positions": [1, 2, 4], "cause": rejectedBatch ? "definite_rejection" : invalidBatch ? "provider_invalid_output" : "gateway"]]] as [String: Any]
                        }
                    }
                    if mode == "podcast-overview-recovery-old" {
                        job["coverage"] = ["recognized_segments": 1299, "translated_segments": 304]
                        var segments = [[String: Any]]()
                        for i in 0..<1299 {
                            var segment: [String: Any] = ["start": i, "end": i + 1, "text": i == 0 ? "Synthetic saved passage at zero" : "Passage \(i + 1)"]
                            if i < 304 { segment["translation"] = "Отрывок \(i + 1)" }
                            segments.append(segment)
                        }
                        job["segments"] = segments
                        if overviewState != "queued" {
                            let blocked: [[String: Any]] = stride(from: 304, to: 1299, by: 40).map { start in
                                ["batch_id": "part-\(start)", "positions": Array(start..<min(start + 40, 1299)), "cause": "gateway"]
                            }
                            job["translation_recovery"] = ["token": "old", "continue_batches": 0, "historical_uncertainty": true, "blocked": blocked] as [String: Any]
                        }
                    }
                    if mode.hasSuffix("recovering") { job["recovery_at"] = "2100-01-01T00:00:00Z"; job.removeValue(forKey: "error") }
                    if mode.hasSuffix("uncertain") { job["translation_pending"] = true; job["error_code"] = "provider_outcome_uncertain" }
                }
                return job
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": items, "worker_available": mode == "podcast-overview-actions" || mode.hasPrefix("podcast-overview-recovery-")]), status: 200)
        }
        if mode.hasPrefix("podcast-wire") {
            if request.url?.path == "/v1/podcasts" {
                guard request.httpMethod == "GET" else { return AuthResponse(data: Data(), status: 405) }
                wireLibraryReads += 1
                if mode == "podcast-wire-summary-only" {
                    return AuthResponse(data: Data(#"{"items":[],"worker_available":false}"#.utf8), status: 200)
                }
                if mode == "podcast-wire-partial", wireLibraryReads == 1 {
                    try await Task.sleep(for: .seconds(60))
                    return AuthResponse(data: Data(), status: 503)
                }
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": [wireJob(summary: false)], "worker_available": false]), status: 200)
            }
            if request.url?.path == "/v1/podcasts/subscriptions" {
                guard request.httpMethod == "GET" else { return AuthResponse(data: Data(), status: 405) }
                var feed = podcastFeed()
                feed["episodes"] = [["id": "episode-one", "title": "Synthetic saved episode title", "url": "https://audio.example/episode-1.mp3", "preparation": wireJob(summary: true)]]
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": [feed]]), status: 200)
            }
        }
        if mode.hasPrefix("translation-catalog-"), request.url?.path == "/v1/provider" {
            try await Task.sleep(for: .seconds(3))
            if mode == "translation-catalog-timeout" { throw URLError(.timedOut) }
            return AuthResponse(data: Data(#"{"connected":true,"status":"catalog_unavailable","message":"ChatGPT connection saved; model catalog unavailable. Check the connection again.","models":[],"selected_model":""}"#.utf8), status: 200)
        }
        if mode == "translation-catalog-failure", request.url?.path == "/v1/translations", request.httpMethod == "POST" { return AuthResponse(data: Data(), status: 424) }
        if mode == "translation-outbox-status", request.url?.path == "/v1/provider" {
            try await Task.sleep(for: .seconds(30)); throw URLError(.timedOut)
        }
        if mode == "translation-outbox-offline", request.url?.path == "/v1/translations", request.httpMethod == "POST" { throw URLError(.notConnectedToInternet) }
        if mode == "translation-outbox-lostack", request.url?.path == "/v1/translations", request.httpMethod == "POST" { throw URLError(.networkConnectionLost) }
        if mode == "translation-outbox-401", request.url?.path == "/v1/translations", request.httpMethod == "POST" { return AuthResponse(data: Data(), status: 401) }
        if mode == "translation-outbox-status", request.url?.path == "/v1/auth/session", validations > 0 { try await Task.sleep(for: .seconds(15)) }
        if mode == "dictation-reading", let path = request.url?.path, path.hasPrefix("/v1/learning/dictations") {
            func response(_ value: [String: Any]) throws -> AuthResponse {
                AuthResponse(data: try JSONSerialization.data(withJSONObject: value), status: 200)
            }
            if path.hasSuffix("/preview") {
                return try response(["text": "Heute fährt der letzte Zug um acht Uhr.",
                                     "translation": request.httpMethod == "POST" ? "Сегодня последний поезд отправляется в восемь часов." : "",
                                     "can_translate": true])
            }
            var item: [String: Any] = ["id":"station", "title":"Am Bahnhof", "language":"de", "created":"2026-12-24T11:00:00Z",
                "mode":"sentences", "step":0, "replays":0, "draft":"", "revision":1, "checked":false, "assisted":false,
                "plan":[], "ready":[], "playback_policy_version":2, "word_count":8, "lifecycle_stage":"added"]
            if path.hasSuffix("/station") {
                item["playback"] = ["revision":0, "cursor":0, "whole_starts":0, "final_used":false]
                item["plan"] = [["kind":"whole","asset":0], ["kind":"sentence","asset":1,"sentence":1,"fragment":1],
                                ["kind":"sentence_repeat","asset":1,"sentence":1,"fragment":1], ["kind":"final","asset":0]]
                return try response(item)
            }
            var other = item
            other["id"] = "market"; other["title"] = "Auf dem Wochenmarkt"; other["word_count"] = 87
            other["lifecycle_stage"] = "started"; other["audio_duration_seconds"] = 74.2
            return try response(["items":[item,other], "tts_available":true, "languages":["de"]])
        }
        if mode == "dictation-empty", request.url?.path == "/v1/learning/dictations", request.httpMethod == "GET" {
            return AuthResponse(data: Data(#"{"items":[],"tts_available":true,"languages":["de"]}"#.utf8), status: 200)
        }
        if mode == "dictation-refresh", request.url?.path == "/v1/learning/dictations", request.httpMethod == "GET" {
            dictationHistoryReads += 1
            let read = dictationHistoryReads
            if read > 1 { try await Task.sleep(for: .milliseconds(500)) }
            let record: [String: Any] = ["id": "synthetic-refreshed-dictation", "title": "Synthetic refreshed dictation · read \(read)", "language": "de", "created": "2026-11-17T12:00:00Z", "mode": "whole", "step": 0, "replays": 0, "draft": "", "revision": read, "checked": false, "assisted": false, "plan": [], "ready": []]
            let items: [[String: Any]] = read > 1 ? [record] : []
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": items, "tts_available": false, "languages": ["de"]]), status: 200)
        }
        if mode == "spoken-local", let path = request.url?.path,
           path == "/v1/auth/session" || path == "/v1/provider" || path.hasPrefix("/v1/learning/coach") || path == "/v1/learning/activity",
           let raw = ProcessInfo.processInfo.environment["KM_SPOKEN_FIXTURE_URL"], let base = URL(string: raw),
           base.scheme == "http", base.host == "127.0.0.1", base.path.isEmpty,
           let token = ProcessInfo.processInfo.environment["KM_SPOKEN_FIXTURE_TOKEN"] {
            var local = request
            local.url = URL(string: raw + path + (request.url?.query.map { "?" + $0 } ?? ""))
            local.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            return try await AuthClient.network(local)
        }
        if mode == "dictation-local", let path = request.url?.path,
           (path.hasPrefix("/v1/learning/dictations") || path == "/v1/auth/session" ||
            (ProcessInfo.processInfo.environment["KM_ACTIVE_READER_FIXTURE"] == "1" &&
             (path.hasPrefix("/v1/podcasts") || path.hasPrefix("/v1/learning")))),
           let token = ProcessInfo.processInfo.environment["KM_DICTATION_FIXTURE_TOKEN"] {
            var local = request
            local.url = URL(string: "http://localhost:8799" + path + (request.url?.query.map { "?" + $0 } ?? ""))
            local.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            let configuration = URLSessionConfiguration.ephemeral
            configuration.urlCache = nil
            let session = URLSession(configuration: configuration)
            defer { session.invalidateAndCancel() }
            let (data, response) = try await session.data(for: local)
            // Lose only the first real Stop acknowledgment in the combined synthetic fixture.
            // The real handler has already durably applied it; retry must retain its ID.
            if ProcessInfo.processInfo.environment["KM_ACTIVE_READER_FIXTURE"] == "1",
               !activeReaderStopAckDropped, request.httpMethod == "POST", path.hasSuffix("/playback"),
               let body = request.httpBody,
               let command = try? JSONDecoder().decode(DictationPlaybackRequest.self, from: body), command.action == "stop" {
                activeReaderStopAckDropped = true
                throw URLError(.networkConnectionLost)
            }
            // Hold a real admitted response to prove native Stop's late-result fence.
            if request.httpMethod == "POST", path.hasSuffix("/playback"),
               ProcessInfo.processInfo.environment["KM_DICTATION_ADMISSION_DELAY"] == "1",
               let body=request.httpBody,
               let command=try? JSONDecoder().decode(DictationPlaybackRequest.self,from:body), command.action == "start" {
                await Task.detached { try? await Task.sleep(for:.seconds(6)) }.value
            }
            // Explicit simulator-only delayed real-WAV delivery, never device code.
            if request.httpMethod == "GET", path.contains("/audio/"),
               let race = ProcessInfo.processInfo.environment["KM_DICTATION_AUDIO_RACE"] {
                if race == "interruption" {
                    await MainActor.run { NotificationCenter.default.post(name: AVAudioSession.interruptionNotification, object: nil, userInfo: [AVAudioSessionInterruptionTypeKey: AVAudioSession.InterruptionType.began.rawValue]) }
                }
                // Ignore task cancellation deliberately: exercise the consumer fence.
                await Task.detached { try? await Task.sleep(for: .seconds(6)) }.value
            }
            return AuthResponse(data: data, status: (response as? HTTPURLResponse)?.statusCode ?? 500)
        }
        if mode == "cache-offline" || mode == "cache-blackhole" {
            let configuration = URLSessionConfiguration.ephemeral
            configuration.protocolClasses = [OfflineFixtureProtocol.self]
            configuration.timeoutIntervalForRequest = 3
            configuration.timeoutIntervalForResource = 3
            let session = URLSession(configuration: configuration)
            defer { session.invalidateAndCancel() }
            var probe = request
            probe.timeoutInterval = 3
            probe.setValue(mode, forHTTPHeaderField: "X-Synthetic-Network")
            let _ = try await session.data(for: probe)
            throw URLError(.badServerResponse)
        }
        if mode == "cache-delayed-error", ["/v1/translations", "/v1/podcasts", "/v1/podcasts/subscriptions"].contains(request.url?.path ?? "") {
            try await Task.sleep(for: .seconds(10))
            return AuthResponse(data: Data(), status: 503)
        }
        if mode == "delayed-populated", ["/v1/translations", "/v1/podcasts", "/v1/podcasts/subscriptions"].contains(request.url?.path ?? "") {
            try await Task.sleep(for: .seconds(15))
        }
        if mode.hasPrefix("history-") || mode.hasPrefix("cache-"), let path = request.url?.path, path.hasPrefix("/v1/history/") {
            try await Task.sleep(for: .milliseconds(700))
            if mode == "history-failure" { return AuthResponse(data: Data(), status: 503) }
            let id = String(path.dropFirst("/v1/history/".count))
            guard let index = historyItems.firstIndex(where: { $0["id"] as? String == id }) else { return AuthResponse(data: Data(), status: 404) }
            if request.httpMethod == "DELETE" { historyItems.remove(at: index); return AuthResponse(data: Data(), status: 204) }
            let body = try JSONSerialization.jsonObject(with: request.httpBody ?? Data()) as? [String: Bool]
            historyItems[index]["favorite"] = body?["favorite"] ?? false
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: historyItems[index]), status: 200)
        }
        if request.url?.path == "/v1/learning/activity", ProcessInfo.processInfo.environment["KM_SIMULATOR_ACTIVITY_FIXTURE"] == "1" {
            // Explicit synthetic UI evidence only; no production activity implied.
            let query = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
            let start = query.first(where: { $0.name == "start" })?.value ?? ""
            let zone = query.first(where: { $0.name == "time_zone" })?.value ?? "UTC"
            let format = DateFormatter(); format.calendar = Calendar(identifier: .gregorian); format.locale = Locale(identifier: "en_US_POSIX"); format.timeZone = TimeZone(identifier: zone); format.dateFormat = "yyyy-MM-dd"
            var calendar = Calendar(identifier: .gregorian); calendar.timeZone = format.timeZone
            let base = format.date(from: start) ?? Date()
            let days = (0..<7).map { index -> [String:Any] in
                let day = calendar.date(byAdding: .day, value: index, to: base)!
                let increment = coachAnswered && calendar.isDateInToday(day) ? 1 : 0
                let total = [0,1,2,4,0,7,0][index] + increment
                let translated = index == 2 ? 1 : 0
                return ["date": format.string(from: day), "known_count": total, "coverage": "partial", "counts": ["coach":total-translated,"translator":translated,"dictation":0,"podcasts":0]]
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["version":1,"time_zone":zone,"days":days,"sources":["coach":"retained","dictation":"retained","translator":"retained","podcasts":"unsupported"],"undated":1]), status:200)
        }
        if request.url?.path == "/v1/learning/coach" {
            if mode == "coach-camera" {
                if request.httpMethod == "POST", let body = request.httpBody {
                    let input = try JSONDecoder().decode(CoachAction.self, from: body)
                    if input.action == "answer", input.turnID == "camera-exercise", input.image == nil {
                        cameraAnswer = ["id":input.requestID, "answer":input.text, "outcome":"correct", "original_outcome":"correct", "assisted":false, "excluded":false, "at":Date().ISO8601Format()]
                    }
                    if input.action == "message", let encoded = input.image, !cameraRequests.contains(input.requestID) {
                        guard let data = Data(base64Encoded: encoded), data.count <= 512 * 1024,
                              let image = UIImage(data: data), image.size.width <= 1024, image.size.height <= 1024 else { return AuthResponse(data: Data(), status: 400) }
                        cameraRequests.insert(input.requestID)
                        cameraTurns.append(["id": input.requestID, "text": input.text, "state": "completed", "at": Date().ISO8601Format(), "assisted": false, "language": "de", "kind": "clarification", "message": "Synthetic photo transport accepted. No real vision inference ran.", "image": ["data": encoded, "expires": Date().addingTimeInterval(86400).ISO8601Format()]])
                    }
                    if input.action == "delete_image", let index = cameraTurns.firstIndex(where: { $0["id"] as? String == input.turnID }) { cameraTurns[index]["image"] = nil }
                }
                var turns = cameraTurns
                if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_CAMERA_EXERCISE"] == "1" {
                    var exercise: [String: Any] = ["id":"camera-exercise", "text":"", "state":"completed", "at":Date().ISO8601Format(), "assisted":false, "language":"de", "kind":"cloze", "prompt":"Ich warte ___ den Bus."]
                    if let cameraAnswer { exercise["attempt"] = cameraAnswer; exercise["answer_reveals"] = 1; exercise["message"] = "Synthetic text answer accepted." }
                    turns.insert(exercise, at: 0)
                }
                let response = AuthResponse(data: try JSONSerialization.data(withJSONObject: ["turns": turns, "observations": [], "actions": [], "model": "synthetic-only"]), status: 200)
                if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_CAMERA_LATE_OWNER"] == "1",
                   request.httpMethod == "POST", let body = request.httpBody,
                   let action = try? JSONDecoder().decode(CoachAction.self, from: body), action.action == "message", action.image != nil {
                    // Deliver a captured old-owner reply even after task cancellation.
                    await Task.detached { try? await Task.sleep(for: .seconds(25)) }.value
                }
                return response
            }
            if mode == "coach-stable" { return try await stableCoach.send(request) }
            if !mode.hasPrefix("coach") { return AuthResponse(data: Data(#"{"turns":[],"observations":[],"model":"gpt-6.1-terra"}"#.utf8), status: 200) }
            if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_DESIGN_ENTRY"] == "1", request.httpMethod == "GET", coachEntryCount == 0 {
                return AuthResponse(data: Data(#"{"turns":[],"observations":[],"actions":[]}"#.utf8), status: 200)
            }
            if request.httpMethod == "POST", let data = request.httpBody {
                let action = try JSONDecoder().decode(CoachAction.self, from: data)
                if mode == "coach-recovery-lifecycle", action.action == "message" { throw URLError(.timedOut) }
                // Opt-in transport receipt: actual commands, excluding visibility acknowledgments.
                if mode == "coach-menu-probe", action.action != "seen" {
                    coachActionJournal.append("\(action.action)|\(action.text)|\(action.turnID)")
                }
                if action.action == "entry" {
                    if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_DESIGN_ENTRY"] == "1" { try await Task.sleep(for: .seconds(6)) }
                    coachEntryCount += 1
                }
                if action.action == "answer", ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_DESIGN_ERROR"] == "1" {
                    return AuthResponse(data: Data(), status: 503)
                }
                if action.action == "progress" { coachProgressShown = true }
                if mode == "coach-next", action.action == "more", action.text.isEmpty { coachNextID = "next" }
                if action.action == "answer" && mode == "coach-assessment" {
                    let delay = ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_CHECK_CAPTURE"] == "1" ? 6 : 2
                    try await Task.sleep(for: .seconds(delay))
                }
                if action.action == "answer" || action.action == "skip" {
                    coachAnswered = true; coachAnswer = action.text
                    coachAttemptID = action.requestID
                    coachOutcome = action.action == "skip" ? "skipped" : action.text == "auf" ? "correct" : action.text == "für" ? "wrong" : "ambiguous"
                }
                if action.action == "cancel" { coachPending = false; coachCanceled = true }
                if action.action == "reveal" { if action.text == "answer" { coachAnswerReveals += 1 } else { coachRevealed = true } }
                if action.action == "seen" { if action.turnID == "synthetic-clarification" { coachArrivalSeenVersion = action.text } else { coachSeenVersion = action.text } }
                if action.action == "message" { if action.text == "pending" { coachPending = true } else { coachClarified = true } }
            }
            var turn: [String: Any] = ["id": "synthetic-coach", "text": "Practice · synthetic fixture", "state": "completed", "at": ISO8601DateFormatter().string(from: Date()), "assisted": coachRevealed, "language": "de", "message": "Synthetic exercise, not live AI.", "kind": "cloze", "prompt": "Ich warte ___ den Bus.", "target": "verb_government", "source_id": "translation:synthetic"]
            turn["source_reveals"] = coachRevealed ? 1 : 0; turn["answer_reveals"] = coachAnswerReveals
            turn["message_version"] = "synthetic-coach:" + (coachAnswered ? coachAttemptID : "completed"); turn["seen_version"] = coachSeenVersion
            if coachAnswered { turn["attempt"] = ["id": coachAttemptID, "answer": coachAnswer, "outcome": coachOutcome, "original_outcome": coachOutcome, "assisted": coachRevealed, "at": ISO8601DateFormatter().string(from: Date()), "excluded": false] }
            if coachAnswered || coachRevealed { turn["quote"] = "Ich warte auf den Bus."; turn["explanation"] = "warten auf + Akkusativ" }
            if mode == "coach-assessment" {
                turn["prompt"] = "Ich war einmal ___ diesem Kurs dabei."
                if coachAnswered {
                    turn["attempt"] = ["id":coachAttemptID, "answer":coachAnswer, "outcome":"wrong", "original_outcome":"wrong", "assisted":coachRevealed, "at":ISO8601DateFormatter().string(from: Date()), "excluded":false, "assessment_state":"completed", "assessment":["verdict":"incorrect", "corrected_answer":"bei", "explanation":"Beim means bei dem; diesem already supplies the determiner. Use bei.", "uncertainty_reason":""]]
                    turn["explanation"] = "Beim means bei dem; diesem already supplies the determiner. Use bei."
                    turn["quote"] = "Ich war einmal bei diesem Kurs dabei."
                }
            }
            if mode == "coach-menu-probe" { turn["message"] = "Synthetic commands: " + coachActionJournal.joined(separator: ";") }
            if mode == "coach-entry-lifecycle" { turn["message"] = "Synthetic entry count: \(coachEntryCount)" }
            if mode == "coach-recovery-lifecycle" { turn["message"] = "Synthetic entry count: \(coachEntryCount); validations: \(validations)" }
            if coachPending || coachCanceled { turn["state"] = coachPending ? "pending" : "canceled"; turn.removeValue(forKey: "kind") }
            var turns = [turn]
            if coachClarified { turns.append(["id": "synthetic-clarification", "text": "Can you clarify this?", "state": "completed", "at": ISO8601DateFormatter().string(from: Date()), "assisted": false, "language": "de", "message": "Synthetic clarification, not live AI.", "kind": "clarification", "prompt": "", "target": "verb_government", "source_id": "translation:synthetic", "quote": "Ich warte auf den Bus.", "explanation": "warten auf + Akkusativ"]) }
            if mode == "coach-scroll" {
                turns = (0..<24).map { index in
                    ["id": "synthetic-row-\(index)", "text": "", "state": "completed", "at": "now", "assisted": false, "language": "de", "kind": "clarification", "message": "Synthetic saved message \(index).\n" + String(repeating: "Saved practice context. ", count: 6), "message_version": "row-\(index)", "seen_version": index == 23 ? coachSeenVersion : "row-\(index)"] as [String: Any]
                }
            }
            if mode == "coach-history" {
                let now = ISO8601DateFormatter().string(from: Date())
                var archived = turn; archived["id"] = "history-archived"; archived["at"] = "2020-01-01T00:00:00Z"; archived["prompt"] = "Archived synthetic exercise"
                let archiveCount = Int(ProcessInfo.processInfo.environment["KM_COACH_ARCHIVE_COUNT"] ?? "1") ?? 1
                let archivedRows = (0..<archiveCount).map { index in var row = archived; row["id"] = "history-archived-\(index)"; row["prompt"] = "Archived synthetic exercise \(index)"; return row }
                turns = archivedRows + (0..<18).map { index in
                    ["id":"history-row-\(index)", "text":"", "state":"completed", "at":now, "assisted":false, "language":"de", "kind":"clarification", "message":"Synthetic saved conversation \(index). " + String(repeating: "Saved practice context. ", count: 10)] as [String:Any]
                }
                for (id, outcome) in [("history-correct", "correct"), ("history-wrong", "wrong")] {
                    var completed = turn; completed["id"] = id; completed["at"] = now; completed["text"] = ""; completed["answer_reveals"] = 1
                    completed["attempt"] = ["id":"a-"+id, "answer":"literal answer", "outcome":outcome, "original_outcome":outcome, "assisted":false, "at":now, "excluded":false]
                    completed["explanation"] = "Synthetic explanation remains readable."
                    turns.append(completed)
                }
                var waiting = turn; waiting["id"] = "history-waiting"; waiting["at"] = now; waiting["text"] = ""; turns.append(waiting)
                if coachClarified { turns.append(["id":"history-arrival", "text":"Question", "state":"completed", "at":now, "assisted":false, "language":"de", "kind":"clarification", "message":"Synthetic arrival at the actual bottom."]) }
            }
            if mode == "coach-arrival", turns.count > 1 {
                turns[1]["text"] = ""
                turns[1]["message_version"] = "synthetic-clarification:completed"
                turns[1]["seen_version"] = coachArrivalSeenVersion
            }
            if coachProgressShown { turns.append(["id":"synthetic-progress", "text":"My progress", "state":"completed", "at":"now", "assisted":false, "language":"", "kind":"clarification", "message":"Synthetic progress: 4 translations; 2 Coach answers, 1 correct. Repeat preposition case. 3 vocabulary entries; 2 saved podcast passages. Dictation unavailable. Activity is not mastery."]) }
            var quick: [[String: String]] = coachAnswered ? [["action":"explain", "turn_id":"synthetic-coach"], ["action":"more", "turn_id":""], ["action":"progress", "turn_id":""]] : [["action":"reveal", "turn_id":"synthetic-coach"], ["action":"progress", "turn_id":""]]
            if let coachNextID {
                turns.append(["id":coachNextID, "state":"completed", "text":"", "language":"de", "assisted":false,
                              "kind":"cloze", "prompt":"Wir fahren ___ dem Zug."])
                quick = [["action":"progress", "turn_id":""]]
            }
            if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_ALL_ACTIONS"] == "1" {
                quick = ["reveal", "progress", "explain", "more", "practice"].map { ["action": $0, "turn_id": "synthetic-coach"] }
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["actions":quick,"turns": turns, "observations": [], "model": "gpt-6.1-terra"]), status: 200)
        }
        if let path = request.url?.path, path.hasPrefix("/v1/learning/") {
            guard request.httpMethod == "GET" || (path.hasPrefix("/v1/learning/profiles/") && request.httpMethod == "PUT") else { return AuthResponse(data: Data(), status: 405) }
            let citation: [String: Any] = ["segment_id": 2012, "quote": "Synthetic segment 2012", "start": 20120, "end": 20128]
            let response: [String: Any]
            if path.hasSuffix("/analysis") {
                response = ["state": "completed", "result": ["narrative": [["text": "Synthetic saved summary", "citations": [citation]]], "topics": [["title": "Synthetic topic", "key_points": [["text": "Synthetic topic detail", "citations": [citation]]]]], "recommendations": [["term": "Alltag", "translation": "повседневность", "cefr": "B1", "reason": "Synthetic recommendation", "citation": citation]]]]
            } else if path.hasSuffix("/vocabulary") {
                response = ["items": [["id": "synthetic-word", "term": "Alltag", "translation": "повседневность", "segment_id": 2012, "quote": "Synthetic segment 2012", "favorite": true, "status": "learning"]]]
            } else {
                let language = request.url?.lastPathComponent ?? "de"
                if request.httpMethod == "PUT", let data = request.httpBody, let body = try JSONSerialization.jsonObject(with: data) as? [String: String], let level = body["cefr"] { profileLevels[language] = level }
                response = ["language": language, "cefr": profileLevels[language] ?? "B1", "self_assessments": [["cefr": profileLevels[language] ?? "B1", "assessed_at": "2026-11-12T12:00:00Z"]]]
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: response), status: 200)
        }
        switch request.url?.path {
        case "/v1/auth/session":
            if mode == "subscription-detail-empty", ProcessInfo.processInfo.environment["KM_SUBSCRIPTION_AUTH_DELAY"] == "1" {
                SubscriptionTrace.event("auth-delay-start")
                try await Task.sleep(for: .milliseconds(300))
                SubscriptionTrace.event("auth-delay-end")
            }
            validations += 1
            if validations > 1 {
                if mode == "coach-menu-offline" { throw URLError(.notConnectedToInternet) }
                try await Task.sleep(for: .seconds(2))
                if mode == "coach-recovery-lifecycle", validations == 2 { throw URLError(.timedOut) }
                if mode == "revoked" { return AuthResponse(data: Data(), status: 401) }
            }
            if mode == "coach-camera", validations > 1,
               ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_CAMERA_LATE_OWNER"] == "1" {
                cameraTurns = []; cameraAnswer = nil
                return AuthResponse(data: Data(#"{"user":{"id":"synthetic-camera-replacement"},"expires_at":"2099-12-01T12:00:00Z"}"#.utf8), status: 200)
            }
            let user = mode == "account-change" && validations > 1 ? "synthetic-account-B" : (mode == "translation-controls" ? "synthetic-quiet-controls" : "synthetic-ui-fixture")
            return AuthResponse(data: Data("{\"user\":{\"id\":\"\(user)\"},\"expires_at\":\"2099-12-01T12:00:00Z\"}".utf8), status: 200)
        case "/v1/translations":
            if mode == "coach" { return AuthResponse(data: Data(#"{"items":[{"id":"synthetic","created_at":"2026-11-13T00:00:00Z","text":"Synthetic original source","translation":"Synthetic original translation","source_language":"ru","target_language":"de","idioms":[],"patterns":[],"vocabulary":[]}]}"#.utf8), status: 200) }
            if mode.hasPrefix("translation-"), request.httpMethod == "POST" {
                if mode == "translation-pending" {
                    let delay = ProcessInfo.processInfo.environment["KM_SIMULATOR_PENDING_GEOMETRY"] == "1" ? 20 : 8
                    try await Task.sleep(for: .seconds(delay))
                }
                let translation = mode == "translation-controls" ? "Einschränkungen der Anforderungen: Bitte prüfen Sie alle Bedingungen und bewahren Sie die genaue Bedeutung des Ausgangstextes.\n\nZusätzliche Zeile zur Prüfung des Eingabefelds. (Synthetic fixture)" : Self.copyTranslation
                let item: [String: Any] = ["id": "synthetic-copy", "created_at": "2026-11-11T12:00:00Z", "text": "SOURCE NOT OUTPUT", "source_language": "ru", "target_language": "de", "translation": translation, "idioms": [], "patterns": [], "vocabulary": []]
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: item), status: 200)
            }
            if mode.hasPrefix("history-") || mode.hasPrefix("cache-") {
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": historyItems]), status: 200)
            }
            if mode == "account-change" && request.httpMethod == "POST" {
                // Ignore cancellation like a response already in flight at the boundary.
                try? await Task.sleep(for: .seconds(7))
                return AuthResponse(data: Data(Self.record.utf8), status: 200)
            }
            let items = mode == "account-change" && validations == 1 ? Self.record : ""
            return AuthResponse(data: Data("{\"items\":[\(items)]}".utf8), status: 200)
        case "/v1/provider":
            if mode.hasPrefix("translation-") {
                return AuthResponse(data: Data(#"{"connected":true,"status":"connected","message":"Synthetic only","selected_model":"synthetic-only"}"#.utf8), status: 200)
            }
            let connected = mode == "account-change" && validations == 1
            return AuthResponse(data: Data("{\"connected\":\(connected),\"status\":\"\(connected ? "connected" : "disconnected")\",\"message\":\"Synthetic simulator fixture — no Apple or ChatGPT login\"}".utf8), status: 200)
        case "/v1/podcasts":
            if request.httpMethod == "POST" {
                if mode == "podcast-prepare" {
                    prepareRequests += 1
                    guard prepareRequests == 1 else { return AuthResponse(data: Data(), status: 409) }
                    try await Task.sleep(for: .seconds(6))
                    guard prepareRequests == 1 else { return AuthResponse(data: Data(), status: 409) }
                    var job = Self.job(2)
                    job["feed_id"] = "synthetic-feed-000000001"; job["episode_id"] = "episode-one"
                    job["source_url"] = "https://audio.example/episode.mp3"
                    preparedJob = job
                    return AuthResponse(data: try JSONSerialization.data(withJSONObject: job), status: 202)
                }
                if mode == "podcast-failure" { return AuthResponse(data: Data(), status: 503) }
                try? await Task.sleep(for: .seconds(mode == "account-change" ? 7 : 1))
                return AuthResponse(data: try JSONSerialization.data(withJSONObject: Self.job(1)), status: 200)
            }
            let populated = ["podcast-populated", "podcast-timeline", "delayed-populated", "cache-populated"].contains(mode)
            var items = populated ? (1...18).map { Self.job($0) } : preparedJob.map { [$0] } ?? []
            if mode == "podcast-timeline", !items.isEmpty {
                items[0]["segments"] = (0..<2113).map { ["start": $0 * 10, "end": $0 * 10 + 8, "text": "Synthetic segment \($0)", "translation": "Перевод \($0)"] as [String: Any] }
            }
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": items, "worker_available": true]), status: 200)
        case "/v1/podcasts/subscriptions":
            if let until = podcastRefreshPendingUntil, until <= Date() {
                podcastRefreshPendingUntil = nil
                podcastRefreshed = true
            }
            let feed = podcastFeed()
            if request.httpMethod == "POST" { return AuthResponse(data: try JSONSerialization.data(withJSONObject: feed), status: 200) }
            let items = subscriptionDeleted ? [] : ["podcast-populated", "podcast-refresh-coalesced", "podcast-refresh-failure", "delayed-populated", "podcast-prepare", "cache-populated"].contains(mode) || mode.hasPrefix("subscription-detail") ? [feed] : []
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: ["items": items]), status: 200)
        case "/v1/podcasts/subscriptions/synthetic-feed-000000001/refresh":
            try await Task.sleep(for: .milliseconds(700))
            if mode == "podcast-refresh-failure" { return AuthResponse(data: Data(), status: 503) }
            podcastRefreshed = true
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: podcastFeed()), status: 200)
        case "/v1/podcasts/subscriptions/synthetic-feed-000000001/artwork":
            let episode = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "episode" })?.value
            if episode == "overview-1" { return AuthResponse(data: Data(), status: 404) }
            let image = await MainActor.run {
                UIGraphicsImageRenderer(size: CGSize(width: 52, height: 52)).pngData { context in
                    (episode == nil ? UIColor.systemIndigo : UIColor.systemBrown).setFill(); context.fill(CGRect(x: 0, y: 0, width: 52, height: 52))
                    ((episode == nil ? "FEED" : "TEST") as NSString).draw(at: CGPoint(x: 7, y: 18), withAttributes: [.foregroundColor: UIColor.white, .font: UIFont.boldSystemFont(ofSize: 15)])
                }
            }
            return AuthResponse(data: image, status: 200)
        default: throw URLError(.unsupportedURL)
        }
    }
    private static func job(_ index: Int) -> [String: Any] {
        ["id": "synthetic-job-0000000\(index)", "url": "https://audio.example/episode-\(index).mp3", "source_language": "de", "target_language": "ru", "state": index == 2 ? "transcribing" : "completed", "progress": index == 2 ? 45 : 100, "segments": [["start": 0, "end": 12, "text": "Synthetic transcript", "translation": "Синтетический перевод"]]]
    }
}

/// Real URLSession failure/blackhole, confined to simulator synthetic requests.
private final class OfflineFixtureProtocol: URLProtocol, @unchecked Sendable {
    override class func canInit(with request: URLRequest) -> Bool { request.value(forHTTPHeaderField: "X-Synthetic-Network") != nil }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        if request.value(forHTTPHeaderField: "X-Synthetic-Network") == "cache-offline" {
            client?.urlProtocol(self, didFailWithError: URLError(.notConnectedToInternet))
        }
        // Blackhole intentionally sends nothing; URLSession's resource deadline expires.
    }
    override func stopLoading() {}
}

enum SimulatorIdentityStore {
    static func read(_ root: URL) throws -> SavedNativeIdentity? {
        let file = root.appendingPathComponent("synthetic-identity.json")
        guard FileManager.default.fileExists(atPath: file.path) else { return nil }
        return try JSONDecoder().decode(SavedNativeIdentity.self, from: Data(contentsOf: file))
    }
    static func save(_ identity: SavedNativeIdentity?, root: URL) throws {
        let file = root.appendingPathComponent("synthetic-identity.json")
        if let identity {
            try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            try JSONEncoder().encode(identity).write(to: file, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } else if FileManager.default.fileExists(atPath: file.path) { try FileManager.default.removeItem(at: file) }
    }
}
#endif
