import SwiftUI
import CryptoKit
import KeineMagieCore
#if canImport(UIKit)
import UIKit
#endif

/// Immutable source and owner context captured when the reader opens the sheet.
struct EpisodeVocabularyDraft: Identifiable {
    let id = UUID()
    let job: PodcastJob
    let unit: TranscriptUnit
    let segment: Int
    let term: String
    let range: NSRange?
    fileprivate let owner: String?
    fileprivate let generation: Int
    fileprivate let contentEpoch: UUID
    fileprivate let requirePresent: Bool
}

@MainActor @Observable
final class AppModel {
    let session: SessionController
    var podcasts = PodcastStore()
    let dictationDrafts = DictationDraftStore()
    private(set) var dictationChecking: Set<String> = []
    private var dictationHydratedGeneration: Int?
    private func acceptDictationAssessment(_ value: DictationRecord) throws {
        guard dictationDrafts.record(value.id) != nil else { throw CancellationError() }
        if let old = dictationDrafts.record(value.id)?.assessment, let next = value.assessment,
           old.id == next.id, old.state != "pending", next.state == "pending" { return }
        try dictationDrafts.accept(value)
    }
    /// Recovery is GET-only. Unknown results never authorize another paid request.
    func recoverDictationAssessment(id: String) async throws {
        let generation = session.generation, api = try podcastAPI()
        do {
            let value = try await api.dictation(id:id)
            guard session.generation == generation, session.canWrite else { throw CancellationError() }
            if value.assessment != nil { try acceptDictationAssessment(value) }
        } catch {
            if session.generation == generation, case APIError.http(401) = error { session.rejectUnauthorized();resetSessionContent() }
            throw error
        }
    }
    func cancelDictationAssessment(id: String) async throws {
        guard let receipt = dictationDrafts.record(id)?.assessment, receipt.state == "pending" else { return }
        let generation = session.generation, api = try podcastAPI()
        _ = try await api.dictation(id:id,action:"cancel-assessment",method:"POST",body:JSONEncoder().encode(["revision":receipt.revision]))
        guard session.generation == generation else { throw CancellationError() }
        try await recoverDictationAssessment(id:id)
    }
    func checkDictation(id: String, complete: Bool, locale: String) async throws {
        guard !dictationChecking.contains(id), let value = dictationDrafts.record(id), session.canWrite else { return }
        if value.checked { try await recoverDictationAssessment(id:id); return }
        guard dictationDrafts.playbackStop(id:id) == nil, dictationDrafts.conflict(id) == nil else { throw APIError.http(409) }
        let generation = session.generation, api = try podcastAPI()
        dictationChecking.insert(id)
        defer { if session.generation == generation { dictationChecking.remove(id) } }
        try await dictationDrafts.flush(id:id) { id, body in try await api.dictation(id:id,method:"PUT",body:body) }
        guard session.generation == generation, session.canWrite, let saved = dictationDrafts.record(id) else { throw CancellationError() }
        let poll = Task { @MainActor [weak self] in
            while !Task.isCancelled {
                do { try await Task.sleep(for:.milliseconds(500)) } catch { return }
                guard let self, self.session.generation == generation else { return }
                try? await self.recoverDictationAssessment(id:id)
            }
        }
        defer { poll.cancel() }
        do {
            let body = try JSONSerialization.data(withJSONObject:["revision":saved.revision,"hybrid":true,"complete":complete,"locale":locale])
            let result = try await api.dictation(id:id,action:"check",method:"POST",body:body)
            guard session.generation == generation, session.canWrite else { throw CancellationError() }
            try acceptDictationAssessment(result)
        } catch {
            guard session.generation == generation else { throw CancellationError() }
            if case APIError.http(401) = error { session.rejectUnauthorized();resetSessionContent();throw error }
            try await recoverDictationAssessment(id:id)
            if dictationDrafts.record(id)?.assessment == nil { throw error }
        }
    }
    func hydrateDictations() throws {
        guard session.phase == .signedIn, let owner = session.user?.id else { return }
        guard dictationHydratedGeneration != session.generation else { return }
        dictationChecking.removeAll();dictationDrafts.reset()
        if let lease = cacheSession() {
            let cache = contentCache
            // A failed read must never leave the journal in memory-only mode.
            dictationDrafts.persist = { _ in throw APIError.invalidResponse }
            if let data = try cache.loadImmediately(dataset: "dictation", server: session.serverURL, owner: owner) { try dictationDrafts.restore(data) }
            dictationDrafts.persist = { data in try cache.saveImmediately(data, dataset: "dictation", session: lease) }
        }
        dictationHydratedGeneration = session.generation
    }
    private(set) var historyPhase: DatasetPhase = .idle
    private(set) var historyLoadError: String?
    func podcastAPI() throws -> PodcastAPI {
        guard session.canWrite else { throw CancellationError() }
        if let injectedPodcastClient { return injectedPodcastClient }
        #if targetEnvironment(simulator)
        if let fixtureTransport { return PodcastAPI(endpoint: try ServerEndpoint(session.serverURL), token: "synthetic-session-not-a-credential", transport: fixtureTransport) }
        #endif
        return PodcastAPI(endpoint: try ServerEndpoint(session.serverURL, allowLocalHTTP: Self.allowLocalHTTP), token: try TokenStore.read())
    }
    func preparePodcast(_ episode: PodcastEpisode, feedID: String, source: String) {
        guard session.canWrite else { return }
        let version = session.generation
        guard let client = try? podcastAPI() else { return }
        podcasts.prepare(episode, feedID: feedID, source: source, client: client, current: {
            self.session.phase == .signedIn && self.session.generation == version
        }, didChange: { await self.persistPodcasts() })
    }
    @discardableResult func confirmTranslation(_ id: String, offer: PodcastTranslationRecovery,
                                               generation: Int) -> Task<Void, Never>? {
        guard generation == session.generation, let owner = session.user?.id, let client = try? podcastAPI() else { return nil }
        return podcasts.recover(id, offer: offer, client: client, owner: owner, current: {
            self.session.generation == generation && self.session.user?.id == owner && self.session.canWrite
        }, unauthorized: {
            self.session.rejectUnauthorized(); self.resetSessionContent()
        }, reload: { await self.refreshPodcasts() })
    }
    func refreshPodcasts() async {
        guard session.canWrite else { return }
        let version = session.generation
        guard let client = try? podcastAPI() else { return }
        await podcasts.refresh(client: client, current: {
            !Task.isCancelled && self.session.phase == .signedIn && self.session.generation == version
        }, unauthorized: {
            self.session.rejectUnauthorized(); self.resetSessionContent()
        })
        if !Task.isCancelled, version == session.generation { await persistPodcasts() }
    }
    func refreshPodcastFeeds() async {
        guard session.canWrite else { return }
        let version = session.generation
        guard let client = try? podcastAPI() else { return }
        await podcasts.refreshFeeds(client: client, current: {
            self.session.canWrite && self.session.generation == version
        }, unauthorized: {
            self.session.rejectUnauthorized(); self.resetSessionContent()
        })
        if version == session.generation { await persistPodcasts() }
    }
    private func persistPodcasts() async {
        guard let data = try? JSONEncoder().encode(PodcastSnapshot(jobs: podcasts.jobs, subscriptions: podcasts.subscriptions)) else { return }
        await persist(data, dataset: "podcasts")
    }
    private func persistHistory() async {
        guard let data = try? JSONEncoder().encode(history) else { return }
        await persist(data, dataset: "history")
    }
    private func persist(_ data: Data, dataset: String) async {
        guard let lease = cacheSession() else { return }
        cacheRevision += 1
        let revision = cacheRevision
        try? await contentCache.save(data, dataset: dataset, session: lease, revision: revision)
    }
    // Only the visible, active Coach view enables assessment feedback.
    var coachForeground = false
    @ObservationIgnored var coachAssessmentHaptic: @MainActor (String) -> Void = { result in
        #if canImport(UIKit)
        UINotificationFeedbackGenerator().notificationOccurred(result == "correct" ? .success : .error)
        #endif
    }
    private(set) var coachOwnSendRevision = 0
    private(set) var coachLoaded = false
    private(set) var coach: CoachSnapshot? { didSet { scheduleCoachPrivacyExpiry() } }
    private(set) var coachError: String?
    private(set) var coachBusy = false
    private(set) var coachPendingID: String?
    /// The action behind `coachBusy`; lets the view keep a fast background entry quiet.
    private(set) var coachAction: String?
    private(set) var continuedCoachAttempts: Set<String> = []
    @ObservationIgnored private var coachPrivacyTask: Task<Void, Never>?
    private struct CoachPhotoCache: Codable {
        let kind: String
        let expiresAt: TimeInterval
        let photo: CoachPhotoDraft
        let text: String
    }
    var coachPhoto: CoachPhotoDraft? { didSet {
        scheduleCoachPrivacyExpiry()
        do { try persistCoachPhoto() } catch { coachError = AppL10n.text("coach.error.storage") }
    } }
    private func persistCoachPhoto() throws {
        let scope = session.serverURL + "\u{0}" + (session.user?.id ?? "")
        guard cacheEnabled, coachOwnerScope == scope, let lease = cacheSession() else { return }
        let data: Data
        if let photo = coachPhoto {
            data = try JSONEncoder().encode(CoachPhotoCache(kind: "coach-camera-draft-v1", expiresAt: photo.expires.timeIntervalSince1970, photo: photo, text: coachDraft))
        } else { data = Data("null".utf8) }
        try contentCache.saveImmediately(data, dataset: "coach-photo-draft", session: lease)
    }
    private func scheduleCoachPrivacyExpiry() {
        coachPrivacyTask?.cancel()
        let dates = (coach?.turns.compactMap { $0.image?.expires } ?? []) + [coachPhoto?.expires].compactMap { $0 }
        guard let deadline = dates.min() else { coachPrivacyTask = nil; return }
        coachPrivacyTask = Task { [weak self] in
            do { try await Task.sleep(for: .seconds(max(0, deadline.timeIntervalSinceNow))) } catch { return }
            guard !Task.isCancelled else { return }
            self?.expireCoachPhotos()
        }
    }
    func attachCoachPhoto(_ data: Data, ownerID: String, generation: Int) {
        scopeCoach()
        guard session.canWrite, session.user?.id == ownerID, session.generation == generation else { return }
        coachPhoto = CoachPhotoDraft(ownerID: ownerID, data: data)
    }
    func expireCoachPhotos(now: Date = Date()) {
        if let draft = coachPhoto, now >= draft.expires { coachPhoto = nil }
        if let turns = coach?.turns {
            for index in turns.indices where turns[index].image?.expires ?? .distantFuture <= now { coach?.turns[index].image = nil }
        }
    }
    var coachDraft = "" { didSet { if coachPhoto != nil { do { try persistCoachPhoto() } catch { coachError = AppL10n.text("coach.error.storage") } } } }
    private var coachEpoch = 0
    private var coachReadID: UUID?
    private var coachTask: Task<Void, Never>?
    private var coachHydratedGeneration: Int?
    private var coachOwnerScope: String?
    func loadActivity(start: String, timeZone: String) async -> ActivitySnapshot? {
        guard !Task.isCancelled, session.canWrite, let owner = session.user?.id else { return nil }
        let generation = session.generation
        do {
            let value = try await podcastAPI().activity(start: start, timeZone: timeZone, owner: owner)
            guard !Task.isCancelled, generation == session.generation, owner == session.user?.id, value.version == 1 else { return nil }
            return value
        } catch {
            // Identity revocation is processed even when a week read is obsolete.
            if generation == session.generation { _ = learningFailure(error) }
            return nil
        }
    }
    let spokenRecordings = SpokenRecordingStore(root: URL.applicationSupportDirectory.appendingPathComponent("SpokenRecordings"))
    private(set) var coachSpokenPreviews: [String: SpokenPreviewDraft] = [:]
    private(set) var coachAnswerDrafts: [String: String] = [:]
    func spokenPreview(for record: SpokenAnswerRecord) throws -> SpokenPreviewDraft? {
        guard let owner = session.user?.id else { return nil }
        let saved = try spokenRecordings.loadPreview(origin: session.serverURL, owner: owner, exercise: record.id)
        coachSpokenPreviews[record.id] = saved
        return saved
    }
    func forgetSpokenPreview(for id: String) { coachSpokenPreviews[id] = nil }
    func removeSpokenPreview(for id: String) throws {
        guard let owner = session.user?.id else { return }
        try spokenRecordings.remove(origin: session.serverURL, owner: owner, exercise: id)
        coachSpokenPreviews[id] = nil
    }
    func saveSpokenPreview(_ preview: String, record: SpokenAnswerRecord, revision: Int) throws {
        guard session.canWrite, let owner = session.user?.id, preview.unicodeScalars.count <= 2000 else { throw APIError.invalidResponse }
        let formatter = ISO8601DateFormatter(); formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let deadline = formatter.date(from: record.expiresAt) ?? ISO8601DateFormatter().date(from: record.expiresAt) ?? Date().addingTimeInterval(86400)
        let prior = try spokenRecordings.loadPreview(origin: session.serverURL, owner: owner, exercise: record.id)
        let value = SpokenPreviewDraft(transcript: record.transcript, preview: preview, revision: revision, expiresAt: min(prior?.expiresAt ?? deadline, deadline), serverPreview: revision == record.revision ? record.preview : prior?.serverPreview)
        try spokenRecordings.savePreview(value, origin: session.serverURL, owner: owner, exercise: record.id)
        coachSpokenPreviews = coachSpokenPreviews.filter { $0.value.expiresAt > Date() }
        coachSpokenPreviews[record.id] = value
    }
    func reportCoachDraftFailure() { coachError = AppL10n.text("coach.error.storage") }
    func coachAnswerDraft(for id: String) -> String { coachAnswerDrafts[id] ?? "" }
    func saveCoachAnswerDraft(_ text: String, for id: String) throws {
        guard session.canWrite, text.unicodeScalars.count <= 2000, coachAnswerDrafts.count < 250 || coachAnswerDrafts[id] != nil else { throw APIError.invalidResponse }
        var next = coachAnswerDrafts; next[id] = text
        if let lease = cacheSession() { try contentCache.saveImmediately(JSONEncoder().encode(next), dataset: "coach-answer-drafts", session: lease) }
        coachAnswerDrafts = next
    }
    private func scopeCoach() {
        let scope = session.serverURL + "\u{0}" + (session.user?.id ?? "")
        guard coachOwnerScope != scope else { return }
        continuedCoachAttempts.removeAll()
        coachReadOnlyRecovery = false
        coachEpoch += 1; coachReadID = nil; coachTask?.cancel(); coachTask = nil
        coachSourceNavigation = nil; coachLoaded = false; coach = nil; coachError = nil; coachBusy = false; coachPendingID = nil; coachAction = nil; coachDraft = ""; coachPhoto = nil; coachHydratedGeneration = nil
        coachAnswerDrafts = [:]; coachSpokenPreviews = [:]
        try? SpokenRecordingStore.sweepAbandonedCaptures(in: .temporaryDirectory)
        try? spokenRecordings.sweep()
        try? contentCache.purgeLegacySpokenPreviews()
        if cacheEnabled, let owner = session.user?.id,
           let data = try? contentCache.loadImmediately(dataset: "coach-answer-drafts", server: session.serverURL, owner: owner),
           let saved = try? JSONDecoder().decode([String: String].self, from: data) { coachAnswerDrafts = saved }
        coachOwnerScope = scope
        if cacheEnabled, let owner = session.user?.id,
           let data = try? contentCache.loadImmediately(dataset: "coach-photo-draft", server: session.serverURL, owner: owner),
           let saved = try? JSONDecoder().decode(CoachPhotoCache.self, from: data), saved.kind == "coach-camera-draft-v1", saved.photo.ownerID == owner,
           saved.expiresAt > Date().timeIntervalSince1970, saved.photo.expires > Date() {
            coachDraft = saved.text
            coachPhoto = saved.photo
        }
    }
    private var coachReadOnlyRecovery = false
    func consumeCoachEntryPermission() -> Bool {
        let permitted = !coachReadOnlyRecovery
        coachReadOnlyRecovery = false
        return permitted
    }
    func loadCoach(replacingRead: Bool = false) async {
        try? SpokenRecordingStore.sweepAbandonedCaptures(in: .temporaryDirectory)
        try? spokenRecordings.sweep()
        guard session.phase == .signedIn else { return }
        scopeCoach()
        // A restarted view task owns a fresh read even while its canceled predecessor
        // is unwinding. Request identity fences both completion and deferred release.
        guard !Task.isCancelled, session.phase == .signedIn,
              (coachReadID == nil || replacingRead), !coachBusy else { return }
        let version = session.generation, epoch = coachEpoch, id = UUID()
        coachReadID = id
        defer { if coachReadID == id { coachReadID = nil; coachLoaded = coach != nil } }
        func current() -> Bool { !Task.isCancelled && session.generation == version && coachEpoch == epoch && coachReadID == id && session.phase == .signedIn }
        if coachHydratedGeneration != version, cacheEnabled, let owner = session.user?.id {
            let data = try? await contentCache.load(dataset: "coach", server: session.serverURL, owner: owner)
            guard current() else { return }
            coachHydratedGeneration = version
            if coach == nil, let data { coach = try? JSONDecoder().decode(CoachSnapshot.self, from: data) }
        }
        // Retry identity with a GET before read-only recovery; never infer or
        // weaken write admission. A changed/revoked owner invalidates this read.
        if current(), !session.canWrite {
            // A routine in-flight foreground check is not offline recovery.
            // Preserve its existing entry admission, but consume the task restart
            // caused by a genuine read-only recovery without generating practice.
            if !session.checking || session.isOffline { coachReadOnlyRecovery = true }
            await session.restore()
        }
        guard current(), session.canWrite else { return }
        do {
            let value = try await podcastAPI().coach()
            guard current() else { return }
            coach = value.preservingUnacknowledged(from: coach); coachError = nil
            if let data = try? JSONEncoder().encode(coach) { await persist(data, dataset: "coach") }
        } catch {
            guard current() else { return }
            if !learningFailure(error) { coachError = AppL10n.text((error as? CoachServiceError)?.message ?? "coach.error.unknown") }
        }
    }
    private var coachSeenRequests: Set<String> = []
    func seeCoach(_ turn: CoachTurn) async {
        scopeCoach()
        guard !Task.isCancelled, session.canWrite, !coachBusy, turn.isUnread, let revision = turn.messageVersion, coach?.turns.contains(where: { $0.id == turn.id && $0.messageVersion == revision }) == true, !coachSeenRequests.contains(revision), let client = try? podcastAPI() else { return }
        let generation = session.generation, epoch = coachEpoch, owner = session.user?.id
        coachSeenRequests.insert(revision)
        defer { coachSeenRequests.remove(revision) }
        do {
            _ = try await client.coach(action: CoachAction(action: "seen", text: revision, turnID: turn.id, locale: "en", ownerID: owner))
            guard !Task.isCancelled, generation == session.generation, epoch == coachEpoch, owner == session.user?.id, let index = coach?.turns.firstIndex(where: { $0.id == turn.id && $0.messageVersion == revision }) else { return }
            coach?.turns[index].seenVersion = revision
            if let data = try? JSONEncoder().encode(coach) { await persist(data, dataset: "coach") }
        } catch {
            guard !Task.isCancelled, generation == session.generation, epoch == coachEpoch, owner == session.user?.id else { return }
            _ = learningFailure(error) // Revoked sessions must fail closed even on quiet receipts.
        }
    }
    var coachSourceNavigation: CoachSourceReference?
    private(set) var coachSourceNavigationRevision = 0
    func openCoachOriginal(_ turn: CoachTurn) async {
        guard session.canWrite, !coachBusy, let client = try? podcastAPI() else { return }
        let generation = session.generation
        let owner = session.user?.id
        do {
            let exact = try await client.coachSource(turnID: turn.id)
            guard generation == session.generation, owner == session.user?.id, session.canWrite else { return }
            // Route metadata keeps native navigation on the validated original.
            let route = exact
            if route.sourceFamily == "translation", let id = route.recordID {
                let records = try await api(translation: true).history()
                guard generation == session.generation, owner == session.user?.id,
                      let record = records.first(where: { $0.id == id }) else { throw APIError.invalidResponse }
                openTranslationDiscussion(record)
            }
            if route.sourceFamily == "dictation", let id = route.recordID {
                let record = try await client.dictation(id: id)
                guard generation == session.generation, owner == session.user?.id, session.canWrite,
                      record.id == id else { throw APIError.invalidResponse }
                try hydrateDictations()
                try dictationDrafts.accept(record)
            }
            coachSourceNavigation = route
            coachSourceNavigationRevision += 1
        } catch {
            guard generation == session.generation, owner == session.user?.id else { return }
            if !learningFailure(error) { coachError = AppL10n.text("coach.sourceMissing") }
        }
    }
    func sendCoach(_ action: String, text: String = "", turnID: String = "", expectedAttemptID: String? = nil, preserveDraft: Bool = false, automaticAfter: String? = nil) {
        guard session.canWrite else { return }
        scopeCoach()
        guard session.canWrite, !coachBusy || action == "cancel" else { return }
        let retry: CoachAttempt?
        if action == "recheck" {
            guard let attempt = coach?.turns.first(where: { $0.id == turnID })?.attempt,
                  !attempt.id.isEmpty, attempt.id == expectedAttemptID, attempt.canRecheck else {
                coachError = AppL10n.text("coach.error.conflict")
                return
            }
            retry = attempt
        } else {
            retry = nil
        }
        let requiresForeground = action == "entry" || automaticAfter != nil
        guard !requiresForeground || coachForeground else { return }
        guard let client = try? podcastAPI() else { return }
        let version = session.generation
        coachEpoch += 1
        let epoch = coachEpoch
        coachReadID = nil
        let locale = Locale.preferredLanguages.first?.split(separator: "-").first.map(String.init) ?? "en"
        let input: CoachAction
        var recoveringAssessment = false
        if action == "message", var photo = coachPhoto, let ownerID = session.user?.id {
            do {
                input = try photo.submission(text: text, ownerID: ownerID, locale: ["de", "en", "ru", "es", "fr"].contains(locale) ? locale : "en")
                coachPhoto = photo
            } catch {
                coachError = AppL10n.text("coach.photo.questionChanged")
                return
            }
        } else if let attempt = retry, let saved = attempt.localRequest {
            guard attempt.localRetryAllowed != false, saved.ownerID == nil || saved.ownerID == session.user?.id else {
                coachError = AppL10n.text("coach.error.conflict")
                return
            }
            input = saved
            recoveringAssessment = true
        } else {
            input = CoachAction(action: action, text: text, turnID: turnID, locale: ["de", "en", "ru", "es", "fr"].contains(locale) ? locale : "en", ownerID: session.user?.id, timeZone: action == "entry" ? TimeZone.current.identifier : nil, expectedAttemptID: retry?.id)
        }
        if ["message", "practice", "more", "explain", "progress", "answer", "skip", "recheck"].contains(action) { coachOwnSendRevision += 1 }
        if action == "cancel" { coachTask?.cancel() }
        coachBusy = true; coachError = nil; coachAction = action
        coachPendingID = ["entry", "message", "practice", "more", "explain", "progress", "answer", "recheck"].contains(action) ? input.requestID : nil
        if ["answer", "recheck"].contains(action) { coach = coach?.pendingAssessment(input) }
        coachTask = Task { [self] in
            var continuation: (attemptID: String, turnID: String)?
            defer {
                if epoch == coachEpoch {
                    coachBusy = false; coachPendingID = nil; coachAction = nil; coachTask = nil
                    if let continuation, version == session.generation, coachForeground, session.canWrite, !Task.isCancelled {
                        sendCoach("more", turnID: continuation.turnID, automaticAfter: continuation.attemptID)
                    }
                }
            }
            do {
                if ["answer", "recheck"].contains(action), cacheEnabled {
                    guard let snapshot = coach, let lease = cacheSession() else {
                        coachError = AppL10n.text("coach.error.storage")
                        return
                    }
                    do {
                        let data = try JSONEncoder().encode(snapshot)
                        cacheRevision += 1
                        let revision = cacheRevision
                        try await contentCache.save(data, dataset: "coach", session: lease, revision: revision)
                    } catch {
                        guard !Task.isCancelled, version == session.generation, epoch == coachEpoch else { return }
                        coachError = AppL10n.text("coach.error.storage")
                        return
                    }
                }
                guard !Task.isCancelled, version == session.generation, epoch == coachEpoch, session.canWrite, !requiresForeground || coachForeground else { return }
                if let automaticAfter, !continuedCoachAttempts.insert(automaticAfter).inserted { return }
                if input.image != nil {
                    try persistCoachPhoto()
                    expireCoachPhotos()
                    guard let photo = coachPhoto, photo.requestID == input.requestID,
                          photo.ownerID == session.user?.id, Date() < photo.expires,
                          photo.data.base64EncodedString() == input.image else { return }
                }
                let value = try await client.coach(action: input)
                guard !Task.isCancelled, version == session.generation, epoch == coachEpoch, session.phase == .signedIn else { return }
                // Match only this explicit assessment acknowledgement. Reads, local
                // receipt recovery, history reveals and late/background responses stay silent.
                if ["answer", "recheck"].contains(action), !recoveringAssessment, coachForeground,
                   let attempt = value.turns.first(where: { $0.id == turnID })?.attempt,
                   attempt.id == input.requestID, attempt.assessmentState == "completed", !attempt.excluded,
                   let verdict = attempt.assessment?.verdict, ["correct", "incorrect", "partially_correct"].contains(verdict) {
                    coachAssessmentHaptic(verdict == "correct" ? "correct" : "wrong")
                }
                coach = action == "reset" ? value : value.preservingUnacknowledged(from: coach, removing: action == "cancel" ? turnID : nil)
                coachLoaded = true
                if action == "message", !preserveDraft, coachDraft == text,
                   (input.image == nil && coachPhoto == nil || coachPhoto?.requestID == input.requestID) {
                    coachDraft = ""; if input.image != nil { coachPhoto = nil }
                }
                if let data = try? JSONEncoder().encode(coach) { await persist(data, dataset: "coach") }
                if action != "recheck", let next = coach?.continuation(after: input),
                   !continuedCoachAttempts.contains(next.attemptID) {
                    continuation = next
                }
            } catch {
                guard !Task.isCancelled, version == session.generation, epoch == coachEpoch, session.phase == .signedIn else { return }
                // A definitive rejection cannot own a pending receipt. Keep uncertain
                // transport failures and recovery of earlier requests separate.
                if let retry, !recoveringAssessment, (error as? CoachServiceError)?.status == 409,
                   var restored = coach,
                   let index = restored.turns.firstIndex(where: { $0.id == turnID }),
                   restored.turns[index].attempt?.id == input.requestID {
                    restored.turns[index].attempt = retry
                    coach = restored
                    coachError = AppL10n.text("coach.error.conflict")
                    if let data = try? JSONEncoder().encode(restored) { await persist(data, dataset: "coach") }
                    guard !Task.isCancelled, version == session.generation, epoch == coachEpoch, session.canWrite else { return }
                    do {
                        let latest = try await client.coach()
                        guard !Task.isCancelled, version == session.generation, epoch == coachEpoch, session.canWrite else { return }
                        coach = latest.preservingUnacknowledged(from: restored)
                        if let data = try? JSONEncoder().encode(coach) { await persist(data, dataset: "coach") }
                    } catch {
                        if version == session.generation, epoch == coachEpoch { _ = learningFailure(error) }
                    }
                    return
                }
                if !learningFailure(error) { coachError = AppL10n.text((error as? CoachServiceError)?.message ?? "coach.error.unknown") }
            }
        }
    }
    private var episodeContentEpoch = UUID()
    private(set) var episodeLearning: [String: EpisodeLearning] = [:]
    private(set) var passageFailureEvents: [String: UUID] = [:]
    private(set) var passageErrors: [String: String] = [:]
    private(set) var passageWrites: [String: UUID] = [:]
    private var passageReads: [String: UUID] = [:]
    func loadPassageGroups(_ job: PodcastJob) async {
        guard session.phase == .signedIn, passageReads[job.id] == nil, passageWrites[job.id] == nil else { return }
        let requirePresent = podcasts.jobs.contains { $0.id == job.id }
        let version = session.generation, request = UUID()
        passageReads[job.id] = request
        defer { if passageReads[job.id] == request { passageReads[job.id] = nil } }
        func current() -> Bool { !Task.isCancelled && session.generation == version && session.phase == .signedIn && passageReads[job.id] == request && sameEpisodeSource(job, requirePresent: requirePresent) }
        await hydrateLearning()
        guard current(), session.canWrite, let owner = session.user?.id else { return }
        do {
            let value = try await podcastAPI().passageGroups(id: job.id, owner: owner)
            guard current(), passageWrites[job.id] == nil else { return }
            applyPassageGroups(value, job: job)
            passageErrors[job.id] = nil
            await persistLearning()
        } catch {
            // Superseding/canceling a read only discards content, not same-session revocation.
            if session.generation == version, session.phase == .signedIn, case APIError.http(401) = error {
                _ = learningFailure(error); return
            }
            guard current() else { return }
            if !learningFailure(error) {
                passageFailureEvents[job.id] = UUID()
                passageErrors[job.id] = AppL10n.text("episode.load.error")
            }
        }
    }
    private func sameEpisodeSource(_ job: PodcastJob, requirePresent: Bool = false) -> Bool {
        guard let current = podcasts.jobs.first(where: { $0.id == job.id }) else { return !requirePresent }
        return current.sourceVersion == job.sourceVersion && current.segmentationVersion == job.segmentationVersion &&
            current.sourceLanguage == job.sourceLanguage && current.targetLanguage == job.targetLanguage &&
            current.segments.count == job.segments.count && zip(current.segments, job.segments).allSatisfy {
                Array($0.text.utf16) == Array($1.text.utf16) && $0.start == $1.start && $0.end == $1.end && $0.canonicalID == $1.canonicalID
            } && current.readingUnits.map(\.id) == job.readingUnits.map(\.id)
    }
    func captureEpisodeVocabulary(_ job: PodcastJob, unit: TranscriptUnit, segment: Int, term: String, range: NSRange?) -> EpisodeVocabularyDraft {
        EpisodeVocabularyDraft(job: job, unit: unit, segment: segment, term: term, range: range,
                               owner: session.user?.id, generation: session.generation,
                               contentEpoch: episodeContentEpoch, requirePresent: podcasts.jobs.contains { $0.id == job.id })
    }
    func saveEpisodeVocabulary(_ draft: EpisodeVocabularyDraft, term: String) async -> Bool {
        guard draft.owner != nil, draft.owner == session.user?.id,
              draft.generation == session.generation, draft.contentEpoch == episodeContentEpoch,
              sameEpisodeSource(draft.job, requirePresent: draft.requirePresent) else { return false }
        return await saveEpisodeVocabulary(draft.job, unit: draft.unit, segment: draft.segment, term: term, range: draft.range, translated: false)
    }
    func saveEpisodeVocabulary(_ job: PodcastJob, unit: TranscriptUnit, segment: Int, term: String, range: NSRange?, translated: Bool) async -> Bool {
        guard !Task.isCancelled, session.canWrite, sameEpisodeSource(job), let owner = session.user?.id else { return false }
        let requirePresent = podcasts.jobs.contains { $0.id == job.id }
        let contentEpoch = episodeContentEpoch
        let generation = session.generation
        do {
            let api = try podcastAPI()
            let request = try api.vocabularySaveRequest(job: job, unit: unit, segment: segment, term: term, range: range, translated: translated)
            let saved = try await api.saveVocabulary(request, owner: owner)
            guard !Task.isCancelled, generation == session.generation, contentEpoch == episodeContentEpoch, session.phase == .signedIn, sameEpisodeSource(job, requirePresent: requirePresent) else { return false }
            var value = episodeLearning[job.id] ?? EpisodeLearning()
            value.vocabulary = (value.vocabulary ?? []).filter { $0.id != saved.id } + [saved]
            episodeLearning[job.id] = value
            await persistLearning()
            return true
        } catch {
            if generation == session.generation, session.phase == .signedIn { _ = learningFailure(error) }
            return false
        }
    }
    func setPassage(_ job: PodcastJob, index: Int, favorite: Bool) async {
        guard job.annotationReady, job.segments.indices.contains(index) else { return }
        await writeEpisodeLearning(job, index: index, favorite: favorite)
    }
    func markEpisodeStudied(_ job: PodcastJob) async {
        guard job.annotationReady, job.state == "completed", !job.segments.isEmpty,
              episodeLearning[job.id]?.passageGroups?.studiedAt == nil else { return }
        await writeEpisodeLearning(job, index: nil, favorite: false)
    }
    private func writeEpisodeLearning(_ job: PodcastJob, index: Int?, favorite: Bool) async {
        guard !Task.isCancelled, session.canWrite, passageWrites[job.id] == nil,
              episodeLearning[job.id]?.passageGroups != nil, let owner = session.user?.id else { return }
        let requirePresent = podcasts.jobs.contains { $0.id == job.id }
        let version = session.generation, request = UUID()
        passageWrites[job.id] = request
        passageReads[job.id] = nil // An older read cannot undo an acknowledged mutation.
        passageErrors[job.id] = nil
        defer { if passageWrites[job.id] == request { passageWrites[job.id] = nil } }
        func current() -> Bool { !Task.isCancelled && session.generation == version && session.phase == .signedIn && passageWrites[job.id] == request && sameEpisodeSource(job, requirePresent: requirePresent) }
        var acknowledged = false
        do {
            let value: PassageGroups
            if let index {
                guard job.annotationReady, let unit = job.readingUnits.first(where: { $0.segmentIDs.contains(index) }) else { return }
                if job.transcriptUnits != nil {
                    value = try await podcastAPI().setTranscriptUnit(id: job.id, unit: unit, favorite: favorite, owner: owner)
                } else {
                    guard job.sourceVersion == nil || job.sourceVersion == "", unit.segmentIDs.count == 1 else { return }
                    value = try await podcastAPI().setPassage(id: job.id, segment: index, favorite: favorite, owner: owner)
                }
            } else {
                value = try await podcastAPI().markStudied(id: job.id, owner: owner)
            }
            guard current() else { return }
            applyPassageGroups(value, job: job)
            acknowledged = true
            // Persist the acknowledged snapshot through the existing revocable owner lease.
            // Busy lasts through disk durability; unlike routine refresh, surface cache failure.
            if let lease = cacheSession() {
                let data = try JSONEncoder().encode(LearningSnapshot(episodes: episodeLearning, profiles: learningProfiles))
                cacheRevision += 1
                try await contentCache.save(data, dataset: "learning", session: lease, revision: cacheRevision)
            }
            if index != nil, job.transcriptUnits != nil {
                // The receipt is already durable. A GET failure must retain it.
                let refreshed = try await podcastAPI().passageGroups(id: job.id, owner: owner)
                guard current() else { return }
                applyPassageGroups(refreshed, job: job)
                await persistLearning()
            }
        } catch {
            if session.generation == version, session.phase == .signedIn, case APIError.http(401) = error {
                _ = learningFailure(error); return
            }
            guard current() else { return }
            if !learningFailure(error) {
                passageFailureEvents[job.id] = UUID()
                passageErrors[job.id] = AppL10n.text(acknowledged ? "episode.passage.refresh.error" : "episode.passage.save.error")
            }
        }
    }
    private func applyPassageGroups(_ groups: PassageGroups, job: PodcastJob) {
        guard groups.jobID == job.id, groups.favoriteSegmentIDs.allSatisfy(job.segments.indices.contains) else { return }
        var value = episodeLearning[job.id] ?? EpisodeLearning()
        guard groups.revision >= (value.passageGroups?.revision ?? 0) else { return }
        value.passageGroups = groups
        episodeLearning[job.id] = value
    }
    private(set) var learningFailureEvents: [String: UUID] = [:]
    private(set) var learningErrors: [String: String] = [:]
    private(set) var learningProfiles: [String: LearningProfile] = [:]
    private var learningRequests: [String: UUID] = [:]
    private var profileRequests: [String: UUID] = [:]
    private var profileWrites: Set<String> = []

    private struct LearningSnapshot: Codable {
        var episodes: [String: EpisodeLearning]
        var profiles: [String: LearningProfile]
    }
    private var learningHydratedGeneration: Int?
    private func hydrateLearning() async {
        let version = session.generation
        guard learningHydratedGeneration != version, cacheEnabled, session.phase == .signedIn, let owner = session.user?.id else { return }
        let data = try? await contentCache.load(dataset: "learning", server: session.serverURL, owner: owner)
        guard !Task.isCancelled, version == session.generation, session.phase == .signedIn, learningHydratedGeneration != version else { return }
        learningHydratedGeneration = version
        if let data, let saved = try? JSONDecoder().decode(LearningSnapshot.self, from: data) {
            episodeLearning.merge(saved.episodes) { current, _ in current }
            learningProfiles.merge(saved.profiles) { current, _ in current }
        }
    }
    private func persistLearning() async {
        guard let data = try? JSONEncoder().encode(LearningSnapshot(episodes: episodeLearning, profiles: learningProfiles)) else { return }
        await persist(data, dataset: "learning")
    }
    @MainActor final class SummaryConsent {
        fileprivate let offer: SummaryRetryOffer
        fileprivate let job: PodcastJob
        fileprivate let generation: Int
        fileprivate let epoch: UUID
        fileprivate var used = false
        fileprivate init(_ offer: SummaryRetryOffer, _ job: PodcastJob, _ generation: Int, _ epoch: UUID) {
            self.offer = offer; self.job = job; self.generation = generation; self.epoch = epoch
        }
    }
    private var summaryRetries = Set<String>()
    private func currentSummaryRetry(_ job: PodcastJob, _ generation: Int, _ epoch: UUID) -> Bool {
        !Task.isCancelled && session.canWrite && session.generation == generation && episodeContentEpoch == epoch &&
        job.summaryRetryKind != nil && podcasts.jobs.first(where: { $0.id == job.id })?.summaryRetryKind == job.summaryRetryKind &&
        sameEpisodeSource(job, requirePresent: true)
    }
    func summaryConsent(_ job: PodcastJob) async throws -> SummaryConsent? {
        let generation = session.generation, epoch = episodeContentEpoch
        guard currentSummaryRetry(job, generation, epoch), !summaryRetries.contains(job.id) else { return nil }
        do {
            guard let offer = try await podcastAPI().summaryRetryOffer(id: job.id), offer.kind == job.summaryRetryKind,
                  currentSummaryRetry(job, generation, epoch), !summaryRetries.contains(job.id) else { return nil }
            return SummaryConsent(offer, job, generation, epoch)
        } catch {
            if session.generation == generation, case APIError.http(401) = error { _ = learningFailure(error) }
            throw error
        }
    }
    func confirmSummary(_ consent: SummaryConsent) async {
        let job = consent.job
        guard !consent.used else { return }
        consent.used = true
        guard currentSummaryRetry(job, consent.generation, consent.epoch), summaryRetries.insert(job.id).inserted else { return }
        defer { if episodeContentEpoch == consent.epoch { summaryRetries.remove(job.id) } }
        do {
            try await podcastAPI().confirmSummaryRetry(consent.offer)
        } catch {
            if session.generation == consent.generation, case APIError.http(401) = error {
                _ = learningFailure(error); return
            }
        }
        // Acceptance may have raced a lost reply. Only read durable state, never replay the POST.
        guard session.generation == consent.generation, episodeContentEpoch == consent.epoch else { return }
        podcasts.invalidateRead()
        await refreshPodcasts()
    }
    func createEpisodeSummary(_ job: PodcastJob) async {
        guard session.canWrite, learningRequests[job.id] == nil else { return }
        let version = session.generation
        let request = UUID()
        learningRequests[job.id] = request
        defer { if learningRequests[job.id] == request { learningRequests[job.id] = nil } }
        func current() -> Bool { !Task.isCancelled && session.generation == version && session.canWrite && learningRequests[job.id] == request }
        do {
            let client = try podcastAPI()
            _ = try await client.createSummary(id: job.id)
            guard current() else { return }
            // Read back the accepted durable job; never infer completion from POST.
            await refreshPodcasts()
        } catch {
            // A superseded/cancelled request cannot publish content, but an actual
            // same-owner 401 must still revoke credentials after readiness loss.
            if session.generation == version, session.phase == .signedIn, case APIError.http(401) = error {
                _ = learningFailure(error); return
            }
            guard current() else { return }
            if !learningFailure(error) {
                learningFailureEvents[job.id] = UUID()
                learningErrors[job.id] = AppL10n.text("episode.summary.attention")
            }
        }
    }
    func loadEpisodeLearning(_ job: PodcastJob) async {
        guard session.phase == .signedIn, learningRequests[job.id] == nil else { return }
        let version = session.generation
        let request = UUID()
        learningRequests[job.id] = request
        defer { if learningRequests[job.id] == request { learningRequests[job.id] = nil } }
        func current() -> Bool { !Task.isCancelled && session.generation == version && session.phase == .signedIn && learningRequests[job.id] == request }
        await hydrateLearning()
        guard current(), session.canWrite, let client = try? podcastAPI() else { return }
        learningErrors[job.id] = nil
        // Each stored dataset succeeds or fails independently. GET never generates analysis.
        async let analysis: Void = loadSavedAnalysis()
        async let vocabulary: Void = loadSavedVocabulary()
        _ = await (analysis, vocabulary)

        func loadSavedAnalysis() async {
            let result = await captureLearning { try await client.analysis(id: job.id) }
            guard current() else { return }
            switch result {
            case .success(let saved):
                var value = episodeLearning[job.id] ?? EpisodeLearning()
                value.analysis = saved
                episodeLearning[job.id] = value
                await persistLearning()
            case .failure(let error):
                if !learningFailure(error) {
                    learningFailureEvents[job.id] = UUID()
                    learningErrors[job.id] = AppL10n.text("episode.load.error")
                }
            }
        }
        func loadSavedVocabulary() async {
            let result = await captureLearning { try await client.vocabulary(id: job.id, language: job.sourceLanguage) }
            guard current() else { return }
            switch result {
            case .success(let saved):
                var value = episodeLearning[job.id] ?? EpisodeLearning()
                value.vocabulary = saved
                episodeLearning[job.id] = value
                await persistLearning()
            case .failure(let error):
                if !learningFailure(error) {
                    learningFailureEvents[job.id] = UUID()
                    learningErrors[job.id] = AppL10n.text("episode.load.error")
                }
            }
        }
    }
    func loadLearningProfile(_ language: String, assessment: String? = nil) async {
        guard session.phase == .signedIn, !profileWrites.contains(language) else { return }
        if assessment == nil, profileRequests[language] != nil { return }
        let version = session.generation
        let request = UUID()
        profileRequests[language] = request
        if assessment != nil { profileWrites.insert(language) }
        defer {
            if profileRequests[language] == request {
                profileRequests[language] = nil
                profileWrites.remove(language)
            }
        }
        func current() -> Bool { !Task.isCancelled && session.generation == version && session.phase == .signedIn && profileRequests[language] == request }
        await hydrateLearning()
        guard current(), session.canWrite else { return }
        learningErrors["profile-" + language] = nil
        do {
            let client = try podcastAPI()
            let response = try await client.profile(language: language, assessment: assessment)
            guard current() else { return }
            // Read the exact saved target back after an explicit assessment, not ordinary GETs.
            let saved = assessment == nil ? response : try await client.profile(language: language)
            guard current() else { return }
            learningProfiles[language] = saved
            await persistLearning()
        } catch {
            guard current() else { return }
            if learningFailure(error) { return }
            learningErrors["profile-" + language] = AppL10n.text("episode.load.error")
        }
    }
    private nonisolated func captureLearning<T: Sendable>(_ operation: @Sendable () async throws -> T) async -> Result<T, Error> {
        do { return .success(try await operation()) } catch { return .failure(error) }
    }
    private func learningFailure(_ error: Error) -> Bool {
        if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent(); return true }
        session.recordNetworkFailure(error)
        return false
    }
    private var cacheLease: ContentCacheSession?
    private var cacheGeneration: Int?
    private var cacheRevision = 0
    private var hydratedGeneration: Int?
    private func cacheSession() -> ContentCacheSession? {
        guard cacheEnabled, session.phase == .signedIn, let owner = session.user?.id else { return nil }
        if cacheGeneration != session.generation {
            cacheLease?.invalidate()
            cacheLease = contentCache.openSession(server: session.serverURL, owner: owner)
            cacheGeneration = session.generation; cacheRevision = 0
        }
        return cacheLease
    }
    private var cacheEnabled: Bool {
        #if targetEnvironment(simulator)
        return fixtureTransport == nil || ProcessInfo.processInfo.environment["KM_SIMULATOR_CACHE_NAMESPACE"].flatMap(UUID.init(uuidString:)) != nil
        #else
        return true
        #endif
    }
    private var contentCache = ContentCache()
    private var injectedPodcastClient: PodcastAPI?
    private struct PodcastSnapshot: Codable { let jobs: [PodcastJob]; let subscriptions: [PodcastSubscription] }
    func warmData() async {
        #if targetEnvironment(simulator)
        let traceID = UUID().uuidString
        SubscriptionTrace.event("warm-start id=\(traceID) generation=\(session.generation) writable=\(session.canWrite)")
        defer { SubscriptionTrace.event("warm-end id=\(traceID) cancelled=\(Task.isCancelled) writable=\(session.canWrite) podcast=\(podcasts.phase)") }
        #endif
        guard session.phase == .signedIn else { return }
        let version = session.generation
        let snapshot = historyState.snapshot()
        _ = cacheSession()
        if hydratedGeneration != version, cacheEnabled, let owner = session.user?.id {
            let server = session.serverURL
            let historyData = try? await contentCache.load(dataset: "history", server: server, owner: owner)
            let podcastData = try? await contentCache.load(dataset: "podcasts", server: server, owner: owner)
            guard !Task.isCancelled, session.generation == version, session.phase == .signedIn else { return }
            hydratedGeneration = version
            if let historyData, let records = try? JSONDecoder().decode([TranslationRecord].self, from: historyData) { historyState.apply(records, since: snapshot); historyPhase = .loaded }
            if podcasts.phase == .idle, podcasts.jobs.isEmpty, let podcastData, let snapshot = try? JSONDecoder().decode(PodcastSnapshot.self, from: podcastData) { podcasts.jobs = snapshot.jobs; podcasts.subscriptions = snapshot.subscriptions; podcasts.phase = .loaded }
        }
        guard session.canWrite else { return }
        #if targetEnvironment(simulator)
        SubscriptionTrace.event("warm-network id=\(traceID) cancelled=\(Task.isCancelled)")
        #endif
        async let translator: () = refreshTranslator()
        async let podcast: () = refreshPodcasts()
        _ = await (translator, podcast)
    }
    // Discussion state is owner-bound and independent of provider-status reads.
    var discussionPresented = false
    private var discussionID: String?
    private var discussionDrafts: [String: TranslationDiscussionDraft] = [:]
    private var discussionHydratedGeneration: Int?
    private var followupEpoch = 0
    private var selectionEditEpoch = 0
    private var selectionCapture: (generation: Int, epoch: Int, history: String, turns: Int, source: String, translation: String, selection: TranslationSelection)?
    private var selectionProposalEpochs: [String: Int] = [:]
    var selectionContext: TranslationSelection? { selectionCapture?.selection }
    var selectionQuestion: String {
        get { discussionID.flatMap { discussionDrafts[$0]?.selectionQuestion } ?? "" }
        set {
            guard let id = discussionID else { return }
            var entry = discussionDrafts[id] ?? TranslationDiscussionDraft()
            entry.selectionQuestion = newValue; discussionDrafts[id] = entry
            _ = persistTranslationDiscussions()
        }
    }
    func invalidateTranslationSelection() { selectionEditEpoch += 1; selectionCapture = nil }
    func openTranslationSelection(_ record: TranslationRecord, start: Int, end: Int) {
        guard !followupPending, session.canWrite else { return }
        openTranslationDiscussion(record)
        guard discussionID == record.id, let selection = TranslationSelection(start: start, end: end, source: discussionSource, translation: discussionTranslation) else { return }
        selectionCapture = (session.generation, selectionEditEpoch, record.id, record.followups.count, discussionSource, discussionTranslation, selection)
    }
    @discardableResult func beginSelectionFollowup(locale: String) -> Task<Void, Never>? {
        guard let capture = selectionCapture, capture.generation == session.generation, capture.epoch == selectionEditEpoch,
              capture.history == discussionID, capture.turns == discussionRecord?.followups.count,
              Array(capture.source.utf16) == Array(discussionSource.utf16), Array(capture.translation.utf16) == Array(discussionTranslation.utf16) else { return nil }
        return beginTranslationFollowup(locale: locale, selection: capture.selection)
    }
    func canApplyTranslationProposal(_ turn: TranslationFollowup) -> Bool {
        guard !followupPending, session.canWrite, discussionRecord?.followups.contains(where: { $0.id == turn.id }) == true else { return false }
        guard turn.selection != nil else { return true }
        return selectionProposalEpochs[turn.id] == selectionEditEpoch && Array((turn.currentSource ?? "").utf16) == Array(discussionSource.utf16) && Array((turn.currentTranslation ?? "").utf16) == Array(discussionTranslation.utf16)
    }
    private var followupTask: Task<Void, Never>?
    private(set) var followupPending = false
    private(set) var followupError: String?
    private(set) var appliedProposalID: String?
    private var localTranslation: (id: String, source: String, text: String)?
    // The result owns its source. Editing/clearing the composer never changes it.
    var discussionSource: String {
        guard let record = discussionRecord else { return "" }
        if let localTranslation, localTranslation.id == record.id { return localTranslation.source }
        return record.text
    }
    var discussionTranslation: String {
        guard let record = discussionRecord else { return "" }
        if let localTranslation, localTranslation.id == record.id { return localTranslation.text }
        return record.translation
    }
    var displayedTranslation: String {
        if let localTranslation, localTranslation.id == result?.id { return localTranslation.text }
        return result?.translation ?? ""
    }
    var discussionRecord: TranslationRecord? {
        guard session.phase == .signedIn, let id = discussionID else { return nil }
        return history.first { $0.id == id }
    }
    var followupQuestion: String {
        get { discussionID.flatMap { discussionDrafts[$0]?.question } ?? "" }
        set {
            guard let id = discussionID else { return }
            var entry = discussionDrafts[id] ?? TranslationDiscussionDraft()
            entry.question = newValue; discussionDrafts[id] = entry; followupError = nil
            // Disk-only draft preservation. Typing never starts inference.
            _ = persistTranslationDiscussions()
        }
    }
    func openTranslationDiscussion(_ record: TranslationRecord) {
        guard session.phase == .signedIn, history.contains(where: { $0.id == record.id }) else { return }
        invalidateTranslationSelection()
        if discussionID != record.id { closeTranslationDiscussion() }
        for turn in record.followups { selectionProposalEpochs[turn.id] = selectionEditEpoch }
        discussionID = record.id; discussionPresented = true; followupError = nil; appliedProposalID = nil
    }
    func closeTranslationDiscussion() {
        invalidateTranslationSelection()
        followupEpoch += 1; followupTask?.cancel(); followupTask = nil
        followupPending = false; discussionPresented = false
    }
    func loadTranslationDiscussions() async {
        let version = session.generation
        guard discussionHydratedGeneration != version, session.phase == .signedIn, cacheEnabled, let owner = session.user?.id else { return }
        let data = try? await contentCache.load(dataset: "translation-discussions", server: session.serverURL, owner: owner)
        guard version == session.generation, session.phase == .signedIn else { return }
        if let data, let saved = try? JSONDecoder().decode([String: TranslationDiscussionDraft].self, from: data) {
            discussionDrafts.merge(saved) { current, _ in current }
        }
        discussionHydratedGeneration = version
    }
    @discardableResult private func persistTranslationDiscussions() -> Task<Bool, Never> {
        guard let lease = cacheSession() else { return Task { !self.cacheEnabled } }
        cacheRevision += 1
        let revision = cacheRevision, snapshot = discussionDrafts, cache = contentCache
        return Task {
            do {
                let data = try await Task.detached { try JSONEncoder().encode(snapshot) }.value
                try await cache.save(data, dataset: "translation-discussions", session: lease, revision: revision); return true
            }
            catch { return false }
        }
    }
    @discardableResult func beginTranslationFollowup(locale: String, selection: TranslationSelection? = nil) -> Task<Void, Never>? {
        guard !followupPending, session.canWrite, let owner = session.user?.id, let record = discussionRecord,
              !historyBusy(record.id), record.followups.count < 6 else { return nil }
        let question = selection == nil ? followupQuestion : selectionQuestion
        let candidate = TranslationFollowupInput(historyID: record.id, question: question, locale: locale, expectedTurns: record.followups.count, currentSource: discussionSource, currentTranslation: discussionTranslation, selection: selection)
        guard candidate.isValid else { followupError = "followup.draftLimit"; return nil }
        let version = session.generation, epoch = followupEpoch, editEpoch = selectionEditEpoch
        followupPending = true; followupError = nil
        let task = Task { [self] in
            @MainActor func current() -> Bool { !Task.isCancelled && version == session.generation && epoch == followupEpoch && session.phase == .signedIn && owner == session.user?.id && discussionID == record.id && history.contains(where: { $0.id == record.id }) }
            defer { if epoch == followupEpoch { followupPending = false; followupTask = nil } }
            await loadTranslationDiscussions()
            guard current() else { return }
            // A retained request is retried exactly, even if the working pair changed.
            // Editing the question explicitly authorizes a distinct new question.
            let prior = selection == nil ? discussionDrafts[record.id]?.request : discussionDrafts[record.id]?.selectionRequest
            let sameSelection = prior?.matchesSelectionContext(candidate) == true
            let request = prior?.question.utf16.elementsEqual(question.utf16) == true && (selection == nil || sameSelection) ? prior! : candidate
            var entry = discussionDrafts[record.id] ?? TranslationDiscussionDraft()
            if selection == nil { entry.question = question; entry.request = request }
            else { entry.selectionQuestion = question; entry.selectionRequest = request }
            discussionDrafts[record.id] = entry
            guard await persistTranslationDiscussions().value else { if current() { followupError = "followup.storage" }; return }
            guard current(), session.canWrite else { return }
            do {
                let updated = try await api().translationFollowup(request, original: record, owner: owner)
                guard current() else { return }
                historyState.insert(updated)
                if selection != nil { selectionProposalEpochs[request.requestID] = editEpoch }
                if result?.id == record.id { result = updated }
                if selection == nil {
                    if discussionDrafts[record.id]?.question == question { discussionDrafts[record.id]?.question = "" }
                    discussionDrafts[record.id]?.request = nil
                } else {
                    discussionDrafts[record.id]?.selectionQuestion = nil; discussionDrafts[record.id]?.selectionRequest = nil
                    selectionCapture = nil
                }
                await persistHistory()
                guard current() else { return }
                _ = await persistTranslationDiscussions().value
            } catch {
                guard current() else { return }
                if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent(); return }
                session.recordNetworkFailure(error)
                switch error {
                case APIError.http(429): followupError = "followup.quota"
                case APIError.http(409): followupError = "followup.conflict"
                case APIError.http(404): followupError = "followup.deleted"
                default: followupError = "followup.error"
                }
            }
        }
        followupTask = task
        return task
    }
    func applyTranslationProposal(_ turn: TranslationFollowup) {
        guard canApplyTranslationProposal(turn), let record = discussionRecord,
              let saved = record.followups.first(where: { $0.id == turn.id }), let translation = saved.revisedText else { return }
        // A proposal is always an atomic pair, including legacy translation-only turns.
        invalidateTranslationSelection()
        loadTranslationOutbox()
        composerRevision += 1
        outbox.draft = saved.proposalSource(original: record.text)
        outbox.draftOrigin = .appliedProposal
        _ = saveTranslationOutbox()
        result = record
        localTranslation = (record.id, draft, translation)
        if let value = TranslationDirection.allCases.first(where: { $0.source == record.sourceLanguage && $0.target == record.targetLanguage }) { direction = value }
        appliedProposalID = turn.id
    }
    private(set) var input = ""
    private(set) var result: TranslationRecord?
    private(set) var historyState = HistoryState()
    var history: [TranslationRecord] { historyState.records }
    private(set) var historyErrors: [String: String] = [:]
    private var historyTasks: [String: Task<Void, Never>] = [:]
    func historyBusy(_ id: String) -> Bool { historyState.isMutating(id) || historyTasks[id] != nil }
    func deleteHistory(_ item: TranslationRecord) { mutateHistory(item, favorite: nil) }
    func toggleHistoryFavorite(_ item: TranslationRecord) { mutateHistory(item, favorite: !item.favorite) }
    private func mutateHistory(_ item: TranslationRecord, favorite: Bool?) {
        guard session.canWrite, !historyBusy(item.id), let mutation = historyState.beginMutation(id: item.id) else { return }
        let version = session.generation
        historyErrors[item.id] = nil
        historyTasks[item.id] = Task { [self] in
            defer {
                if version == session.generation {
                    historyState.failMutation(mutation)
                    historyTasks[item.id] = nil
                }
            }
            do {
                let client = try api()
                if let favorite {
                    let updated = try await client.setHistoryFavorite(id: item.id, favorite: favorite)
                    guard !Task.isCancelled, version == session.generation, session.phase == .signedIn else { return }
                    historyState.completeUpdate(updated, mutation: mutation)
                    if result?.id == item.id { result = updated }
                } else {
                    try await client.deleteHistory(id: item.id)
                    guard !Task.isCancelled, version == session.generation, session.phase == .signedIn else { return }
                    historyState.completeDeletion(mutation)
                    if discussionID == item.id { closeTranslationDiscussion(); discussionID = nil }
                    discussionDrafts[item.id] = nil
                    _ = persistTranslationDiscussions()
                    // Current translation and draft intentionally remain readable after history deletion.
                }
                await persistHistory()
            } catch {
                guard !Task.isCancelled, version == session.generation, session.phase == .signedIn else { return }
                if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent(); return }
                session.recordNetworkFailure(error)
                historyErrors[item.id] = Self.connectionError(error)
            }
        }
    }
    private(set) var outbox = TranslationOutbox()
    private var outboxStore = TranslationOutboxStore()
    private var outboxLease = TranslationOutboxLease()
    private var outboxRevision = 0
    // A generation change is not a new owner for the unassigned editor. Retain
    // its newest snapshot while asynchronous disk writes are fenced/replaced.
    private var unassignedOutbox: (origin: String, value: TranslationOutbox)?
    private func retainUnassignedOutbox() {
        if let scope = outboxScope, scope.owner == nil, scope.origin == session.serverURL {
            unassignedOutbox = outboxLoadingFailed ? nil : (scope.origin, outbox)
        } else if unassignedOutbox?.origin != session.serverURL {
            unassignedOutbox = nil
        }
    }
    private var outboxScope: (origin: String, owner: String?, generation: Int)?
    // Purge target only; never used to load, authorize, or send content.
    private var invalidatedOutboxOwner: (origin: String, owner: String)?
    private var outboxLoadingFailed = false
    private(set) var outboxStorageError = false
    private var translationTask: Task<Void, Never>?
    private var translationEpoch = 0
    var translationForeground = true
    private(set) var translationSending = false
    private var translationAcceptance: UUID?
    var translationPending: Bool { translationAcceptance != nil || translationSending }
    var translationSubmitPending: Bool {
        translationAcceptance != nil || outbox.items.contains {
            $0.state == .sending && $0.text == draft && $0.direction == direction && $0.instructions == translationInstruction
        }
    }
    // Fence edits between synchronous acceptance and the enqueue task, even
    // when the user types back to the same source, direction or style.
    private var composerRevision = 0
    private func changedTranslationOptions() {
        composerRevision += 1
        if !outbox.hasCompletedSource { outbox.draftOrigin = nil }
    }
    var draft: String {
        get { outbox.draft }
        set {
            invalidateTranslationSelection(); loadTranslationOutbox()
            composerRevision += 1
            outbox.draft = newValue
            _ = saveTranslationOutbox()
        }
    }
    var direction: TranslationDirection {
        get { outbox.direction }
        set {
            invalidateTranslationSelection(); loadTranslationOutbox()
            if outbox.direction != newValue { changedTranslationOptions() }
            outbox.direction = newValue
            _ = saveTranslationOutbox()
        }
    }
    func loadTranslationOutbox() {
        let owner = session.phase == .signedIn ? session.user?.id : nil
        if let scope = outboxScope, scope.origin == session.serverURL, scope.owner == owner, scope.generation == session.generation { return }
        retainUnassignedOutbox()
        translationEpoch += 1; translationTask?.cancel(); translationTask = nil; translationSending = false
        checkingTranslations.removeAll(); translationCheckNotices.removeAll()
        outboxLease.invalidate(); outboxLease = TranslationOutboxLease(); outboxRevision = 0
        outboxScope = (session.serverURL, owner, session.generation)
        outboxLoadingFailed = false
        if owner == nil, let retained = unassignedOutbox, retained.origin == session.serverURL {
            outbox = retained.value
            _ = saveTranslationOutbox()
            return
        }
        do { outbox = try outboxStore.load(origin: session.serverURL, owner: owner); outboxStorageError = false }
        catch { outbox = TranslationOutbox(); outboxLoadingFailed = true; outboxStorageError = true }
    }
    @discardableResult private func saveTranslationOutbox() -> Bool {
        // Editing remains synchronous in memory; encoding and disk writes are not.
        let task = persistTranslationOutbox()
        Task { _ = await task.value }
        return !outboxLoadingFailed
    }
    func flushTranslationPersistence() async -> Bool { await persistTranslationOutbox().value }
    private func persistTranslationOutbox() -> Task<Bool, Never> {
        guard !outboxLoadingFailed, let scope = outboxScope, scope.origin == session.serverURL, scope.generation == session.generation,
              scope.owner == (session.phase == .signedIn ? session.user?.id : nil) else {
            outboxStorageError = true
            return Task { false }
        }
        outboxRevision += 1
        let revision = outboxRevision, snapshot = outbox, store = outboxStore, lease = outboxLease
        let write = Task.detached(priority: .userInitiated) {
            do { try store.save(snapshot, origin: scope.origin, owner: scope.owner, lease: lease, revision: revision); return true }
            catch { return false }
        }
        return Task { [self] in
            let saved = await write.value
            guard outboxLease === lease, session.generation == scope.generation,
                  session.serverURL == scope.origin, outboxScope?.owner == scope.owner else { return false }
            if outboxRevision == revision { outboxStorageError = !saved }
            return saved
        }
    }
    func removeTranslation(_ id: UUID, delete: Bool = false) {
        loadTranslationOutbox()
        guard let i = outbox.items.firstIndex(where: { $0.id == id }), outbox.items[i].state != .sending else { return }
        translationCheckNotices[id] = nil
        if delete { outbox.items.remove(at: i) }
        else { outbox.items[i].state = .cancelled; outbox.items[i].nextAttempt = nil }
        _ = saveTranslationOutbox()
        // In-flight writes stay visible: local removal cannot recall the server
        // and must not make a duplicate submit appear safe.
    }
    func retryTranslation(_ id: UUID) async {
        loadTranslationOutbox()
        guard let i = outbox.items.firstIndex(where: { $0.id == id }), outbox.items[i].state != .sending,
              outbox.items[i].state != .completed, outbox.items[i].state != .cancelled else { return }
        if outbox.items[i].state == .needsDecision || outbox.items[i].failure == .server {
            await checkTranslation(id)
            return
        }
        outbox.items[i].state = .queued; outbox.items[i].nextAttempt = nil; outbox.items[i].attempts = 0
        guard await persistTranslationOutbox().value else { return }
        await drainTranslations(explicit: true)
    }
    private(set) var checkingTranslations: Set<UUID> = []
    private(set) var translationCheckNotices: [UUID: String] = [:]
    // GET history is lookup-only on deployed servers. Match the documented
    // receipt-derived record ID, never source text: identical requests differ.
    func checkTranslation(_ id: UUID) async {
        loadTranslationOutbox()
        guard session.phase == .signedIn, let owner = session.user?.id,
              outbox.items.contains(where: { $0.id == id && [.needsDecision, .failed].contains($0.state) }),
              checkingTranslations.insert(id).inserted else { return }
        let version = session.generation, epoch = translationEpoch
        defer { if epoch == translationEpoch { checkingTranslations.remove(id) } }
        do {
            let records = try await api(translation: true).history()
            guard !Task.isCancelled, session.phase == .signedIn, version == session.generation, epoch == translationEpoch, session.user?.id == owner,
                  let i = outbox.items.firstIndex(where: { $0.id == id && [.needsDecision, .failed].contains($0.state) }) else { return }
            let recordID = "outbox-" + SHA256.hash(data: Data((owner + "\u{0}" + id.uuidString).utf8)).map { String(format: "%02x", $0) }.joined()
            guard let record = records.first(where: { $0.id == recordID }) else {
                translationCheckNotices[id] = "outbox.notFound"
                return
            }
            outbox.items[i].result = record; outbox.items[i].state = .completed; outbox.items[i].failure = nil
            guard await persistTranslationOutbox().value else { return }
            guard version == session.generation, epoch == translationEpoch, session.user?.id == owner,
                  outbox.items.contains(where: { $0.id == id && $0.state == .completed }) else { return }
            translationCheckNotices[id] = nil
            result = record; historyState.insert(record)
            await persistHistory()
        } catch {
            guard !Task.isCancelled, session.phase == .signedIn, version == session.generation, epoch == translationEpoch, session.user?.id == owner else { return }
            if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent() }
            else if outbox.items.contains(where: { $0.id == id && [.needsDecision, .failed].contains($0.state) }) {
                translationCheckNotices[id] = "outbox.checkFailed"
            }
        }
    }
    func resumeTranslations() async {
        loadTranslationOutbox()
        guard session.translationOwnerValidated else { return }
        await drainTranslations(explicit: false)
    }
    var shortcuts: [TranslationShortcut] = [] {
        didSet {
            // Local edits and profile sync can change the selected instruction
            // without changing its UUID. Initial hydration is not an edit.
            guard let selected = selectedShortcutID,
                  let before = oldValue.first(where: { $0.id.uuidString == selected }),
                  let after = shortcuts.first(where: { $0.id.uuidString == selected }),
                  before.instruction != after.instruction else { return }
            changedTranslationOptions()
            _ = saveTranslationOutbox()
        }
    }
    var shortcutJournal = TranslationProfileJournal()
    var shortcutProfileStore = TranslationProfileStore()
    var shortcutScope: (origin: String, owner: String)?
    var shortcutSyncID: UUID?
    var shortcutSyncIssue: String?
    var shortcutStorageFailed = false
    var selectedShortcutID: String? {
        get { outbox.selectedShortcutID }
        set {
            loadTranslationOutbox()
            if outbox.selectedShortcutID != newValue { changedTranslationOptions() }
            outbox.selectedShortcutID = newValue
            _ = saveTranslationOutbox()
        }
    }
    var translationInstruction: String? {
        switch selectedShortcutID {
        case "friendly": AppL10n.text("shortcut.friendly.instruction")
        case "formal": AppL10n.text("shortcut.formal.instruction")
        default: shortcuts.first { $0.id.uuidString == selectedShortcutID }?.instruction
        }
    }
    private(set) var provider: ProviderStatus?
    private(set) var providerDiagnostic: String?
    private(set) var bootstrap: ProviderBootstrap?
    var chatGPTBrowser: ChatGPTBrowser?
    private var loopback: OAuthLoopback?
    private var connectionID: UUID?
    private let connectionTasks = ChatGPTConnectionTasks()
    private(set) var busy = false
    private(set) var translatorError: String?
    private(set) var refreshing = false
    private var refreshID: UUID?
    private var injectedClient: APIClient?

    init(session: SessionController, client: APIClient, podcastClient: PodcastAPI? = nil, cache: ContentCache? = nil, outboxStore: TranslationOutboxStore? = nil, profileStore: TranslationProfileStore? = nil) {
        self.session = session
        self.injectedClient = client
        self.injectedPodcastClient = podcastClient
        if let cache { self.contentCache = cache }
        if let outboxStore { self.outboxStore = outboxStore }
        if let profileStore { self.shortcutProfileStore = profileStore }
    }

    #if targetEnvironment(simulator)
    private var fixtureTransport: AuthClient.Transport?
    #endif
    func api(translation: Bool = false) throws -> APIClient {
        // Only explicit translation may use the trusted local-owner credential
        // during advisory verification. The server still authenticates every POST.
        guard translation ? (session.phase == .signedIn && session.user != nil) : session.canWrite else { throw CancellationError() }
        if let injectedClient { return injectedClient }
        #if targetEnvironment(simulator)
        if let fixtureTransport {
            return APIClient(endpoint: try ServerEndpoint(session.serverURL), token: "synthetic-session-not-a-credential", transport: fixtureTransport)
        }
        #endif
        return APIClient(endpoint: try ServerEndpoint(session.serverURL, allowLocalHTTP: Self.allowLocalHTTP), token: try TokenStore.read())
    }
    func refreshTranslator(connection: UUID? = nil) async {
        guard !refreshing else { return }
        let version = session.generation
        let refresh = UUID(); refreshID = refresh; refreshing = true
        historyPhase = .loading
        translatorError = nil
        defer { if refreshID == refresh { refreshing = false; refreshID = nil } }
        do {
            let client = try api()
            async let providerRefresh: Void = refreshTranslatorProvider(client, version: version, refresh: refresh, connection: connection)
            let snapshot = historyState.snapshot()
            let historyResponse = await captured { try await client.history() }
            guard !Task.isCancelled, session.phase == .signedIn, version == session.generation, refreshID == refresh else { return }
            switch historyResponse {
            case .success(let items):
                historyState.apply(items, since: snapshot)
                historyPhase = .loaded; historyLoadError = nil
                await persistHistory()
            case .failure(let error):
                session.recordNetworkFailure(error)
                if case APIError.http(401) = error { session.rejectUnauthorized(); return }
                historyPhase = .error; historyLoadError = Self.connectionError(error)
            }
            await providerRefresh
        } catch {
            if !Task.isCancelled, session.phase == .signedIn, version == session.generation,
               refreshID == refresh, connection == nil || connectionID == connection {
                if case APIError.http(401) = error {
                    session.rejectUnauthorized(); resetSessionContent(); return
                }
                providerDiagnostic = AppL10n.text("chatgpt.status.unavailable")
                if historyPhase == .loading { historyPhase = .error; historyLoadError = Self.connectionError(error) }
            }
        }
    }
    private func refreshTranslatorProvider(_ client: APIClient, version: Int, refresh: UUID, connection: UUID?) async {
        let response = await captured { try await client.provider() }
        guard !Task.isCancelled, version == session.generation, session.phase == .signedIn,
              refreshID == refresh, connection == nil || connectionID == connection else { return }
        switch response {
        case .success(let status):
            provider = status
            if status.connected { bootstrap = nil }
            providerDiagnostic = nil
        case .failure(let error):
            if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent(); return }
            providerDiagnostic = AppL10n.text("chatgpt.status.unavailable")
        }
    }
    private func captured<T: Sendable>(_ operation: @Sendable () async throws -> T) async -> Result<T, Error> {
        do { return .success(try await operation()) } catch { return .failure(error) }
    }
    func connectChatGPT() async {
        guard session.canWrite else { return }
        cancelChatGPT()
        let version = session.generation
        let id = UUID(); connectionID = id
        let local = OAuthLoopback(); loopback = local
        busy = true; translatorError = nil
        await connectionTasks.run { [self] in
        defer { if connectionID == id { finishChatGPT() } }
        do {
            guard !Task.isCancelled, version == session.generation, connectionID == id, session.phase == .signedIn else { return }
            let client = try api()
            let redirect = try await local.start()
            guard !Task.isCancelled, version == session.generation, connectionID == id, session.phase == .signedIn else { return }
            let code = try await client.connectProvider()
            guard !Task.isCancelled, version == session.generation, connectionID == id, session.phase == .signedIn else { return }
            let raw = try await client.bootstrapStart(token: code.bootstrapToken, redirect: redirect)
            let auth = try LoopbackPolicy.authorize(raw, redirect: redirect)
            guard !Task.isCancelled, version == session.generation, connectionID == id, !local.isClosed, session.phase == .signedIn else { return }
            chatGPTBrowser = ChatGPTBrowser(url: auth.url)
            let callback = try await local.callback(state: auth.state)
            guard !Task.isCancelled, version == session.generation, connectionID == id, session.phase == .signedIn else { return }
            chatGPTBrowser = nil
            try await client.bootstrapComplete(token: code.bootstrapToken, callback: callback)
            guard !Task.isCancelled, version == session.generation, connectionID == id, session.phase == .signedIn else { return }
            translatorError = nil
            await refreshTranslator(connection: id)
        } catch {
            if !Task.isCancelled, session.phase == .signedIn, version == session.generation, connectionID == id {
                translatorError = Self.connectionError(error)
            }
        }
        }
    }
    func cancelChatGPT() {
        connectionTasks.cancel()
        finishChatGPT()
    }
    // A nil sheet write follows both user and programmatic dismissal.
    // Once callback receipt clears the browser, exchange must continue.
    func browserDismissed(id: UUID? = nil) {
        guard let browser = chatGPTBrowser, id == nil || browser.id == id else { return }
        cancelChatGPT()
    }
    private func finishChatGPT() {
        connectionID = nil; loopback?.cancel(); loopback = nil
        chatGPTBrowser = nil; busy = false
    }
    private static func connectionError(_ error: Error) -> String {
        // Never surface callback URLs, provider bodies or identity/token claims.
        if let api = error as? APIError { return api.localizedDescription }
        if error is DecodingError { return APIError.invalidResponse.localizedDescription }
        return AppL10n.text("chatgpt.failed")
    }
    func disconnectChatGPT() async {
        guard session.canWrite else { return }
        cancelChatGPT()
        let version = session.generation
        busy = true; defer { busy = false }
        do { try await api().disconnectProvider(); guard version == session.generation else { return }; bootstrap = nil; provider = nil; await refreshTranslator() }
        catch { if version == session.generation { translatorError = error.localizedDescription } }
    }
    func translate() async {
        await beginTranslation()?.value
    }
    /// Publish acceptance directly from the button before disk work or a Task hop.
    @discardableResult func beginTranslation() -> Task<Void, Never>? {
        guard !translationSubmitPending, !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              draft.unicodeScalars.count <= 8000 else { return nil }
        let id = UUID(), version = session.generation, owner = session.user?.id
        let text = draft, capturedDirection = direction, instructions = translationInstruction
        let revision = composerRevision
        translationAcceptance = id
        return Task { [self] in
            defer { if translationAcceptance == id { translationAcceptance = nil } }
            guard translationAcceptance == id, version == session.generation, owner == session.user?.id else { return }
            loadTranslationOutbox()
            do {
                let receipt = try outbox.enqueue(direction: capturedDirection, instructions: instructions, source: text)
                if revision == composerRevision { outbox.draftOrigin = .submission(id: receipt) }
            } catch { translatorError = error.localizedDescription; return }
            guard await persistTranslationOutbox().value else { return }
            guard translationAcceptance == id, version == session.generation, owner == session.user?.id else { return }
            translationAcceptance = nil
            guard session.phase == .signedIn, session.user != nil else { return }
            await drainTranslations(explicit: true)
        }
    }
    private func drainTranslations(explicit: Bool) async {
        if translationTask != nil { return }
        guard translationAcceptance == nil, session.phase == .signedIn, let owner = session.user?.id else { return }
        let version = session.generation, epoch = translationEpoch
        let task = Task { [self] in
            defer { if epoch == translationEpoch { translationTask = nil; if translationSending { translationSending = false } } }
            while !Task.isCancelled, version == session.generation, epoch == translationEpoch,
                  session.user?.id == owner, session.phase == .signedIn {
                guard translationForeground, !outboxStorageError, explicit || session.translationOwnerValidated else { return }
                guard let index = outbox.items.firstIndex(where: { $0.state == .queued }) else { return }
                if let date = outbox.items[index].nextAttempt, date > Date() { return }
                // Resume runs on entry/foreground even with no work. Publish
                // pending only for a due receipt, never for the drain task itself.
                translationSending = true
                outbox.items[index].state = .sending
                outbox.items[index].attempts += 1
                let snapshot = outbox.items[index]
                guard await persistTranslationOutbox().value else {
                    if epoch == translationEpoch, let i = outbox.items.firstIndex(where: { $0.id == snapshot.id }) { outbox.items[i].state = .queued }
                    return
                }
                guard version == session.generation, epoch == translationEpoch, session.user?.id == owner,
                      outbox.items.contains(where: { $0.id == snapshot.id && $0.state == .sending }) else { return }
                do {
                    let item = try await api(translation: true).translate(text: snapshot.text, direction: snapshot.direction,
                        instructions: snapshot.instructions, requestID: snapshot.id, owner: owner)
                    guard version == session.generation, epoch == translationEpoch, session.user?.id == owner else { return }
                    guard let i = outbox.items.firstIndex(where: { $0.id == snapshot.id }), outbox.items[i].state == .sending else { continue }
                    outbox.items[i].result = item; outbox.items[i].state = .completed; outbox.items[i].failure = nil
                    guard await persistTranslationOutbox().value else { return }
                    guard version == session.generation, epoch == translationEpoch, session.user?.id == owner else { return }
                    closeTranslationDiscussion(); localTranslation = nil
                    result = item; historyState.insert(item); translatorError = nil
                    if outbox.draftOrigin == .submission(id: snapshot.id), translationInstruction == snapshot.instructions { selectedShortcutID = nil }
                    await persistHistory()
                } catch {
                    guard version == session.generation, epoch == translationEpoch, session.user?.id == owner else { return }
                    guard let i = outbox.items.firstIndex(where: { $0.id == snapshot.id }), outbox.items[i].state == .sending else { continue }
                    outbox.items[i].state = .failed
                    switch error {
                    case APIError.http(401), APIError.http(403): outbox.items[i].failure = .authentication
                    case APIError.http(409): outbox.items[i].failure = .uncertain; outbox.items[i].state = .needsDecision
                    case APIError.http(424): outbox.items[i].failure = .provider
                    case APIError.http(429): outbox.items[i].failure = .rateLimit
                    case let network as URLError:
                        // Only errors known to precede delivery are auto-retried.
                        if [.notConnectedToInternet, .cannotFindHost, .cannotConnectToHost, .dnsLookupFailed].contains(network.code) {
                            outbox.items[i].failure = .network
                            if snapshot.attempts < 3 {
                                outbox.items[i].state = .queued
                                outbox.items[i].nextAttempt = Date().addingTimeInterval(Double(snapshot.attempts * 5))
                            }
                        } else { outbox.items[i].failure = .uncertain; outbox.items[i].state = .needsDecision }
                    default: outbox.items[i].failure = .server
                    }
                    _ = saveTranslationOutbox()
                    if case APIError.http(401) = error { session.rejectUnauthorized(); resetSessionContent() }
                    return
                }
            }
        }
        translationTask = task
        await task.value
    }

    init() {
        #if targetEnvironment(simulator)
        // Explicit simulator-only synthetic transport; optional acceptance modes
        // use loopback fixtures. Never reads/writes Keychain, contacts production,
        // signs in with Apple, or claims a real provider connection.
        if let mode = ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] {
            if mode == "apple-acceptance" {
                let f = SimulatorAppleAcceptance.shared
                outboxStore = TranslationOutboxStore(root: URL.applicationSupportDirectory.appendingPathComponent("AppleAcceptance").appendingPathComponent(UUID().uuidString), beforeSave: { f.writes.hold($0) })
                fixtureTransport = { request in await f.send(request) }
                session = SessionController(serverURL: "https://synthetic.invalid", readToken: { "" }, saveToken: { _ in f.tokenWrites += 1 }, readIdentity: { nil }, saveIdentity: { _ in f.identityWrites += 1 }, transport: { request in await f.send(request) })
                return
            }
            let fixture = SimulatorSessionFixture(mode: mode)
            shortcutProfileStore = TranslationProfileStore(root: URL.applicationSupportDirectory.appendingPathComponent("UITestProfiles").appendingPathComponent(UUID().uuidString))
            outboxStore = TranslationOutboxStore(root: URL.applicationSupportDirectory.appendingPathComponent("UITestOutbox").appendingPathComponent(UUID().uuidString))
            if mode == "translation-delayed-store" || mode == "translation-delayed-store-failure" {
                let probe = SimulatorTranslationJournalProbe(fail: mode.hasSuffix("failure"))
                outboxStore = TranslationOutboxStore(root: probe.root, beforeSave: { value in probe.beforeSave(value) })
            }
            if let namespace = ProcessInfo.processInfo.environment["KM_SIMULATOR_CACHE_NAMESPACE"], UUID(uuidString: namespace) != nil {
                let root = URL.applicationSupportDirectory.appendingPathComponent("UITestContentCache").appendingPathComponent(namespace)
                contentCache = ContentCache(root: root)
                shortcutProfileStore = TranslationProfileStore(root: root.appendingPathComponent("profiles"))
                outboxStore = TranslationOutboxStore(root: root.appendingPathComponent("outbox"))
                fixtureTransport = { request in try await fixture.send(request) }
                session = SessionController(serverURL: "https://fixture.invalid", readToken: { "synthetic-session-not-a-credential" }, saveToken: { _ in }, readIdentity: { try SimulatorIdentityStore.read(root) }, saveIdentity: { try SimulatorIdentityStore.save($0, root: root) }, transport: { request in try await fixture.send(request) })
                return
            }
            fixtureTransport = { request in try await fixture.send(request) }
            session = SessionController(serverURL: "https://fixture.invalid", readToken: { "synthetic-session-not-a-credential" }, saveToken: { _ in }, transport: { request in try await fixture.send(request) })
            return
        }
        #endif
        let url = UserDefaults.standard.string(forKey: "serverURL") ?? ProductIdentity.defaultServerURL
        session = SessionController(serverURL: url, allowLocalHTTP: Self.allowLocalHTTP,
                                    readToken: { try TokenStore.read() }, saveToken: { try TokenStore.save($0) },
                                    readIdentity: { try TokenStore.readIdentity() }, saveIdentity: { try TokenStore.saveIdentity($0) })
    }
    static var allowLocalHTTP: Bool {
        #if DEBUG && targetEnvironment(simulator)
        true
        #else
        false
        #endif
    }
    func resetSessionContent() {
        #if targetEnvironment(simulator)
        SubscriptionTrace.event("reset generation=\(session.generation)")
        #endif
        retainUnassignedOutbox()
        episodeContentEpoch = UUID()
        summaryRetries.removeAll()
        resetShortcuts()
        coachAnswerDrafts = [:]; coachSpokenPreviews = [:]
        closeTranslationDiscussion(); discussionID = nil; discussionDrafts = [:]
        discussionHydratedGeneration = nil; followupError = nil; appliedProposalID = nil; localTranslation = nil
        outboxLease.invalidate()
        translationAcceptance = nil
        if let scope = outboxScope, let owner = scope.owner, session.user == nil {
            invalidatedOutboxOwner = (scope.origin, owner)
        }
        translationEpoch += 1; translationTask?.cancel(); translationTask = nil; translationSending = false
        checkingTranslations.removeAll(); translationCheckNotices.removeAll()
        let previousDirection = outbox.direction
        outbox = TranslationOutbox(); outbox.direction = previousDirection; outboxScope = nil
        dictationChecking.removeAll();dictationDrafts.reset(); dictationHydratedGeneration = nil
        continuedCoachAttempts.removeAll()
        coachReadOnlyRecovery = false
        coachEpoch += 1; coachReadID = nil; coachTask?.cancel(); coachTask = nil
        coachSourceNavigation = nil; coachLoaded = false; coach = nil; coachError = nil; coachBusy = false; coachPendingID = nil; coachAction = nil; coachDraft = ""; coachPhoto = nil; coachHydratedGeneration = nil; coachOwnerScope = nil
        if let lease = cacheLease {
            lease.invalidate()
            Task { try? await contentCache.remove(session: lease) }
        }
        cacheLease = nil; cacheGeneration = nil; hydratedGeneration = nil
        cancelChatGPT()
        learningHydratedGeneration = nil
        learningRequests = [:]; profileRequests = [:]; profileWrites = []
        passageReads = [:]; passageWrites = [:]; passageErrors = [:]; passageFailureEvents = [:]
        episodeLearning = [:]; learningProfiles = [:]; learningErrors = [:]; learningFailureEvents = [:]
        podcasts.reset(); historyPhase = .idle; historyLoadError = nil
        input = ""
        result = nil
        for task in historyTasks.values { task.cancel() }
        historyTasks = [:]; historyErrors = [:]; historyState.reset()
        shortcuts = []
        provider = nil; providerDiagnostic = nil; bootstrap = nil; translatorError = nil; busy = false
        refreshID = nil; refreshing = false
    }
    func saveServer(url: String) async throws {
        let endpoint = try ServerEndpoint(url, allowLocalHTTP: Self.allowLocalHTTP)
        guard endpoint.baseURL.absoluteString != session.serverURL else { return }
        cancelChatGPT()
        // Revoke against the OLD server before changing origin. Offline failure is reported, not hidden.
        outboxLease.invalidate()
        try outboxStore.remove(origin: session.serverURL, owner: session.user?.id)
        purgeShortcuts()
        await session.logout()
        guard session.phase == .signedOut else { throw SettingsFailure.keychain }
        let warning = session.message
        try session.switchServer(endpoint.baseURL.absoluteString)
        UserDefaults.standard.set(session.serverURL, forKey: "serverURL")
        resetSessionContent()
        if warning != nil { throw SettingsFailure.revocation }
    }
    func logout() async {
        purgeShortcuts()
        if let target = invalidatedOutboxOwner {
            do { try outboxStore.remove(origin: target.origin, owner: target.owner); invalidatedOutboxOwner = nil }
            catch { outboxStorageError = true }
        }
        outboxLease.invalidate()
        do { try outboxStore.remove(origin: session.serverURL, owner: session.user?.id) }
        catch { outboxStorageError = true }
        resetSessionContent()
        await session.logout()
    }
}
private enum SettingsFailure: LocalizedError {
    case keychain, revocation
    var errorDescription: String? {
        switch self {
        case .keychain: AppL10n.text("settings.keychain")
        case .revocation: AppL10n.text("settings.revocation")
        }
    }
}
