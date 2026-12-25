import Foundation

public struct PodcastShareURL: Sendable {
    public let url: URL
    public init(_ value: String) throws {
        guard value.utf8.count <= 2048, !value.contains(where: { $0.isWhitespace || $0.isNewline }),
              let parts = URLComponents(string: value), ["http", "https"].contains(parts.scheme),
              let host = parts.host, !host.isEmpty, parts.user == nil, parts.password == nil,
              Self.publicQuery(parts), parts.fragment == nil, let url = parts.url else { throw APIError.invalidResponse }
        self.url = url
    }
    private static func publicQuery(_ parts: URLComponents) -> Bool {
        guard let raw = parts.percentEncodedQuery else { return true }
        guard raw.utf8.count <= 512, let items = parts.queryItems, !items.isEmpty, items.count <= 3,
              Set(items.map(\.name)).count == items.count else { return false }
        return items.allSatisfy { item in
            guard let value = item.value, !value.isEmpty, value.utf8.count <= 64 else { return false }
            switch item.name {
            case "v", "awEpisodeId": return value.range(of: "^[0-9]+$", options: .regularExpression) != nil
            case "awCollectionId": return value.range(of: "^[A-Za-z0-9_-]+$", options: .regularExpression) != nil
            default: return false
            }
        }
    }
}
public struct PodcastSegment: Codable, Sendable, Identifiable {
    public var id: Double { start }
    public let start: Double
    public let end: Double
    public let text: String
    public let translation: String?
    public let speaker: String?
    public let speakerID: String?
    public let canonicalID: String?
    public let provenance: [TranscriptProvenance]?
    enum CodingKeys: String, CodingKey { case start, end, text, translation, speaker, speakerID = "speaker_id", canonicalID = "canonical_id", provenance }
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        start = try c.decode(Double.self, forKey: .start)
        end = try c.decode(Double.self, forKey: .end)
        text = try c.decode(String.self, forKey: .text)
        translation = try c.decodeIfPresent(String.self, forKey: .translation)
        speaker = try c.decodeIfPresent(String.self, forKey: .speaker)
        speakerID = try c.decodeIfPresent(String.self, forKey: .speakerID)
        canonicalID = try c.decodeIfPresent(String.self, forKey: .canonicalID)
        provenance = try c.decodeIfPresent([TranscriptProvenance].self, forKey: .provenance)
        guard start.isFinite, end.isFinite, start >= 0, end >= start else { throw APIError.invalidResponse }
    }
}
/// Durable passage counts from the owner-scoped batch library, never playback or vocabulary.
public struct PodcastCoverage: Codable, Sendable {
    public let passageRevision: UInt64?
    public let recognizedSegments: Int?
    public let translatedSegments: Int?
    public let favoritePassages: Int?
    /// Explicit "transcript studied" receipt; shared with the web reader.
    public let studiedAt: String?
    public var knownTotal: Int? { recognizedSegments.flatMap { $0 > 0 ? $0 : nil } }
    public func favoritePassageCount(groups: PassageGroups?) -> Int? {
        if let groups, groups.revision > (passageRevision ?? 0) { return groups.favoriteSegmentIDs.count }
        return favoritePassages
    }
    /// Studying is one-way (no un-mark), so either the summary or a fresher local receipt suffices.
    public func isStudied(groups: PassageGroups?) -> Bool { studiedAt != nil || groups?.studiedAt != nil }
    enum CodingKeys: String, CodingKey {
        case passageRevision = "passage_revision"
        case recognizedSegments = "recognized_segments", translatedSegments = "translated_segments", favoritePassages = "favorite_passages"
        case studiedAt = "studied_at"
    }
}
public struct PodcastTranslationRecovery: Codable, Equatable, Sendable {
    public struct Batch: Codable, Identifiable, Equatable, Sendable {
        public let id: String
        public let positions: [Int]
        public let cause: String
        enum CodingKeys: String, CodingKey { case id = "batch_id", positions, cause }
        public var passages: String {
            var ranges: [String] = []
            var start = 0
            for i in positions.indices {
                if i + 1 < positions.count, positions[i + 1] == positions[i] + 1 { continue }
                let first = positions[start] + 1, last = positions[i] + 1
                ranges.append(first == last ? "\(first)" : "\(first)–\(last)")
                start = i + 1
            }
            return ranges.joined(separator: ", ")
        }
    }
    public let token: String
    public let blocked: [Batch]
    public let historicalUncertainty: Bool?
    private let count: Int
    public func isDefinite(_ batch: Batch) -> Bool {
        historicalUncertainty != true && batch.cause == "definite_rejection"
    }
    public func warningKey(_ batch: Batch) -> String {
        if isDefinite(batch) { return "podcast.rejected_batch" }
        if historicalUncertainty != true && batch.cause == "provider_invalid_output" { return "podcast.invalid_batch" }
        return "podcast.duplicate"
    }
    public var continueBatches: Int { historicalUncertainty == true ? 0 : count }
    enum CodingKeys: String, CodingKey {
        case token, blocked, count = "continue_batches", historicalUncertainty = "historical_uncertainty"
    }
    fileprivate func valid(for segments: [PodcastSegment]) -> Bool {
        guard !segments.isEmpty, !token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              (0...8).contains(count), continueBatches > 0 || !blocked.isEmpty else { return false }
        var ids = Set<String>(), seen = Set<Int>()
        for batch in blocked {
            guard !batch.id.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  !batch.cause.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  ids.insert(batch.id).inserted, (1...64).contains(batch.positions.count) else { return false }
            var previous = -1
            for i in batch.positions {
                guard i > previous, segments.indices.contains(i), seen.insert(i).inserted,
                      (segments[i].translation ?? "").isEmpty else { return false }
                previous = i
            }
        }
        return true
    }
}

public struct PodcastJob: Codable, Sendable, Identifiable {
    public let translationRecovery: PodcastTranslationRecovery?
    public let recoveryAt: String?
    public let translationPending: Bool?
    public let deletionProhibited: Bool?
    public let attempts: Int?
    public let errorCode: String?
    public var recovering: Bool {
        guard state == "queued", let raw = recoveryAt else { return false }
        let iso = ISO8601DateFormatter()
        iso.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date = iso.date(from: raw) ?? ISO8601DateFormatter().date(from: raw)
        return date.map { $0.timeIntervalSince1970 > 0 } ?? false
    }
    public var canDelete: Bool { !active && translationPending != true && deletionProhibited != true }
    public var canRetry: Bool { ["failed", "canceled"].contains(state) && translationPending != true && (attempts ?? 0) < 3 }
    public let summary: PodcastSummary?
    public var finalReductionCandidate: Bool {
        !isPreparationSummary && !segments.isEmpty && state == "failed" && errorCode == "provider_outcome_uncertain" &&
        translationPending == true && translationRecovery == nil && summary?.state == "attention" &&
        summary?.errorCode == "summary_outcome_unknown" && summary?.result == nil
    }
    public var summaryRetryKind: SummaryRetryKind? {
        if finalReductionCandidate { return .finalReduction }
        guard state == "completed", !isPreparationSummary, translationPending != true,
              translationRecovery == nil, summary?.state == "attention", summary?.result == nil,
              hasTranslatedSource else { return nil }
        switch summary?.errorCode {
        case "summary_outcome_unknown": return .continuation
        case "summary_invalid_output": return .recovery
        default: return nil
        }
    }
    /// Presentation eligibility only; the server validates its private checkpoint and identity.
    public var canCreateSummary: Bool {
        guard summary?.uncertain != true,
              !["generating", "completed"].contains(summary?.state ?? ""),
              !active,
              state == "completed" || (state == "failed" && errorCode == "provider_outcome_uncertain"),
              hasTranslatedSource else { return false }
        return true
    }
    private var hasTranslatedSource: Bool {
        !segments.isEmpty && segments.allSatisfy {
            !$0.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !($0.translation ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        }
    }
    public let id: String
    public let url: String
    public let sourceLanguage: String
    public let targetLanguage: String
    public let state: String
    public let progress: Int
    public let error: String?
    public let segments: [PodcastSegment]
    public let feedID: String?
    public let episodeID: String?
    public let sourceURL: String?
    public let episodeTitle: String?
    public let coverage: PodcastCoverage?
    public let sourceVersion: String?
    public let segmentationVersion: String?
    public let rawSegments: [PodcastSegment]?
    public let transcriptUnits: [TranscriptUnit]?
    public let isPreparationSummary: Bool
    public var readingUnits: [TranscriptUnit] {
        if isPreparationSummary { return [] }
        return transcriptUnits ?? segments.indices.map { TranscriptUnit(id: "old-\($0)", kind: "old-server", segmentIDs: [$0]) }
    }
    public var annotationReady: Bool {
        guard !isPreparationSummary else { return false }
        if !(sourceVersion ?? "").isEmpty { return segmentationVersion == "canonical-v1" && transcriptUnits != nil }
        // Admission policy does not reinterpret protected historical paid checkpoints.
        if let units = transcriptUnits, !units.isEmpty { return units.allSatisfy { $0.kind == "legacy-view-v1" } }
        return segmentationVersion != "canonical-v1"
    }
    public func unitAnchor(_ index: Int) -> Int { readingUnits.first { $0.segmentIDs.contains(index) }?.segmentIDs.first ?? index }

    public var displayProgress: Double? { active && progress > 0 && progress < 100 ? Double(progress) / 100 : nil }
    public func belongs(to episode: PodcastEpisode, feedID: String) -> Bool {
        if let linked = self.feedID, let episodeID { return linked == feedID && episodeID == episode.id }
        return Self.canonical(sourceURL ?? url) == Self.canonical(episode.url)
    }
    private static func canonical(_ value: String) -> String {
        guard var parts = URLComponents(string: value) else { return value }
        parts.fragment = nil; parts.host = parts.host?.lowercased(); parts.scheme = parts.scheme?.lowercased()
        if (parts.scheme == "https" && parts.port == 443) || (parts.scheme == "http" && parts.port == 80) { parts.port = nil }
        return parts.string ?? value
    }
    public var active: Bool { ["queued", "fetching", "downloading", "transcribing", "translating"].contains(state) }
    enum CodingKeys: String, CodingKey {
        case translationRecovery = "translation_recovery", deletionProhibited = "deletion_prohibited"
        case id, url, state, progress, error, segments, coverage, summary
        case sourceVersion = "source_version", segmentationVersion = "segmentation_version", rawSegments = "raw_segments", transcriptUnits = "transcript_units"
        case recoveryAt = "recovery_at", translationPending = "translation_pending", attempts, errorCode = "error_code"
        case feedID = "feed_id", episodeID = "episode_id", sourceURL = "source_url", episodeTitle = "title"
        case sourceLanguage = "source_language", targetLanguage = "target_language"
    }
    private enum LegacyKeys: String, CodingKey { case episodeTitle = "episode_title" }
    public init(from decoder: Decoder) throws {
        try self.init(from: decoder, preparationSummary: false)
    }
    fileprivate init(from decoder: Decoder, preparationSummary: Bool) throws {
        isPreparationSummary = preparationSummary
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        url = try c.decode(String.self, forKey: .url)
        sourceLanguage = try c.decode(String.self, forKey: .sourceLanguage)
        targetLanguage = try c.decode(String.self, forKey: .targetLanguage)
        recoveryAt = try c.decodeIfPresent(String.self, forKey: .recoveryAt)
        deletionProhibited = try c.decodeIfPresent(Bool.self, forKey: .deletionProhibited)
        let pending = try c.decodeIfPresent(Bool.self, forKey: .translationPending)
        // An unsupported offer must not fall through to ordinary retry/delete.
        translationPending = c.contains(.translationRecovery) ? true : pending
        attempts = try c.decodeIfPresent(Int.self, forKey: .attempts)
        errorCode = try c.decodeIfPresent(String.self, forKey: .errorCode)
        state = try c.decode(String.self, forKey: .state)
        progress = try c.decode(Int.self, forKey: .progress)
        error = try c.decodeIfPresent(String.self, forKey: .error)
        summary = try c.decodeIfPresent(PodcastSummary.self, forKey: .summary)
        coverage = try c.decodeIfPresent(PodcastCoverage.self, forKey: .coverage)
        // Subscription preparation summaries deliberately omit transcript bytes.
        segments = try c.decodeIfPresent([PodcastSegment].self, forKey: .segments) ?? []
        sourceVersion = try c.decodeIfPresent(String.self, forKey: .sourceVersion)
        segmentationVersion = try c.decodeIfPresent(String.self, forKey: .segmentationVersion)
        rawSegments = try c.decodeIfPresent([PodcastSegment].self, forKey: .rawSegments)
        transcriptUnits = try c.decodeIfPresent([TranscriptUnit].self, forKey: .transcriptUnits)
        feedID = try c.decodeIfPresent(String.self, forKey: .feedID)
        episodeID = try c.decodeIfPresent(String.self, forKey: .episodeID)
        sourceURL = try c.decodeIfPresent(String.self, forKey: .sourceURL)
        let legacy = try decoder.container(keyedBy: LegacyKeys.self)
        episodeTitle = try c.decodeIfPresent(String.self, forKey: .episodeTitle)
            ?? legacy.decodeIfPresent(String.self, forKey: .episodeTitle)
        if !preparationSummary, ["failed", "canceled"].contains(state),
           let offer = try? c.decode(PodcastTranslationRecovery.self, forKey: .translationRecovery),
           offer.valid(for: segments) {
            translationRecovery = offer
        } else { translationRecovery = nil }
        // Only the explicit nested preparation context may omit the transcript.
        // Metadata remains preserved, but never becomes reading/annotation context.
        if !preparationSummary || !segments.isEmpty { try validateTranscript() }
    }
}
public struct PodcastEpisode: Codable, Sendable, Identifiable {
    public let id: String
    public let title: String
    public let url: String
    public let published: String?
    public let duration: String?
    public let preparation: PodcastJob?
    public let artworkURL: String?
    enum CodingKeys: String, CodingKey {
        case id, title, url, published, duration, preparation
        case artworkURL = "artwork_url"
    }
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        title = try c.decode(String.self, forKey: .title)
        url = try c.decode(String.self, forKey: .url)
        published = try c.decodeIfPresent(String.self, forKey: .published)
        duration = try c.decodeIfPresent(String.self, forKey: .duration)
        artworkURL = try c.decodeIfPresent(String.self, forKey: .artworkURL)
        preparation = try !c.contains(.preparation) || c.decodeNil(forKey: .preparation) ? nil : PodcastJob(from: c.superDecoder(forKey: .preparation), preparationSummary: true)
    }
    public var publicationDate: Date? {
        guard let published else { return nil }
        let iso = ISO8601DateFormatter()
        if let date = iso.date(from: published) { return date }
        iso.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = iso.date(from: published) { return date }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.timeZone = TimeZone(secondsFromGMT: 0)
        for format in ["yyyy-MM-dd", "EEE, dd MMM yyyy HH:mm:ss Z", "EEE, d MMM yyyy HH:mm:ss zzz"] {
            formatter.dateFormat = format
            if let date = formatter.date(from: published) { return date }
        }
        return nil
    }
}
public struct PodcastSubscription: Codable, Sendable, Identifiable {
    public let id: String
    public let url: String
    public let title: String
    public let episodes: [PodcastEpisode]
    public let artworkURL: String?
    public let latestEpisodeTitle: String?
    public let author: String?
    public let refreshedAt: String?
    public let refreshError: String?
    public let refreshing: Bool
    public var lastRefresh: Date? {
        guard let refreshedAt else { return nil }
        let iso = ISO8601DateFormatter()
        iso.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date = iso.date(from: refreshedAt) ?? ISO8601DateFormatter().date(from: refreshedAt)
        return date.flatMap { $0.timeIntervalSince1970 > 0 ? $0 : nil }
    }
    public var latestEpisodes: [PodcastEpisode] {
        episodes.enumerated().map { (index: $0.offset, episode: $0.element, date: $0.element.publicationDate) }
            .sorted { a, b in
                if let lhs = a.date, let rhs = b.date, lhs != rhs { return lhs > rhs }
                if a.date != nil && b.date == nil { return true }
                if a.date == nil && b.date != nil { return false }
                return a.index < b.index
            }.prefix(3).map(\.episode)
    }
    enum CodingKeys: String, CodingKey {
        case id, url, title, episodes, author
        case refreshedAt = "refreshed_at", refreshError = "refresh_error", refreshing
        case artworkURL = "artwork_url", latestEpisodeTitle = "latest_episode_title"
    }
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        url = try c.decode(String.self, forKey: .url)
        title = try c.decode(String.self, forKey: .title)
        author = try c.decodeIfPresent(String.self, forKey: .author)
        refreshedAt = try c.decodeIfPresent(String.self, forKey: .refreshedAt)
        refreshError = try c.decodeIfPresent(String.self, forKey: .refreshError)
        refreshing = try c.decodeIfPresent(Bool.self, forKey: .refreshing) ?? false
        episodes = try c.decodeIfPresent([PodcastEpisode].self, forKey: .episodes) ?? []
        artworkURL = try c.decodeIfPresent(String.self, forKey: .artworkURL)
        latestEpisodeTitle = try c.decodeIfPresent(String.self, forKey: .latestEpisodeTitle)
    }
}
public struct PodcastSubscriptions: Codable, Sendable {
    public let items: [PodcastSubscription]
}
public struct PodcastDiscovery: Codable, Sendable {
    public let url: String
    public let title: String
    public let episodes: [PodcastEpisode]
}
public struct PodcastLibrary: Codable, Sendable {
    public let items: [PodcastJob]
    public let workerAvailable: Bool
    enum CodingKeys: String, CodingKey { case items; case workerAvailable = "worker_available" }
}
// Kept separate from text APIClient: no access to another client's private token.
public enum SummaryRetryKind: String, Sendable, CaseIterable {
    case finalReduction = "final_reduction_token"
    case continuation = "continuation_token"
    case recovery = "recovery_token"
}

public struct SummaryRetryOffer: Sendable {
    public let jobID: String
    public let kind: SummaryRetryKind
    fileprivate let token: String

    static func decode(_ data: Data, id: String) throws -> Self? {
        guard let json = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              json["state"] as? String == "attention", json["result"] == nil else { return nil }
        let kind: SummaryRetryKind
        switch (json["job_state"] as? String, json["error_code"] as? String) {
        case ("failed", "summary_outcome_unknown"): kind = .finalReduction
        case ("completed", "summary_outcome_unknown"): kind = .continuation
        case ("completed", "summary_invalid_output"): kind = .recovery
        default: return nil
        }
        guard SummaryRetryKind.allCases.allSatisfy({ $0 == kind || json[$0.rawValue] == nil }),
              let token = json[kind.rawValue] as? String, token.utf8.count == 64,
              token.utf8.allSatisfy({ (48...57).contains($0) || (97...102).contains($0) }) else { return nil }
        return Self(jobID: id, kind: kind, token: token)
    }
}

public struct PodcastAPI: Sendable {
    private let endpoint: ServerEndpoint
    private let token: String
    private let transport: AuthClient.Transport
    public init(endpoint: ServerEndpoint, token: String, transport: @escaping AuthClient.Transport = AuthClient.network) {
        self.endpoint = endpoint; self.token = token; self.transport = transport
    }
    private func request(_ path: String = "", method: String = "GET") throws -> URLRequest {
        guard !token.isEmpty, !token.contains(where: { $0.isNewline || $0.asciiValue.map { $0 < 32 || $0 == 127 } == true }) else { throw APIError.missingToken }
        var request = URLRequest(url: endpoint.url(path: "v1/podcasts" + path))
        request.httpMethod = method; request.timeoutInterval = 30
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        return request
    }
    public func dictationRequest(id: String = "", action: String = "", method: String = "GET", body: Data? = nil) throws -> URLRequest {
        guard id.isEmpty || id.range(of: "^[A-Za-z0-9_-]{1,80}$", options: .regularExpression) != nil,
              action.isEmpty || ["check", "cancel-assessment", "pacing", "reveal", "attempts", "playback", "preview"].contains(action) || action.range(of: "^audio/(0|[1-9][0-9]{0,2})$", options: .regularExpression) != nil else { throw APIError.invalidResponse }
        var r = try request(method: method)
        r.url = endpoint.url(path: "v1/learning/dictations" + (id.isEmpty ? "" : "/" + id) + (action.isEmpty ? "" : "/" + action))
        r.cachePolicy = .reloadIgnoringLocalCacheData
        r.timeoutInterval = method == "POST" && action.hasPrefix("audio/") ? 250 : 50
        if action == "playback" {r.timeoutInterval=8}
        r.httpBody = body
        if body != nil { r.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        return r
    }
    public func dictationPlayback(id: String, command: DictationPlaybackRequest, owner: String? = nil) async throws -> DictationPlayback {
        try Task.checkCancellation()
        let encoder=JSONEncoder();encoder.outputFormatting = [.sortedKeys]
        var request=try dictationRequest(id:id,action:"playback",method:"POST",body:encoder.encode(command))
        if let owner {request.setValue(owner,forHTTPHeaderField:"X-Dictation-Owner")}
        let data=try await send(request)
        try Task.checkCancellation()
        return try JSONDecoder().decode(DictationPlayback.self,from:data)
    }
    public func dictations() async throws -> DictationHistory {
        let data = try await send(dictationRequest())
        try Task.checkCancellation()
        return try JSONDecoder().decode(DictationHistory.self, from: data)
    }
    public func dictationPreview(id: String, translate: Bool = false) async throws -> DictationPreview {
        guard !id.isEmpty else { throw APIError.invalidResponse }
        try Task.checkCancellation()
        let request = try dictationRequest(id: id, action: "preview", method: translate ? "POST" : "GET",
                                            body: translate ? Data("{}".utf8) : nil)
        let data = try await send(request)
        try Task.checkCancellation()
        let value = try JSONDecoder().decode(DictationPreview.self, from: data)
        guard !value.text.isEmpty, !translate || !value.translation.isEmpty else { throw APIError.invalidResponse }
        return value
    }
    public func deleteDictation(id: String, revision: Int) async throws {
        _ = try await send(dictationRequest(id: id, method: "DELETE", body: JSONEncoder().encode(["revision":revision])))
        try Task.checkCancellation()
    }
    public func dictation(id: String = "", action: String = "", method: String = "GET", body: Data? = nil) async throws -> DictationRecord {
        let data = try await send(dictationRequest(id: id, action: action, method: method, body: body))
        try Task.checkCancellation()
        return try JSONDecoder().decode(DictationRecord.self, from: data)
    }
    public func dictationAudio(id: String, index: Int, prepare: Bool) async throws -> Data {
        let r = try dictationRequest(id: id, action: "audio/\(index)", method: prepare ? "POST" : "GET", body: prepare ? Data("{}".utf8) : nil)
        let response = try await transport(r)
        guard response.status == 200 else { throw APIError.http(response.status) }
        try Task.checkCancellation()
        guard response.data.count <= 16 << 20 else { throw APIError.invalidResponse }
        return response.data
    }
    public func importRequest(url: String, source: String, feedID: String? = nil, episodeID: String? = nil) throws -> URLRequest {
        let value = try PodcastShareURL(url)
        guard ["de", "ru"].contains(source) else { throw APIError.invalidResponse }
        var request = try request(method: "POST")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("canonical-v1", forHTTPHeaderField: "X-Transcript-Capability")
        var body = ["url": value.url.absoluteString, "source_language": source]
        body["feed_id"] = feedID; body["episode_id"] = episodeID
        request.httpBody = try JSONEncoder().encode(body)
        return request
    }
    public func subscriptionRequest(url: String) throws -> URLRequest {
        let value = try PodcastShareURL(url)
        var request = try request("/subscriptions", method: "POST")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(["url": value.url.absoluteString])
        return request
    }
    public func subscriptionActionRequest(id: String, action: String) throws -> URLRequest {
        guard id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil,
              ["refresh", "delete"].contains(action) else { throw APIError.invalidResponse }
        return try request("/subscriptions/" + id + (action == "delete" ? "" : "/refresh"), method: action == "delete" ? "DELETE" : "POST")
    }
    public func artworkRequest(id: String, episodeID: String? = nil) throws -> URLRequest {
        guard id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil else { throw APIError.invalidResponse }
        var value = try request("/subscriptions/" + id + "/artwork")
        if let episodeID {
            guard episodeID.range(of: "^[A-Za-z0-9_-]{1,128}$", options: .regularExpression) != nil,
                  let url = value.url,
                  var parts = URLComponents(url: url, resolvingAgainstBaseURL: false) else { throw APIError.invalidResponse }
            parts.queryItems = [URLQueryItem(name: "episode", value: episodeID)]
            guard let url = parts.url else { throw APIError.invalidResponse }
            value.url = url
        }
        value.setValue("image/jpeg, image/png", forHTTPHeaderField: "Accept")
        return value
    }
    public func artwork(id: String, episodeID: String? = nil) async throws -> Data {
        let data = try await send(artworkRequest(id: id, episodeID: episodeID))
        guard data.count <= 2 << 20 else { throw APIError.invalidResponse }
        return data
    }
    public func refreshFeeds() async throws {
        var r = try request("/subscriptions/refresh", method: "POST")
        r.timeoutInterval = 125
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.httpBody = Data("{}".utf8)
        struct Result: Decodable { let failed: Int; let pending: Int? }
        let result = try JSONDecoder().decode(Result.self, from: await send(r))
        if result.failed > 0 { throw APIError.http(502) }
    }
    public func subscriptions() async throws -> [PodcastSubscription] {
        try JSONDecoder().decode(PodcastSubscriptions.self, from: await send(request("/subscriptions"))).items
    }
    public func subscribe(url: String) async throws -> PodcastSubscription {
        try JSONDecoder().decode(PodcastSubscription.self, from: await send(subscriptionRequest(url: url)))
    }
    public func subscriptionAction(id: String, action: String) async throws {
        _ = try await send(subscriptionActionRequest(id: id, action: action))
    }
    private func send(_ request: URLRequest) async throws -> Data {
        let response = try await transport(request)
        guard (200..<300).contains(response.status) else { throw APIError.http(response.status) }
        guard response.data.count <= 8 << 20 else { throw APIError.invalidResponse }
        return response.data
    }
    public enum LearningResource: Sendable { case analysis(String), vocabulary(String, String), profile(String) }
    public func passageRequest(id: String, segment: Int? = nil, favorite: Bool? = nil, owner: String) throws -> URLRequest {
        guard id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil,
              !owner.isEmpty, !owner.contains(where: { $0.isNewline }),
              (segment == nil && favorite == nil) || (segment.map { $0 >= 0 } == true && favorite != nil) else { throw APIError.invalidResponse }
        var r = try request(method: segment == nil ? "GET" : "PUT")
        r.url = endpoint.url(path: "v1/learning/episodes/" + id + (segment.map { "/passages/\($0)" } ?? "/passage-groups"))
        r.cachePolicy = .reloadIgnoringLocalCacheData
        r.setValue(owner, forHTTPHeaderField: "X-Passage-Owner")
        if let favorite {
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
            r.httpBody = try JSONEncoder().encode(["favorite": favorite])
        }
        return r
    }
    public func passageGroups(id: String, owner: String) async throws -> PassageGroups {
        let data = try await send(passageRequest(id: id, owner: owner))
        try Task.checkCancellation()
        let value = try JSONDecoder().decode(PassageGroups.self, from: data)
        guard value.jobID == id else { throw APIError.invalidResponse }
        return value
    }
    public func studyRequest(id: String, owner: String) throws -> URLRequest {
        var value = try passageRequest(id: id, owner: owner)
        value.url = endpoint.url(path: "v1/learning/episodes/" + id + "/studied")
        value.httpMethod = "PUT"
        value.setValue("application/json", forHTTPHeaderField: "Content-Type")
        value.httpBody = Data("{}".utf8)
        return value
    }
    public func markStudied(id: String, owner: String) async throws -> PassageGroups {
        let data = try await send(studyRequest(id: id, owner: owner))
        try Task.checkCancellation()
        let value = try JSONDecoder().decode(PassageGroups.self, from: data)
        guard value.jobID == id, value.studiedAt != nil else { throw APIError.invalidResponse }
        return value
    }
    public func setPassage(id: String, segment: Int, favorite: Bool, owner: String) async throws -> PassageGroups {
        let data = try await send(passageRequest(id: id, segment: segment, favorite: favorite, owner: owner))
        try Task.checkCancellation()
        struct Reply: Decodable { let passage_groups: PassageGroups }
        let value = try JSONDecoder().decode(Reply.self, from: data).passage_groups
        guard value.jobID == id, value.starredIDs.contains(segment) == favorite else { throw APIError.invalidResponse }
        return value
    }
    public func transcriptUnitRequest(id: String, unitID: String, favorite: Bool, owner: String) throws -> URLRequest {
        guard unitID.range(of: "^[A-Za-z0-9_.-]{1,180}$", options: .regularExpression) != nil,
              unitID != ".", unitID != ".." else { throw APIError.invalidResponse }
        var r = try passageRequest(id: id, owner: owner)
        r.url = endpoint.url(path: "v1/learning/episodes/" + id + "/transcript-units/" + unitID)
        r.httpMethod = "PUT"
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.httpBody = try JSONEncoder().encode(["favorite": favorite])
        return r
    }
    public func setTranscriptUnit(id: String, unit: TranscriptUnit, favorite: Bool, owner: String) async throws -> PassageGroups {
        let data = try await send(transcriptUnitRequest(id: id, unitID: unit.id, favorite: favorite, owner: owner))
        try Task.checkCancellation()
        struct Reply: Decodable { let job_id: String; let unit_id: String; let favorite: Bool; let passage_groups: PassageGroups }
        let value = try JSONDecoder().decode(Reply.self, from: data)
        guard value.job_id == id, value.unit_id == unit.id, value.favorite == favorite,
              value.passage_groups.jobID == id,
              unit.segmentIDs.allSatisfy({ value.passage_groups.starredIDs.contains($0) == favorite }) else { throw APIError.invalidResponse }
        return value.passage_groups
    }
    public func learningRequest(resource: LearningResource, assessment: String? = nil) throws -> URLRequest {
        var path: String
        var query: [URLQueryItem] = []
        func validID(_ id: String) -> Bool { id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil }
        switch resource {
        case .analysis(let id):
            guard validID(id), assessment == nil else { throw APIError.invalidResponse }
            path = "episodes/" + id + "/analysis"
        case .vocabulary(let id, let language):
            guard validID(id), ["de", "ru"].contains(language), assessment == nil else { throw APIError.invalidResponse }
            path = "vocabulary"
            query = [URLQueryItem(name: "language", value: language), URLQueryItem(name: "job_id", value: id)]
        case .profile(let language):
            guard ["de", "ru"].contains(language), assessment.map(LearningProfile.levels.contains) ?? true else { throw APIError.invalidResponse }
            path = "profiles/" + language
        }
        var value = try request()
        var parts = URLComponents(url: endpoint.url(path: "v1/learning/" + path), resolvingAgainstBaseURL: false)!
        if !query.isEmpty { parts.queryItems = query }
        value.url = parts.url
        value.cachePolicy = .reloadIgnoringLocalCacheData
        value.setValue("no-store", forHTTPHeaderField: "Cache-Control")
        if let assessment {
            value.httpMethod = "PUT"
            value.setValue("application/json", forHTTPHeaderField: "Content-Type")
            value.httpBody = try JSONEncoder().encode(["cefr": assessment])
        }
        return value
    }
    public func analysis(id: String) async throws -> LearningAnalysis {
        do { return try JSONDecoder().decode(LearningAnalysis.self, from: await send(learningRequest(resource: .analysis(id)))) }
        catch APIError.http(409) { return LearningAnalysis(state: "unavailable", result: nil) }
    }
    public func summaryRequest(id: String, create: Bool = false) throws -> URLRequest {
        var value = try learningRequest(resource: .analysis(id))
        value.url = endpoint.url(path: "v1/learning/episodes/" + id + "/summary")
        if create {
            value.httpMethod = "POST"
            value.setValue("application/json", forHTTPHeaderField: "Content-Type")
            value.httpBody = Data("{}".utf8)
        }
        return value
    }
    public func summaryRetryOffer(id: String) async throws -> SummaryRetryOffer? {
        var request = try summaryRequest(id: id)
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue("no-cache", forHTTPHeaderField: "Cache-Control")
        return try SummaryRetryOffer.decode(await send(request), id: id)
    }
    func confirmedSummaryRequest(_ offer: SummaryRetryOffer) throws -> URLRequest {
        var request = try summaryRequest(id: offer.jobID, create: true)
        var body: [String: Any] = [offer.kind.rawValue: offer.token, "accept_additional_usage": true]
        if offer.kind != .recovery { body["confirm_duplicate_quota"] = true }
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        return request
    }
    public func confirmSummaryRetry(_ offer: SummaryRetryOffer) async throws {
        _ = try await send(confirmedSummaryRequest(offer))
    }
    public func createSummary(id: String) async throws -> PodcastSummary {
        try JSONDecoder().decode(PodcastSummary.self, from: await send(summaryRequest(id: id, create: true)))
    }
    func vocabularyURL() -> URL { endpoint.url(path: "v1/learning/vocabulary") }
    public func saveVocabulary(_ request: URLRequest, owner: String) async throws -> LearningVocabulary {
        var request = request
        request.setValue(owner, forHTTPHeaderField: "X-Passage-Owner")
        let data = try await send(request)
        try Task.checkCancellation()
        return try JSONDecoder().decode(LearningVocabulary.self, from: data)
    }
    public func vocabulary(id: String, language: String) async throws -> [LearningVocabulary] {
        struct Response: Decodable { let items: [LearningVocabulary] }
        return try JSONDecoder().decode(Response.self, from: await send(learningRequest(resource: .vocabulary(id, language)))).items
    }
    public func profile(language: String, assessment: String? = nil) async throws -> LearningProfile {
        try JSONDecoder().decode(LearningProfile.self, from: await send(learningRequest(resource: .profile(language), assessment: assessment)))
    }
    public func activity(start: String, timeZone: String, owner: String) async throws -> ActivitySnapshot {
        try Task.checkCancellation()
        var value = try request()
        var url = URLComponents(url: endpoint.url(path: "v1/learning/activity"), resolvingAgainstBaseURL: false)!
        url.queryItems = [URLQueryItem(name: "start", value: start), URLQueryItem(name: "time_zone", value: timeZone)]
        value.url = url.url
        value.cachePolicy = .reloadIgnoringLocalCacheData
        value.setValue("no-store", forHTTPHeaderField: "Cache-Control")
        value.setValue(owner, forHTTPHeaderField: "X-Activity-Owner")
        let data = try await send(value)
        try Task.checkCancellation()
        return try JSONDecoder().decode(ActivitySnapshot.self, from: data)
    }
    public func coach(action: CoachAction? = nil) async throws -> CoachSnapshot {
        var value = try request()
        value.url = endpoint.url(path: "v1/learning/coach")
        value.timeoutInterval = 75
        value.cachePolicy = .reloadIgnoringLocalCacheData
        value.setValue("no-store", forHTTPHeaderField: "Cache-Control")
        if let action {
            value.httpMethod = "POST"
            value.setValue("application/json", forHTTPHeaderField: "Content-Type")
            value.httpBody = try JSONEncoder().encode(action)
        }
        let response: AuthResponse
        do { response = try await transport(value) }
        catch let error as URLError {
            let key = error.code == .timedOut ? "timeout" : error.code == .cancelled ? "canceled" : "network"
            throw CoachServiceError(status: 0, message: "coach.error." + key)
        }
        catch is CancellationError { throw CoachServiceError(status: 0, message: "coach.error.canceled") }
        catch { throw CoachServiceError(status: 0, message: "coach.error.unknown") }
        if response.status == 401 { throw APIError.http(401) }
        guard response.status == 200 else {
            struct Failure: Decodable { let code: String? }
            let code = (try? JSONDecoder().decode(Failure.self, from: response.data).code) ?? ""
            let allowed = ["storage", "session", "invalid", "quota", "canceled", "connection_required", "catalog_unavailable", "model_unavailable", "sources_unavailable", "sources_required", "conflict"]
            let key = code.hasPrefix("coach_") ? String(code.dropFirst(6)) : ""
            let safe = allowed.contains(key) ? key : (response.status == 403 ? "session" : response.status == 429 ? "quota" : "server")
            throw CoachServiceError(status: response.status, message: "coach.error." + safe)
        }
        do { return try JSONDecoder().decode(CoachSnapshot.self, from: response.data) }
        catch { throw CoachServiceError(status: response.status, message: "coach.error.response") }
    }
    public func coachSource(turnID: String) async throws -> CoachSourceReference {
        var value = try request()
        var url = URLComponents(url: endpoint.url(path: "v1/learning/coach"), resolvingAgainstBaseURL: false)!
        url.queryItems = [URLQueryItem(name: "source_turn_id", value: turnID)]
        value.url = url.url
        value.cachePolicy = .reloadIgnoringLocalCacheData
        return try JSONDecoder().decode(CoachSourceReference.self, from: await send(value))
    }
    public func library() async throws -> PodcastLibrary {
        try JSONDecoder().decode(PodcastLibrary.self, from: await send(request()))
    }
    public func enqueue(url: String, source: String, feedID: String? = nil, episodeID: String? = nil) async throws -> PodcastJob {
        try JSONDecoder().decode(PodcastJob.self, from: await send(importRequest(url: url, source: source, feedID: feedID, episodeID: episodeID)))
    }
    public func confirmTranslation(id: String, offer: PodcastTranslationRecovery, owner: String) async throws {
        guard id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil,
              !owner.isEmpty, !owner.contains(where: { $0.isNewline }) else { throw APIError.invalidResponse }
        var r = try request("/" + id + "/translation-recovery", method: "POST")
        r.setValue(owner, forHTTPHeaderField: "X-Passage-Owner")
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if !offer.blocked.isEmpty {
            r.httpBody = try JSONSerialization.data(withJSONObject: ["action": "retry_remaining", "token": offer.token,
                "confirm_duplicate_quota": true])
        } else {
            guard offer.continueBatches > 0 else { throw APIError.invalidResponse }
            r.httpBody = try JSONEncoder().encode(["action": "continue", "token": offer.token])
        }
        try Task.checkCancellation()
        _ = try await send(r) // Admission only. Always read back the current job.
    }
    public func action(id: String, action: String) async throws {
        guard id.range(of: "^[A-Za-z0-9_-]{20,128}$", options: .regularExpression) != nil,
              ["retry", "cancel", "delete"].contains(action) else { throw APIError.invalidResponse }
        _ = try await send(request("/" + id + (action == "delete" ? "" : "/" + action), method: action == "delete" ? "DELETE" : "POST"))
    }
}
