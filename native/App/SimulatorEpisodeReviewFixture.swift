#if targetEnvironment(simulator)
import Foundation
import KeineMagieCore

/// Explicit synthetic episode UI data. Never contacts a provider or production.
actor SimulatorEpisodeReviewFixture {
    private var summaryReads = 0
    private var summaryQueued = false
    private var summarySaved = false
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
        let final = mode == "episode-review-summary-final"
        let continuation = mode == "episode-review-summary-continuation"
        let recovery = mode == "episode-review-summary-recovery"
        let code = recovery ? "summary_invalid_output" : "summary_outcome_unknown"
        if final || continuation || recovery, path == "/v1/learning/episodes/synthetic-episode-review/summary" {
            let key = final ? "final_reduction_token" : recovery ? "recovery_token" : "continuation_token"
            if request.httpMethod == "GET" {
                summaryReads += 1
                return try response(["job_state": final ? "failed" : "completed", "state": "attention", "error_code": code,
                                     key: String(repeating: String(summaryReads), count: 64)])
            }
            var expected: [String: Any] = [key: String(repeating: "3", count: 64), "accept_additional_usage": true]
            if !recovery { expected["confirm_duplicate_quota"] = true }
            guard request.httpMethod == "POST", !summarySaved, !summaryQueued, summaryReads == 3,
                  let body = request.httpBody, let json = try JSONSerialization.jsonObject(with: body) as? NSDictionary,
                  json == expected as NSDictionary else { return try response([:], status: 409) }
            summaryQueued = true
            return try response(["job_state": "queued", "state": "pending"], status: 202)
        }
        if path == "/v1/podcasts" {
            guard request.httpMethod == "GET" else { return try response([:], status: 403) }
            if mode == "episode-review-refresh-error", canceled { return try response([:], status: 503) }
            if mode == "episode-review-owner-change", validations > 1 {
                return try response(["items": [], "worker_available": true])
            }
            let summaryMode = mode.hasPrefix("episode-review-summary-")
            let ready = mode == "episode-review-ready" || mode == "episode-review-canonical" || summaryMode
            let state = mode == "episode-review-summary-stopped" ? "failed" : mode == "episode-review-summary-running" ? "transcribing" : canceled ? "canceled" : (ready || mode == "episode-review-empty") ? "completed" : mode == "episode-review-error" ? "failed" : "downloading"
            let segments: [[String: Any]] = ready ? (0..<120).map { ["start": $0 * 10, "end": $0 * 10 + 8, "text": "Synthetic passage \($0)", "translation": "Синтетический перевод \($0)"] } : []
            var job: [String: Any] = ["id": "synthetic-episode-review", "title": "Montag ist frei", "url": "https://audio.example/synthetic.mp3", "source_language": "de", "target_language": "ru", "state": state, "progress": ready ? 100 : 5, "segments": segments]
            if mode == "episode-review-canonical" {
                let version = "cs1_" + String(repeating: "a", count: 64)
                let source = "Dr. Ada erklärt die genaue Bedeutung des vollständigen Satzes mit Emoji 😀 und Cafe\u{301}."
                let second = "Weiter geht es mit einem neuen Satz."
                let texts = [source, second]
                job["source_version"] = version
                job["segmentation_version"] = "canonical-v1"
                job["raw_segments"] = texts.enumerated().map { i, text in ["start": i * 2, "end": i * 2 + 2, "text": text] as [String: Any] }
                job["segments"] = texts.enumerated().map { i, text in ["canonical_id": "\(version).u\(i)", "start": i * 2, "end": i * 2 + 2, "text": text, "translation": i == 0 ? "Доктор Ада объясняет точное значение полного предложения с эмодзи 😀 и словом Café. Каждый исходный фрагмент сохраняет собственный перевод без перестановки значений." : "Далее следует новое предложение.", "provenance": [["raw_index": i, "from_utf16": 0, "to_utf16": text.utf16.count, "unit_from_utf16": 0, "unit_to_utf16": text.utf16.count]]] as [String: Any] }
                job["transcript_units"] = texts.indices.map { ["id": "\(version).u\($0)", "kind": "canonical-v1", "segment_ids": [$0]] as [String: Any] }
            }
            if summaryMode && mode != "episode-review-summary-empty" {
                var summary: [String: Any] = ["state": mode == "episode-review-summary-running" ? "pending" : "attention"]
                if mode == "episode-review-summary-attention" || continuation || recovery { summary["error_code"] = code }
                if final {
                    job["state"] = "failed"
                    job["error_code"] = "provider_outcome_uncertain"
                    job["translation_pending"] = true
                    job["segments"] = segments.map { $0.filter { $0.key != "translation" } }
                    summary["error_code"] = "summary_outcome_unknown"
                }
                if summaryQueued {
                    summaryQueued = false
                    summarySaved = true
                    job["state"] = "queued"
                    summary = ["state": "pending"]
                } else if mode == "episode-review-summary-ready" || summarySaved {
                    summary = ["state": "completed", "result": ["narrative": [["text": "Синтетическое краткое содержание (Synthetic passage 0).", "citations": [["segment_id": 0, "quote": "Synthetic passage 0", "start": 0, "end": 8]]]], "topics": [], "recommendations": []]]
                }
                if mode == "episode-review-summary-stopped" {
                    job["error_code"] = "provider_outcome_uncertain"
                    job["translation_pending"] = true
                    summary["state"] = "pending"
                }
                job["summary"] = summary
            }
            return try response(["items": [job], "worker_available": true])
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
