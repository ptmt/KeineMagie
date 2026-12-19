import Foundation
import Testing
@testable import KeineMagieCore

struct ImportSummaryTests {
    @Test func onlyFreshFinalOfferAllowsDuplicateQuotaConsent() throws {
        let token = String(repeating: "a", count: 64)
        let raw = #"{"job_state":"failed","state":"attention","error_code":"summary_outcome_unknown","final_reduction_token":"\#(token)"}"#
        func offer(_ json: String) throws -> FinalReductionOffer? {
            try FinalReductionOffer.decode(Data(json.utf8), id: "synthetic-job-000000001")
        }
        for (old, new) in [("failed", "completed"), ("attention", "pending"), ("summary_outcome_unknown", "summary_invalid_output"), ("final_reduction_token", "recovery_token"), (token, token.uppercased()), (token, "abc")] {
            #expect(try offer(raw.replacingOccurrences(of: old, with: new)) == nil)
        }
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.com"), token: "synthetic")
        let request = try api.confirmedFinalRequest(#require(try offer(raw)))
        #expect(request.httpMethod == "POST")
        #expect(request.url?.path == "/v1/learning/episodes/synthetic-job-000000001/summary")
        let body = try JSONSerialization.jsonObject(with: #require(request.httpBody)) as? NSDictionary
        #expect(body == ["final_reduction_token": token, "accept_additional_usage": true, "confirm_duplicate_quota": true] as NSDictionary)
    }

    @Test func finalCandidateDoesNotRequireTranslationOrAuthorizeOtherRetries() throws {
        let raw = #"{"id":"synthetic-job-000000001","url":"https://example.com/a.mp3","source_language":"de","target_language":"ru","state":"failed","error_code":"provider_outcome_uncertain","translation_pending":true,"progress":50,"segments":[{"start":0,"end":1,"text":"Quelle"}],"summary":{"state":"attention","error_code":"summary_outcome_unknown"}}"#
        let job = try JSONDecoder().decode(PodcastJob.self, from: Data(raw.utf8))
        #expect(job.finalReductionCandidate)
        #expect(!job.canRetry && !job.canDelete && !job.canCreateSummary)
        for (old, new) in [("failed", "queued"), ("provider_outcome_uncertain", "provider_rejected"),
                           ("true", "false"), ("attention", "pending"), ("summary_outcome_unknown", "summary_invalid_output")] {
            let changed = raw.replacingOccurrences(of: old, with: new)
            #expect(try !JSONDecoder().decode(PodcastJob.self, from: Data(changed.utf8)).finalReductionCandidate)
        }
    }

    @Test func stoppedSummaryEligibilityPreservesTranslationAndSummaryFences() throws {
        let raw = #"{"id":"synthetic-job-000000001","url":"https://example.com/a.mp3","source_language":"de","target_language":"ru","state":"failed","error_code":"provider_outcome_uncertain","translation_pending":true,"progress":100,"segments":[{"start":0,"end":1,"text":"Quelle","translation":"Source"}],"summary":{"state":"pending"}}"#
        let job = try JSONDecoder().decode(PodcastJob.self, from: Data(raw.utf8))
        #expect(job.canCreateSummary)
        #expect(!job.canRetry)
        #expect(!job.canDelete)
        for changed in [
            raw.replacingOccurrences(of: "\"state\":\"failed\"", with: "\"state\":\"queued\""),
            raw.replacingOccurrences(of: "\"translation\":\"Source\"", with: "\"translation\":null"),
            raw.replacingOccurrences(of: "\"state\":\"pending\"", with: "\"state\":\"attention\",\"error_code\":\"summary_outcome_unknown\""),
            raw.replacingOccurrences(of: "\"state\":\"pending\"", with: "\"state\":\"completed\""),
            raw.replacingOccurrences(of: "provider_outcome_uncertain", with: "other_failure")
        ] {
            #expect(try !JSONDecoder().decode(PodcastJob.self, from: Data(changed.utf8)).canCreateSummary)
        }
    }

    @Test func importedSummaryKeepsCitationsAndFailureState() throws {
        let data = Data(#"{"id":"synthetic-job-000000001","url":"https://example.com/a.mp3","source_language":"de","target_language":"ru","state":"completed","progress":100,"segments":[],"summary":{"state":"completed","result":{"narrative":[{"text":"Учимся (lernen).","citations":[{"segment_id":0,"quote":"lernen"}]}],"topics":[],"recommendations":[]}}}"#.utf8)
        let job = try JSONDecoder().decode(PodcastJob.self, from: data)
        #expect(job.summary?.result?.narrative.first?.citations.first?.quote == "lernen")
    }
    @Test func summaryCreationRequiresExplicitRequest() throws {
        let api = PodcastAPI(endpoint: try ServerEndpoint("https://example.com"), token: "synthetic")
        let get = try api.summaryRequest(id: "synthetic-job-000000001")
        #expect(get.httpMethod == "GET")
        let post = try api.summaryRequest(id: "synthetic-job-000000001", create: true)
        #expect(post.httpMethod == "POST")
        #expect(post.url?.path == "/v1/learning/episodes/synthetic-job-000000001/summary")
        #expect(post.httpBody == Data("{}".utf8))
        #expect(throws: APIError.self) { try api.summaryRequest(id: "../foreign", create: true) }
    }
}
