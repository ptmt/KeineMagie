import Foundation
import Observation
import KeineMagieCore

/// Owner-scoped operations outlive view/navigation tasks, never session resets.
@MainActor @Observable final class PodcastStore {
    struct EpisodeKey: Hashable { let feedID: String; let episodeID: String }
    var jobs: [PodcastJob] = []
    var subscriptions: [PodcastSubscription] = []
    var workerAvailable = false
    var phase: DatasetPhase = .idle
    var message: String?
    private(set) var episodeErrors: [EpisodeKey: String] = [:]
    private var preparations: [EpisodeKey: Task<Void, Never>] = [:]
    private var recoveries: [String: Task<Void, Never>] = [:]
    private(set) var recoveryNeedsRead = Set<String>()
    private(set) var recoveryErrors = Set<String>()
    func recovering(_ id: String) -> Bool { recoveries[id] != nil }

    func recover(_ id: String, offer: PodcastTranslationRecovery, batchID: String?, client: PodcastAPI,
                 owner: String, current: @escaping @MainActor () -> Bool,
                 unauthorized: @escaping @MainActor () -> Void,
                 reload: @escaping @MainActor () async -> Void) -> Task<Void, Never>? {
        guard current(), workerAvailable, !recovering(id), !recoveryNeedsRead.contains(id),
              jobs.first(where: { $0.id == id })?.translationRecovery == offer else { return nil }
        let version = epoch
        recoveryErrors.remove(id)
        invalidateRead()
        let task = Task { [self] in
            defer { if epoch == version { recoveries[id] = nil } }
            guard version == epoch, current(), !Task.isCancelled else { return }
            var failed = false
            do { try await client.confirmTranslation(id: id, offer: offer, batchID: batchID, owner: owner) }
            catch {
                guard version == epoch, current() else { return }
                if case APIError.http(401) = error { unauthorized(); return }
                failed = true
            }
            guard version == epoch, current() else { return }
            // Never reuse a grant from before admission, even on a lost response.
            invalidateRead()
            recoveryNeedsRead.insert(id)
            await reload()
            guard version == epoch, current() else { return }
            if failed, jobs.first(where: { $0.id == id })?.translationRecovery == offer { recoveryErrors.insert(id) }
        }
        recoveries[id] = task
        return task
    }
    private var epoch = UUID()
    private var revision = 0
    private(set) var feedRefreshing = false
    private(set) var feedRefreshMessage: String?
    private var feedFlight: Task<Void, Never>?
    private var readFlight: Task<Void, Never>?
    private var readFlightID: UUID?
    #if DEBUG
    // Deterministic harness barrier before an owned read enters the model.
    var beforeReadTaskEntry: (@MainActor () async -> Void)?
    #endif
    private func invalidateRead() {
        readFlight?.cancel(); readFlight = nil; readFlightID = nil
        refreshID = nil; refreshing = false
    }
    private var refreshing = false
    private var refreshID: UUID?
    func isPending(feedID: String, episodeID: String) -> Bool { preparations[EpisodeKey(feedID: feedID, episodeID: episodeID)] != nil }
    func title(for job: PodcastJob) -> String {
        if let title = job.episodeTitle, !title.isEmpty { return title }
        for feed in subscriptions {
            if let episode = feed.episodes.first(where: { job.belongs(to: $0, feedID: feed.id) }), !episode.title.isEmpty { return episode.title }
        }
        let filename = URL(string: job.url)?.lastPathComponent ?? ""
        return filename.isEmpty ? AppL10n.text("podcast.episode") : filename
    }
    func reset() {
        epoch = UUID()
        for task in recoveries.values { task.cancel() }
        recoveries = [:]; recoveryNeedsRead = []; recoveryErrors = []
        invalidateRead()
        feedFlight?.cancel(); feedFlight = nil; feedRefreshing = false; feedRefreshMessage = nil
        for task in preparations.values { task.cancel() }
        preparations = [:]; episodeErrors = [:]
        refreshID = nil; jobs = []; subscriptions = []; workerAvailable = false; phase = .idle; message = nil; refreshing = false
    }
    @discardableResult func prepare(_ episode: PodcastEpisode, feedID: String, source: String, client: PodcastAPI,
                                   current: @escaping @MainActor () -> Bool,
                                   didChange: @escaping @MainActor () async -> Void = {}) -> Task<Void, Never> {
        let key = EpisodeKey(feedID: feedID, episodeID: episode.id)
        if let task = preparations[key] { return task }
        guard current(), episode.preparation == nil, !jobs.contains(where: { $0.belongs(to: episode, feedID: feedID) }) else { return Task {} }
        let version = epoch
        episodeErrors[key] = nil
        let task = Task { [self] in
            defer { if epoch == version { preparations[key] = nil } }
            do {
                let job = try await client.enqueue(url: episode.url, source: source, feedID: feedID, episodeID: episode.id)
                guard epoch == version, current(), !Task.isCancelled else { return }
                jobs.removeAll { $0.id == job.id }; jobs.insert(job, at: 0); revision += 1
                await didChange()
            } catch {
                if epoch == version, current(), !Task.isCancelled { episodeErrors[key] = AppL10n.text("podcast.failed") }
            }
        }
        preparations[key] = task
        return task
    }
    func refreshFeeds(client: PodcastAPI, current: @escaping @MainActor () -> Bool,
                      unauthorized: @escaping @MainActor () -> Void = {}) async {
        if let task = feedFlight { await task.value; return }
        guard current() else { return }
        let version = epoch
        feedRefreshing = true; feedRefreshMessage = nil
        // Invalidate older read snapshots without tying this operation to a view.
        invalidateRead()
        let task = Task { [self] in
            defer { if epoch == version { feedFlight = nil; feedRefreshing = false } }
            var failed = false
            do { try await client.refreshFeeds() }
            catch {
                guard epoch == version, current(), !Task.isCancelled else { return }
                if case APIError.http(401) = error { unauthorized(); return }
                failed = true
            }
            guard epoch == version, current(), !Task.isCancelled else { return }
            invalidateRead()
            await refresh(client: client, current: current, unauthorized: unauthorized)
            guard epoch == version, current(), !Task.isCancelled else { return }
            if failed { feedRefreshMessage = AppL10n.text("podcast.refresh.failed") }
        }
        feedFlight = task
        await task.value
    }
    private enum ReadResult: Sendable {
        case library(Result<PodcastLibrary, Error>)
        case subscriptions(Result<[PodcastSubscription], Error>)
    }
    private func readMessage(_ error: Error, stage: String) -> String {
        let reason: String
        switch error {
        case is DecodingError, APIError.invalidResponse: reason = "response"
        case APIError.http(401): reason = "session"
        case APIError.http: reason = "server"
        case let value as URLError where value.code == .timedOut: reason = "timeout"
        case is URLError: reason = "network"
        default: reason = "unknown"
        }
        let stageKey = "podcast.load." + stage
        let reasonKey = "podcast.load." + reason
        return AppL10n.text(stageKey) + "\n" + AppL10n.text(reasonKey)
    }
    func refresh(client: PodcastAPI, current: @escaping @MainActor () -> Bool,
                 unauthorized: @escaping @MainActor () -> Void = {}) async {
        // A replacement view shares the owner-scoped read. Cancelling its old
        // caller must not discard the only response and strand the loading state.
        if readFlight != nil { return }
        guard current() else { return }
        let id = UUID(); readFlightID = id
        let task = Task { [self] in
            #if DEBUG
            await beforeReadTaskEntry?()
            #endif
            guard readFlightID == id, !Task.isCancelled, current() else { return }
            await read(client: client, current: current, unauthorized: unauthorized)
        }
        readFlight = task
        await task.value
        if readFlightID == id { readFlight = nil; readFlightID = nil }
    }
    private func read(client: PodcastAPI, current: @MainActor () -> Bool,
                      unauthorized: @MainActor () -> Void) async {
        #if targetEnvironment(simulator)
        SubscriptionTrace.event("refresh-enter refreshing=\(refreshing) cancelled=\(Task.isCancelled)")
        #endif
        guard !refreshing else { return }
        let id = UUID(); refreshID = id
        let startRevision = revision
        refreshing = true; phase = .loading
        defer { if refreshID == id { refreshing = false; refreshID = nil } }
        var errors: [String: String] = [:]
        await withTaskGroup(of: ReadResult.self) { group in
            group.addTask { do { return .library(.success(try await client.library())) } catch { return .library(.failure(error)) } }
            group.addTask { do { return .subscriptions(.success(try await client.subscriptions())) } catch { return .subscriptions(.failure(error)) } }
            for await response in group {
                #if targetEnvironment(simulator)
                SubscriptionTrace.event("refresh-response current=\(current()) cancelled=\(Task.isCancelled) matching=\(refreshID == id)")
                #endif
                guard current(), refreshID == id else { group.cancelAll(); continue }
                let failure: Error?
                let stage: String
                switch response {
                case .library(.success(let library)):
                    // A new preparation must survive an older GET snapshot.
                    jobs = revision == startRevision ? library.items : jobs + library.items.filter { item in !jobs.contains { $0.id == item.id } }
                    if revision == startRevision {
                        recoveryNeedsRead.removeAll()
                        recoveryErrors.removeAll()
                    }
                    workerAvailable = library.workerAvailable
                    stage = "library"; failure = nil
                case .subscriptions(.success(let feeds)):
                    subscriptions = feeds
                    stage = "subscriptions"; failure = nil
                case .library(.failure(let error)): stage = "library"; failure = error
                case .subscriptions(.failure(let error)): stage = "subscriptions"; failure = error
                }
                if let failure {
                    if case APIError.http(401) = failure { unauthorized(); group.cancelAll(); continue }
                    errors[stage] = readMessage(failure, stage: stage)
                }
                message = errors.isEmpty ? nil : errors.keys.sorted().compactMap { errors[$0] }.joined(separator: "\n")
            }
        }
        guard current(), refreshID == id else { return }
        phase = errors.isEmpty ? .loaded : .error
    }
}

enum DatasetPhase { case idle, loading, loaded, error }
