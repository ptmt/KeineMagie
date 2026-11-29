#if targetEnvironment(simulator)
import Foundation
import KeineMagieCore

/// Explicit synthetic episode UI data. Never contacts a provider or production.
actor SimulatorEpisodeReviewFixture {
    private var canceled = false
    private var validations = 0
    func send(_ request: URLRequest, mode: String) async throws -> AuthResponse? {
        let path = request.url?.path ?? ""
        func response(_ object: [String: Any], status: Int = 200) throws -> AuthResponse {
            AuthResponse(data: try JSONSerialization.data(withJSONObject: object), status: status)
        }
        if mode == "episode-review-owner-change", path == "/v1/auth/session" {
            validations += 1
            return try response(["user": ["id": validations == 1 ? "synthetic-episode-owner-A" : "synthetic-episode-owner-B"], "expires_at": "2099-12-01T12:00:00Z"])
        }
        if path == "/v1/podcasts/synthetic-episode-review/cancel" {
            guard request.httpMethod == "POST" else { return try response([:], status: 405) }
            if mode == "episode-review-cancel-error" { return try response([:], status: 503) }
            if mode == "episode-review-owner-change" {
                // A delivered reply outlives the departed owner's view task.
                await Task.detached { try? await Task.sleep(for: .seconds(8)) }.value
            }
            canceled = true
            return try response([:])
        }
        if path == "/v1/podcasts" {
            guard request.httpMethod == "GET" else { return try response([:], status: 403) }
            if mode == "episode-review-owner-change", validations > 1 {
                return try response(["items": [], "worker_available": true])
            }
            let ready = mode == "episode-review-ready"
            let state = canceled ? "canceled" : (ready || mode == "episode-review-empty") ? "completed" : mode == "episode-review-error" ? "failed" : "downloading"
            let segments: [[String: Any]] = ready ? (0..<120).map { ["start": $0 * 10, "end": $0 * 10 + 8, "text": "Synthetic passage \($0)", "translation": "Синтетический перевод \($0)"] } : []
            return try response(["items": [["id": "synthetic-episode-review", "title": "Montag ist frei", "url": "https://audio.example/synthetic.mp3", "source_language": "de", "target_language": "ru", "state": state, "progress": ready ? 100 : 5, "segments": segments]], "worker_available": true])
        }
        if path.hasPrefix("/v1/learning/episodes/synthetic-episode-review/") {
            guard request.httpMethod == "GET" else { return try response([:], status: 403) }
            if path.hasSuffix("/passage-groups") {
                return try response(["version": 1, "revision": 1, "job_id": "synthetic-episode-review", "groups": [], "favorite_segment_ids": []])
            }
            if path.hasSuffix("/analysis") {
                guard mode == "episode-review-ready" else { return try response([:], status: 409) }
                let citation: [String: Any] = ["segment_id": 75, "quote": "Synthetic passage 75", "start": 750, "end": 758]
                return try response(["state": "completed", "result": ["narrative": [["text": "Synthetic saved summary", "citations": [citation]]], "topics": [], "recommendations": [["term": "Alltag", "translation": "повседневность", "cefr": "B1", "reason": "Synthetic recommendation", "citation": citation]]]])
            }
            if path.hasSuffix("/vocabulary") {
                return try response(["items": mode == "episode-review-ready" ? [["id": "synthetic-word", "term": "Alltag", "translation": "повседневность", "segment_id": 75, "quote": "Synthetic passage 75", "favorite": true, "status": "learning"]] : []])
            }
        }
        if path == "/v1/podcasts/subscriptions" { return try response(["items": []]) }
        return nil
    }
}
#endif
