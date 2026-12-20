import SwiftUI
import KeineMagieCore
import ImageIO

private struct PodcastFeedRoute: Hashable { let id: String }
// Capture the user's destination at the tap. Import completion must not replace
// an open subscription detail with the reader underneath their finger.
private struct PodcastEpisodeRoute: Hashable {
    let feedID: String
    let episodeID: String
    let jobID: String?
}

struct PodcastLibraryView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.scenePhase) private var scenePhase
    @State private var readerSessions = EpisodeReaderSessions()
    @State private var sourceFeed: PodcastFeedRoute?
    @State private var coachSourceRoute: CoachSourceReference?
    @State private var url = ""
    @State private var source = "de"
    @State private var mode = "episode"
    @Binding var showAdd: Bool
    private var jobs: [PodcastJob] { model.podcasts.jobs }
    private var subscriptions: [PodcastSubscription] { model.podcasts.subscriptions }
    private var directJobs: [PodcastJob] {
        jobs.filter { job in !subscriptions.contains { feed in feed.episodes.contains { job.belongs(to: $0, feedID: feed.id) } } }
    }
    private var previews: [(id: String, feed: PodcastSubscription, episode: PodcastEpisode)] {
        subscriptions.flatMap { feed in feed.latestEpisodes.map { (id: feed.id + ":" + $0.id, feed: feed, episode: $0) } }
            .enumerated().sorted { a, b in
                let lhs = a.element.episode.publicationDate ?? .distantPast
                let rhs = b.element.episode.publicationDate ?? .distantPast
                return lhs == rhs ? a.offset < b.offset : lhs > rhs
            }.map(\.element)
    }

    @State private var shared: [PodcastShareInbox.Item] = []
    private var workerAvailable: Bool { model.podcasts.workerAvailable }
    @State private var busy = false
    @State private var message: String?
    @State private var actionFailure: EpisodeActionFailure?
    @State private var addError: String?
    @State private var selectedShare: PodcastShareInbox.Item?


    private func api() throws -> PodcastAPI { try model.podcastAPI() }
    var body: some View {
        List {
            if model.session.isOffline || (!model.session.canWrite && !model.session.checking && model.session.message != nil) {
                Label(model.session.isOffline ? AppL10n.text("Offline. Showing saved history") : (model.session.message ?? ""), systemImage: "wifi.slash")
                    .font(.footnote).foregroundStyle(.secondary)
                    .accessibilityIdentifier("offline.saved-history")
                Button("Sitzung erneut prüfen") { Task { await model.session.restore() } }
                    .disabled(model.session.checking)
            }
            if let error = message ?? model.podcasts.message {
                Text(verbatim: error).foregroundStyle(.secondary).accessibilityIdentifier("podcast.error")
                Button("podcast.retry") { Task { await refresh() } }
            }
            if model.podcasts.feedRefreshing || subscriptions.contains(where: \.refreshing) {
                Label("podcast.refresh.pending", systemImage: "arrow.clockwise").font(.caption).foregroundStyle(.secondary)
                    .accessibilityIdentifier("podcast.refresh.pending")
            }
            if let error = model.podcasts.feedRefreshMessage {
                Text(verbatim: error).font(.caption).foregroundStyle(.secondary).accessibilityIdentifier("podcast.refresh.error")
            }
            if !shared.isEmpty {
                Section("podcast.shared") {
                    ForEach(shared) { item in
                        Button { selectedShare = item; url = item.url; addError = nil; showAdd = true } label: {
                            Label(item.url, systemImage: "square.and.arrow.down").lineLimit(2)
                        }
                        .swipeActions {
                            Button("podcast.discard", role: .destructive) { try? PodcastShareInbox.remove(item); loadInbox() }
                        }
                    }
                }
            }
            ForEach(previews, id: \.id) { preview in
                overviewEpisode(preview.episode, feed: preview.feed)
            }
            if !directJobs.isEmpty {
                Section("podcast.library") {
                    ForEach(directJobs) { job in
                        NavigationLink { jobDetail(job) } label: {
                            HStack(alignment: .top, spacing: 12) {
                            Image(systemName: "headphones").font(.title2).foregroundStyle(.secondary)
                                .frame(width: 52, height: 52).background(.quaternary)
                                .clipShape(RoundedRectangle(cornerRadius: 8)).accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(model.podcasts.title(for: job)).lineLimit(2)
                                Text(verbatim: jobStateLabel(job)).font(.caption).foregroundStyle(.secondary)
                                if job.active { if let progress = job.displayProgress { ProgressView(value: progress) } else { ProgressView() } }
                            }.padding(.vertical, 4)
                            }
                        }
                        .swipeActions {
                            if job.active {
                                Button("podcast.cancel", role: .destructive) { Task { await action(job, "cancel") } }.disabled(busy || !model.session.canWrite)
                            } else if job.canDelete {
                                Button("podcast.delete", role: .destructive) { Task { await action(job, "delete") } }.disabled(busy || !model.session.canWrite)
                            }
                        }
                        if job.translationPaused { translationDetails(job) }
                    }
                }
            }
            if !subscriptions.isEmpty {
                Section {
                    subscriptionStrip()
                        .listRowInsets(EdgeInsets()).listRowSeparator(.hidden)
                } header: {
                    Text("podcast.subscribed")
                }
            }
        }
        .listStyle(.plain)
        #if targetEnvironment(simulator)
        .modifier(SubscriptionAuditOverlay())
        #endif
        .navigationDestination(item: $sourceFeed) { route in feedDetail(route.id) }
        .navigationDestination(for: PodcastEpisodeRoute.self) { route in
            if let jobID = route.jobID,
               let job = jobs.first(where: { $0.id == jobID })
                    ?? subscriptions.first(where: { $0.id == route.feedID })?.episodes.first(where: { $0.id == route.episodeID })?.preparation,
               job.id == jobID { jobDetail(job) }
            else { feedDetail(route.feedID, episodeID: route.episodeID) }
        }
        .navigationDestination(item: $coachSourceRoute) { route in
            if let job = jobs.first(where: { $0.id == (route.jobID ?? route.recordID) }) { jobDetail(job) }
            else { Text("coach.sourceMissing") }
        }
        .task(id: model.coachSourceNavigationRevision) {
            guard let route = model.coachSourceNavigation, ["podcast", "vocabulary"].contains(route.sourceFamily) else { return }
            let generation = model.session.generation
            await model.refreshPodcasts()
            guard generation == model.session.generation else { return }
            if let jobID = route.jobID ?? route.recordID {
                let state = readerSessions.state(for: jobID, generation: generation)
                state.section = route.sourceFamily == "vocabulary" ? "vocabulary" : "transcript"
                state.visited.insert(state.section)
                state.selected = route.segmentID
            }
            coachSourceRoute = route
        }
        .onChange(of: model.session.generation) { _, _ in
            sourceFeed = nil; coachSourceRoute = nil; actionFailure = nil; message = nil
        }
        .overlay {
            if jobs.isEmpty && subscriptions.isEmpty && (model.podcasts.phase == .idle || model.podcasts.phase == .loading) {
                ProgressView().accessibilityIdentifier("podcast.loading")
            } else if jobs.isEmpty && subscriptions.isEmpty && shared.isEmpty && message == nil && model.podcasts.phase == .loaded {
                ContentUnavailableView { Label("podcast.none", systemImage: "headphones") } description: { Text("podcast.none.hint") }
            }
        }
        .sheet(isPresented: $showAdd, onDismiss: { addError = nil; selectedShare = nil; url = "" }) { [workerAvailable] in addSheet(workerAvailable: workerAvailable) }
        .refreshable { await Task { await model.refreshPodcastFeeds() }.value }
        .task { loadInbox() }
        .onChange(of: scenePhase) { _, phase in if phase == .active { loadInbox() } }
    }
    private func addSheet(workerAvailable: Bool) -> some View {
        NavigationStack {
            Form {
                Section {
                    TextField("podcast.url", text: $url)
                        .textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.URL)
                        .accessibilityIdentifier("podcast-url")
                    Picker("podcast.mode", selection: $mode) {
                        Text("podcast.mode.episode").tag("episode")
                        Text("podcast.mode.feed").tag("feed")
                    }.pickerStyle(.segmented).accessibilityIdentifier("podcast-mode")
                    if mode == "episode" {
                        Picker("podcast.language", selection: $source) {
                            Text("podcast.language.de_ru").tag("de")
                            Text("podcast.language.ru_de").tag("ru")
                        }
                        if !workerAvailable { Text("podcast.worker").font(.footnote).foregroundStyle(.secondary) }
                    }
                    Button(mode == "episode" ? "podcast.prepare" : "podcast.subscribe") {
                        Task { if mode == "episode" { await enqueue() } else { await subscribe() } }
                    }
                    .disabled(busy || !model.session.canWrite || (mode == "episode" && !workerAvailable) || (try? PodcastShareURL(url)) == nil)
                    .accessibilityIdentifier("podcast-submit")
                    if busy { ProgressView() }
                    if let addError { Text(addError).foregroundStyle(.red).accessibilityIdentifier("podcast-add-error") }
                }
                Section {
                    DisclosureGroup("podcast.info") {
                        Text("podcast.sources.expanded")
                        Text("podcast.discovery.privacy")
                        Text("podcast.privacy")
                    }.font(.footnote).foregroundStyle(.secondary)
                }
            }
            .navigationTitle("podcast.add").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Abbrechen") { showAdd = false }.disabled(busy) } }
            .interactiveDismissDisabled(busy)

        }
    }
    private func overviewEpisode(_ episode: PodcastEpisode, feed: PodcastSubscription) -> some View {
        let job = jobs.first { $0.belongs(to: episode, feedID: feed.id) } ?? episode.preparation
        let pending = model.podcasts.isPending(feedID: feed.id, episodeID: episode.id)
        let title = episode.title.isEmpty ? episode.url : episode.title
        let prefix = feed.title.isEmpty ? "" : feed.title + " - "
        return HStack(alignment: .top, spacing: 12) {
            Button { sourceFeed = PodcastFeedRoute(id: feed.id) } label: {
                PodcastArtwork(subscription: feed, episode: episode, client: { try api() })
            }.buttonStyle(.plain)
                .accessibilityLabel(Text(verbatim: feed.title + ", " + AppL10n.text("podcast.all.episodes")))
                .accessibilityIdentifier("podcast-source-" + feed.id + "-" + episode.id)
            VStack(alignment: .leading, spacing: 4) {
            let state = pending ? AppL10n.text("podcast.state.queued") : job.map { jobStateLabel($0) } ?? AppL10n.text("podcast.state.unprepared")
            let coverage = job?.coverage
            let translated = coverage.flatMap { c in c.knownTotal.flatMap { total in c.translatedSegments.map { (translated: $0, total: total) } } }
            let starred = coverage?.favoritePassageCount(groups: job.flatMap { model.episodeLearning[$0.id]?.passageGroups })
            let untouched = job == nil && !pending
            let studied = job?.state == "completed" && coverage?.isStudied(groups: job.flatMap { model.episodeLearning[$0.id]?.passageGroups }) == true
            let status = studied ? String(localized: "episode.studied", table: "PodcastStudy") : state
            NavigationLink(value: PodcastEpisodeRoute(feedID: feed.id, episodeID: episode.id, jobID: job?.id)) {
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 4) {
                        if !feed.title.isEmpty { Text(verbatim: feed.title).lineLimit(1) }
                        if let date = episode.publicationDate {
                            if !feed.title.isEmpty { Text(verbatim: "·") }
                            Text(verbatim: Self.shortDate(date)).fixedSize()
                        }
                    }.font(.caption).foregroundStyle(.secondary)
                    Text(verbatim: title.hasPrefix(prefix) ? String(title.dropFirst(prefix.count)) : title)
                        .font(.subheadline).fontWeight(untouched ? .semibold : .regular).lineLimit(3)
                        .foregroundStyle(studied ? .secondary : .primary)
                    HStack(spacing: 10) {
                        Label { Text(verbatim: status) } icon: { statusIcon(job: job, pending: pending, studied: studied) }
                            .foregroundStyle(untouched ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
                        if let translated, translated.translated < translated.total {
                            Text(verbatim: "\(translated.translated.formatted()) / \(translated.total.formatted())").monospacedDigit()
                        }
                        if let starred, starred > 0 {
                            Label { Text(verbatim: starred.formatted()) } icon: { Image(systemName: "star.fill").foregroundStyle(.yellow) }
                        }
                    }.font(.caption).foregroundStyle(.secondary).labelStyle(CompactLabelStyle())
                }.frame(maxWidth: .infinity, minHeight: 44, alignment: .leading).padding(.vertical, 2)
                    .contentShape(Rectangle())
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(Text(verbatim: ([title.hasPrefix(prefix) ? title : prefix + title]
                        + (episode.publicationDate.map { [$0.formatted(date: .long, time: .omitted)] } ?? [])
                        + [state] + (studied ? [status] : [])
                        + (translated.map { [AppL10n.text("podcast.coverage.translated", $0.translated, $0.total)] } ?? [])
                        + (starred.map { [AppL10n.text("podcast.coverage.starred", $0)] } ?? [])).joined(separator: ", ")))
            }.buttonStyle(.plain).accessibilityIdentifier("podcast-overview-" + feed.id + "-" + episode.id)
            if pending { ProgressView() }
            if let job, job.active {
                ProgressView(value: job.displayProgress).accessibilityLabel(Text("podcast.stage.progress"))
                Button("podcast.cancel", role: .destructive) { Task { await action(job, "cancel") } }
                    .buttonStyle(.borderless).frame(minHeight: 44).disabled(busy || !model.session.canWrite)
            }
            if let job, job.translationPaused {
                translationDetails(job)
            } else if let job, job.canRetry {
                // Compact secondary action: the list is for scanning; keep a 44pt hit area without a tall capsule.
                Button { Task { await action(job, "retry") } } label: { Label(continueKey(job), systemImage: "arrow.clockwise").font(.footnote) }
                    .buttonStyle(.bordered).controlSize(.small).frame(minHeight: 44).contentShape(Rectangle())
                    .disabled(busy || !model.session.canWrite || !workerAvailable)
            }
            if let error = model.podcasts.episodeErrors[.init(feedID: feed.id, episodeID: episode.id)] {
                Text(verbatim: error).font(.caption).foregroundStyle(.secondary)
            }
            }
        }
    }
    @ViewBuilder private func statusIcon(job: PodcastJob?, pending: Bool, studied: Bool) -> some View {
        if studied {
            Image(systemName: "checkmark.seal")
        } else if pending || job?.active == true || job?.recovering == true {
            Image(systemName: "hourglass")
        } else if job?.translationPaused == true {
            Image(systemName: "pause.circle")
        } else if let job {
            switch job.state {
            case "completed": Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
            case "failed", "canceled": Image(systemName: "exclamationmark.circle").foregroundStyle(.orange)
            default: Image(systemName: "circle.dashed")
            }
        } else {
            Image(systemName: "circle.fill").imageScale(.small)
        }
    }
    private static func shortDate(_ date: Date) -> String {
        Calendar.current.isDate(date, equalTo: .now, toGranularity: .year)
            ? date.formatted(.dateTime.day().month(.abbreviated))
            : date.formatted(.dateTime.day().month(.abbreviated).year())
    }
    private func subscriptionStrip() -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 14) {
                ForEach(subscriptions) { subscription in
                    Button { sourceFeed = PodcastFeedRoute(id: subscription.id) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            PodcastArtwork(subscription: subscription, size: 84, client: { try api() })
                                .overlay(alignment: .topTrailing) {
                                    if subscription.refreshError != nil {
                                        Image(systemName: "exclamationmark.circle.fill").symbolRenderingMode(.multicolor)
                                            .padding(4)
                                    }
                                }
                            Text(verbatim: subscription.title.isEmpty ? subscription.url : subscription.title)
                                .font(.caption).lineLimit(2).multilineTextAlignment(.leading)
                                .frame(width: 84, alignment: .topLeading)
                        }.contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(Text(verbatim: (subscription.title.isEmpty ? subscription.url : subscription.title)
                        + (subscription.refreshError != nil ? ", " + AppL10n.text("podcast.refresh.failed") : "")))
                    .accessibilityAddTraits(.isButton)
                    .accessibilityIdentifier("podcast-all-" + subscription.id)
                    .contextMenu {
                        Button("podcast.unsubscribe", role: .destructive) { Task { await subscriptionAction(subscription, "delete") } }
                            .disabled(busy || !model.session.canWrite)
                    }
                }
            }.padding(.horizontal).padding(.vertical, 4)
        }
    }
    private func feedDetail(_ id: String, episodeID: String? = nil) -> AnyView {
        return AnyView(PodcastSubscriptionSnapshot(id: id) { feed in
        List {
            if let feed {
            if let message { Text(message).foregroundStyle(.secondary).accessibilityIdentifier("podcast.error") }
            if feed.refreshError != nil { Text("podcast.refresh.failed").font(.caption).foregroundStyle(.secondary) }
            if feed.episodes.isEmpty { Text("podcast.empty").foregroundStyle(.secondary) }
            ForEach(feed.episodes.filter { episodeID == nil || $0.id == episodeID }) { episode in
                VStack(alignment: .leading, spacing: 12) {
                    if episodeID != nil {
                        Text(feed.latestEpisodes.first?.id == episode.id ? LocalizedStringKey("podcast.latest") : LocalizedStringKey("podcast.episode"))
                            .font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
                    }
                    Text(episode.title.isEmpty ? episode.url : episode.title)
                        .font(.title2.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
                    if let date = episode.publicationDate {
                        Text(date, format: .dateTime.day().month(.wide).year())
                            .font(.subheadline).foregroundStyle(.secondary)
                            .accessibilityIdentifier("subscription-publication-" + episode.id)
                    }
                    if let duration = episode.duration { Text(duration).font(.caption).foregroundStyle(.secondary) }
                    let key = PodcastStore.EpisodeKey(feedID: feed.id, episodeID: episode.id)
                    let pending = model.podcasts.isPending(feedID: feed.id, episodeID: episode.id)
                    let matches = jobs.filter { $0.belongs(to: episode, feedID: feed.id) }
                    let linked = matches.isEmpty ? episode.preparation.map { [$0] } ?? [] : matches
                    ForEach(linked) { job in
                        NavigationLink { jobDetail(job) } label: {
                            HStack {
                                Label {
                                    Text(verbatim: job.state == "completed" ? AppL10n.text("podcast.imported") : jobStateLabel(job))
                                } icon: { Image(systemName: job.state == "completed" ? "checkmark.circle.fill" : "doc.text") }
                                if job.active { ProgressView() }
                            }.frame(maxWidth: .infinity, minHeight: 44)
                        }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("subscription-imported-" + episode.id)
                        if let progress = job.displayProgress { ProgressView(value: progress) }
                        if job.translationPaused {
                            translationDetails(job)
                        } else if job.canRetry {
                            if job.state == "failed" { Text("podcast.failed").font(.caption).foregroundStyle(.secondary) }
                            Button { Task { await action(job, "retry") } } label: { Label(continueKey(job), systemImage: "arrow.clockwise").frame(minHeight: 44).contentShape(Rectangle()) }.buttonStyle(.bordered).disabled(busy || !model.session.canWrite || !workerAvailable)
                        }
                    }
                    if let error = model.podcasts.episodeErrors[key] { Text(verbatim: error).font(.caption).foregroundStyle(.secondary) }
                    if linked.isEmpty {
                        Button {
                            model.preparePodcast(episode, feedID: feed.id, source: source)
                        } label: {
                            HStack {
                                if pending { ProgressView() }
                                Label(pending ? LocalizedStringKey("podcast.state.queued") : LocalizedStringKey("podcast.prepare"), systemImage: "square.and.arrow.down")
                            }.frame(maxWidth: .infinity, minHeight: 44)
                        }
                        .buttonStyle(.borderedProminent)
                        .disabled(!model.session.canWrite || pending || !workerAvailable)
                        .accessibilityIdentifier("podcast-prepare-" + episode.id)
                    }
                }.padding(.vertical, 4)
            }
            Section {
                if episodeID != nil {
                    NavigationLink { feedDetail(id) } label: {
                        Label("podcast.all.episodes", systemImage: "list.bullet").frame(minHeight: 44)
                    }.accessibilityIdentifier("subscription-all-episodes")
                }
            } footer: {
                if let date = feed.lastRefresh {
                    (Text("podcast.refresh.updated") + Text(verbatim: " ") + Text(date, format: .dateTime.month(.abbreviated).day().hour().minute()))
                        .accessibilityIdentifier("subscription-updated")
                }
            }
            }
        }
        .listStyle(.insetGrouped)
        #if targetEnvironment(simulator)
        .modifier(SubscriptionAuditOverlay())
        #endif
        .contentMargins(.top, 12, for: .scrollContent)
        .navigationTitle(feed?.title ?? AppL10n.text("podcast.title")).navigationBarTitleDisplayMode(.inline)
        .modifier(PodcastSubscriptionActions(feed: feed, busy: busy,
                    refreshing: model.podcasts.feedRefreshing || feed?.refreshing == true,
                    canWrite: model.session.canWrite) { action in
            if let feed { await subscriptionAction(feed, action) }
        })
        })
    }
    private func jobDetail(_ original: PodcastJob) -> some View {
        let job = jobs.first { $0.id == original.id } ?? original
        let generation = model.session.generation
        let failed = !job.active && (job.state == "failed" || job.translationPending == true || !(job.error ?? "").isEmpty)
        let reader = readerSessions.state(for: job.id, generation: generation)
        let event = actionFailure?.jobID == job.id && actionFailure?.generation == generation ? actionFailure : nil
        return EpisodeReaderView(header: {
            if job.active {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 16) { preparationProgress(job); cancelPreparation(job) }
                    VStack(alignment: .leading, spacing: 8) { preparationProgress(job); cancelPreparation(job) }
                }
            } else if model.podcasts.recovering(job.id) {
                HStack { ProgressView(); Text("podcast.sending") }.frame(minHeight: 44)
            } else if job.translationPaused {
                HStack {
                    Text("podcast.translation.paused").font(.subheadline).foregroundStyle(.secondary)
                    Spacer()
                    translationDetails(job)
                }
            } else if !failed && job.state != "completed" {
                HStack {
                    Text(verbatim: jobStateLabel(job)).font(.subheadline).foregroundStyle(.secondary)
                    Spacer()
                    retryPreparation(job, generation: generation)
                }
            }
        }, recovery: {
            if failed && !job.translationPaused {
                retryPreparation(job, generation: generation)
                if let detail = job.error, !detail.isEmpty {
                    DisclosureGroup("podcast.technical_details") { Text(verbatim: detail).font(.caption) }
                }
            }
        }, title: model.podcasts.title(for: job), failure: failed && !job.translationPaused ? jobStateLabel(job) : nil,
           actionFailure: event, job: job, state: reader)
        .id(ObjectIdentifier(reader))
    }
    @ViewBuilder private func retryPreparation(_ job: PodcastJob, generation: Int) -> some View {
        if job.canRetry {
            Button { Task { await action(job, "retry", expectedGeneration: generation) } } label: {
                Label(continueKey(job), systemImage: "arrow.clockwise").frame(minHeight: 44).contentShape(Rectangle())
            }.buttonStyle(.bordered).disabled(busy || !model.session.canWrite || !workerAvailable)
        }
    }
    private func translationDetails(_ job: PodcastJob) -> some View {
        TranslationDetails(job: job, busy: busy) { generation in
            Task { await action(job, "retry", expectedGeneration: generation) }
        }
    }
    private func jobStateLabel(_ job: PodcastJob) -> String {
        if job.translationPaused { return AppL10n.text("podcast.translation.paused") }
        if job.recovering { return AppL10n.text("podcast.recovering") }
        if !job.active && (job.state == "failed" || job.translationPending == true) {
            let key = job.translationPending == true ? "podcast.uncertain" : job.errorCode == "provider_rejected" ? "podcast.provider_rejected" : "podcast.stopped"
            return AppL10n.text(key)
        }
        return stateLabel(job.state)
    }
    private func continueKey(_ job: PodcastJob) -> LocalizedStringKey {
        (job.coverage?.knownTotal ?? job.segments.count) > 0 ? "podcast.continue_translation" : "podcast.continue_preparation"
    }
    private func preparationProgress(_ job: PodcastJob) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: jobStateLabel(job)).font(.subheadline).foregroundStyle(.secondary)
                .fixedSize(horizontal: true, vertical: false)
            ProgressView(value: job.displayProgress)
                .accessibilityLabel(Text(verbatim: jobStateLabel(job)))
                .accessibilityIdentifier("podcast-detail-progress")
        }.frame(maxWidth: .infinity, alignment: .leading)
    }
    private func cancelPreparation(_ job: PodcastJob) -> some View {
        Button("podcast.cancel", role: .cancel) {
            let generation = model.session.generation
            Task { await action(job, "cancel", expectedGeneration: generation) }
        }
            .buttonStyle(.bordered).frame(minHeight: 44)
            .disabled(busy || !model.session.canWrite)
            .accessibilityIdentifier("podcast-detail-cancel")
    }
    private func stateLabel(_ state: String) -> String {
        switch state {
        case "queued": AppL10n.text("podcast.state.queued")
        case "fetching", "downloading": AppL10n.text("podcast.state.fetching")
        case "transcribing": AppL10n.text("podcast.state.transcribing")
        case "translating": AppL10n.text("podcast.state.translating")
        case "completed": AppL10n.text("podcast.state.ready")
        case "failed": AppL10n.text("podcast.state.failed")
        case "canceled": AppL10n.text("podcast.state.cancelled")
        default: AppL10n.text("podcast.state.unknown")
        }
    }
    private func loadInbox() { shared = (try? PodcastShareInbox.items()) ?? [] }
    private func isCurrent(_ generation: Int) -> Bool {
        !Task.isCancelled && model.session.phase == .signedIn && generation == model.session.generation
    }
    @MainActor private func refresh() async {
        let generation = model.session.generation
        await model.refreshPodcasts()
        guard isCurrent(generation) else { return }
        message = model.podcasts.message
        if message == nil { actionFailure = nil }
    }

    @MainActor private func enqueue(episodeURL: String? = nil) async {
        guard model.session.canWrite, !busy, workerAvailable, (try? PodcastShareURL(episodeURL ?? url)) != nil else { return }
        let generation = model.session.generation
        busy = true; defer { if isCurrent(generation) { busy = false } }
        do {
            _ = try await api().enqueue(url: episodeURL ?? url, source: source)
            guard isCurrent(generation) else { return }
            if episodeURL == nil { finishAdd() }
            message = nil; await refresh()
        } catch {
            if isCurrent(generation) {
                if episodeURL == nil { addError = AppL10n.text("podcast.failed") }
                else { message = AppL10n.text("podcast.failed") }
            }
        }
    }
    private func finishAdd() {
        if let selectedShare, selectedShare.url == url { try? PodcastShareInbox.remove(selectedShare) }
        selectedShare = nil; url = ""; addError = nil; showAdd = false; loadInbox()
    }
    @MainActor private func subscribe() async {
        guard model.session.canWrite, !busy, (try? PodcastShareURL(url)) != nil else { return }
        let generation = model.session.generation
        busy = true; defer { if isCurrent(generation) { busy = false } }
        do {
            _ = try await api().subscribe(url: url)
            guard isCurrent(generation) else { return }
            finishAdd(); message = nil; await refresh()
        } catch { if isCurrent(generation) { addError = AppL10n.text("podcast.source.failed") } }
    }
    @MainActor private func subscriptionAction(_ subscription: PodcastSubscription, _ action: String) async {
        guard model.session.canWrite, !busy else { return }
        let generation = model.session.generation
        busy = true; defer { if isCurrent(generation) { busy = false } }
        do {
            try await api().subscriptionAction(id: subscription.id, action: action)
            guard isCurrent(generation) else { return }
            if action == "delete", sourceFeed?.id == subscription.id { sourceFeed = nil }
            message = nil; await refresh()
        } catch { if isCurrent(generation) { message = AppL10n.text("podcast.source.failed") } }
    }
    @MainActor private func action(_ job: PodcastJob, _ action: String, expectedGeneration: Int? = nil) async {
        guard model.session.canWrite, !busy,
              expectedGeneration == nil || expectedGeneration == model.session.generation else { return }
        if action == "retry", job.translationPaused {
            guard let current = jobs.first(where: { $0.id == job.id }), current.translationPaused,
                  current.canRetry, current.attempts == job.attempts, workerAvailable else { return }
        }
        let generation = model.session.generation
        busy = true; defer { if isCurrent(generation) { busy = false } }
        actionFailure = nil
        do {
            try await api().action(id: job.id, action: action)
            guard isCurrent(generation) else { return }
            await refresh()
            if isCurrent(generation), let message {
                actionFailure = EpisodeActionFailure(jobID: job.id, generation: generation, message: message)
            }
        } catch {
            if isCurrent(generation) {
                let errorMessage = AppL10n.text("podcast.failed")
                message = errorMessage
                actionFailure = EpisodeActionFailure(jobID: job.id, generation: generation, message: errorMessage)
            }
        }
    }
}

/// Memory-only decoded covers. Network sessions stay ephemeral; this only keeps
/// re-rendered rows from refetching and blinking. Keys carry the session
/// generation, so sign-out or an owner switch never reuses a previous owner's cover.
@MainActor private enum PodcastArtworkCache {
    static let images: NSCache<NSString, UIImage> = { let c = NSCache<NSString, UIImage>(); c.countLimit = 300; return c }()
    static func key(generation: Int, subscription: PodcastSubscription, episode: PodcastEpisode?, size: CGFloat) -> NSString {
        [String(generation), subscription.id, subscription.artworkURL ?? "", episode?.id ?? "", episode?.artworkURL ?? "", String(Int(size))].joined(separator: "\u{0}") as NSString
    }
}

private extension PodcastJob {
    var translationCounts: (done: Int, total: Int)? {
        let total = coverage?.knownTotal ?? segments.count
        guard total > 0 else { return nil }
        if let done = coverage?.translatedSegments, (0...total).contains(done) { return (done, total) }
        guard segments.count == total else { return nil }
        return (segments.filter { !($0.translation ?? "").isEmpty }.count, total)
    }

    var translationPaused: Bool {
        guard !active, !finalReductionCandidate else { return false }
        if translationRecovery != nil { return true }
        guard state == "failed" || translationPending == true else { return false }
        if let counts = translationCounts { return counts.done < counts.total }
        return translationPending == true || coverage?.knownTotal != nil
    }
}

private struct TranslationDetails: View {
    @Environment(AppModel.self) private var model
    let job: PodcastJob
    let busy: Bool
    let retry: (Int) -> Void
    @State private var selection: Selection?

    private struct Selection: Identifiable {
        let id = UUID()
        let generation: Int
        let job: PodcastJob
    }

    private func isCurrent(_ snapshot: Selection) -> Bool {
        guard snapshot.generation == model.session.generation,
              job.id == snapshot.job.id, let current = model.podcasts.jobs.first(where: { $0.id == job.id }) else { return false }
        return current.translationPaused && current.translationRecovery == snapshot.job.translationRecovery &&
            current.canRetry == snapshot.job.canRetry && current.attempts == snapshot.job.attempts
    }

    var body: some View {
        Button {
            selection = Selection(generation: model.session.generation, job: job)
        } label: {
            Text("podcast.translation.details").font(.subheadline).frame(minHeight: 44).contentShape(Rectangle())
        }.buttonStyle(.borderless).accessibilityIdentifier("translation-details")
        .sheet(item: $selection) { snapshot in
            NavigationStack {
                ScrollView {
                    VStack(alignment: .leading, spacing: 18) {
                        if let counts = snapshot.job.translationCounts {
                            VStack(alignment: .leading, spacing: 8) {
                                Text(verbatim: AppL10n.text("podcast.coverage.translated", counts.done, counts.total))
                                    .font(.subheadline.weight(.medium)).monospacedDigit()
                                ProgressView(value: Double(counts.done), total: Double(counts.total))
                                    .accessibilityHidden(true)
                            }
                        }
                        if model.podcasts.recoveryNeedsRead.contains(job.id) {
                            Text("podcast.not_confirmed")
                            Button("podcast.check") { Task { await model.refreshPodcasts() } }
                                .disabled(!model.session.canWrite || model.podcasts.phase == .loading)
                        } else if snapshot.job.translationRecovery != nil || snapshot.job.canRetry {
                            Text("podcast.translation.remaining").foregroundStyle(.secondary)
                            if let offer = snapshot.job.translationRecovery, !offer.blocked.isEmpty {
                                Text("podcast.translation.retry_quota").font(.footnote)
                            }
                            if model.podcasts.recoveryErrors.contains(job.id) { Text("podcast.not_confirmed").font(.footnote) }
                            Button {
                                guard selection?.id == snapshot.id, isCurrent(snapshot), !busy, model.session.canWrite, model.podcasts.workerAvailable,
                                      !model.podcasts.recovering(job.id), !model.podcasts.recoveryNeedsRead.contains(job.id) else { return }
                                selection = nil
                                if let offer = snapshot.job.translationRecovery {
                                    model.confirmTranslation(job.id, offer: offer, generation: snapshot.generation)
                                } else {
                                    retry(snapshot.generation)
                                }
                            } label: {
                                Text("podcast.continue_translation").frame(maxWidth: .infinity, minHeight: 44)
                            }.buttonStyle(.borderedProminent).accessibilityIdentifier("translation-continue")
                                .disabled(!isCurrent(snapshot) || busy || !model.session.canWrite || !model.podcasts.workerAvailable || model.podcasts.recovering(job.id))
                        } else {
                            Text("podcast.translation.unavailable").foregroundStyle(.secondary)
                        }
                    }.frame(maxWidth: .infinity, alignment: .leading).padding(24)
                }.navigationTitle("podcast.translation.paused").navigationBarTitleDisplayMode(.inline)
                .toolbar { ToolbarItem(placement: .cancellationAction) {
                    Button("episode.close") { selection = nil }.accessibilityIdentifier("translation-close")
                } }
            }.presentationDetents([.medium, .large])
        }
        .onChange(of: job.translationRecovery) { selection = nil }
        .onChange(of: model.session.generation) { selection = nil }
    }
}

private struct PodcastArtwork: View {
    @Environment(AppModel.self) private var model
    let subscription: PodcastSubscription
    var episode: PodcastEpisode? = nil
    var size: CGFloat = 52
    let client: () throws -> PodcastAPI
    @State private var image: UIImage?
    @State private var imageKey: NSString?

    var body: some View {
        Group {
            if let image = image ?? PodcastArtworkCache.images.object(forKey: PodcastArtworkCache.key(generation: model.session.generation, subscription: subscription, episode: episode, size: size)) { Image(uiImage: image).resizable().scaledToFill() }
            else { Image(systemName: "headphones").font(.title2).foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity).background(.quaternary) }
        }
        .frame(width: size, height: size).clipShape(RoundedRectangle(cornerRadius: size > 60 ? 12 : 8)).accessibilityHidden(true)
        .task(id: [String(model.session.generation), subscription.id, episode?.id ?? "", episode?.artworkURL ?? "", subscription.artworkURL ?? ""]) {
            let generation = model.session.generation
            let key = PodcastArtworkCache.key(generation: generation, subscription: subscription, episode: episode, size: size)
            if imageKey == key, image != nil { return }
            if let cached = PodcastArtworkCache.images.object(forKey: key) { image = cached; imageKey = key; return }
            image = nil; imageKey = nil
            guard let api = try? client() else { return }
            // Podcast cover first so every episode row is recognizable by its show.
            let candidates: [String?] = (subscription.artworkURL != nil ? [nil] : []) + (episode?.artworkURL != nil ? [episode?.id] : [])
            for episodeID in candidates {
              do {
                guard !Task.isCancelled, model.session.generation == generation else { return }
                let data = try await api.artwork(id: subscription.id, episodeID: episodeID)
                guard !Task.isCancelled, model.session.generation == generation else { return }
                guard let source = CGImageSourceCreateWithData(data as CFData, nil),
                      let thumbnail = CGImageSourceCreateThumbnailAtIndex(source, 0, [
                        kCGImageSourceCreateThumbnailFromImageAlways: true,
                        kCGImageSourceThumbnailMaxPixelSize: Int(size * 3),
                        kCGImageSourceCreateThumbnailWithTransform: true
                      ] as CFDictionary) else { continue }
                let decoded = UIImage(cgImage: thumbnail)
                PodcastArtworkCache.images.setObject(decoded, forKey: key)
                image = decoded; imageKey = key
                return
              } catch { if Task.isCancelled { return } }
            }
        }
    }
}

private struct CompactLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(spacing: 3) { configuration.icon; configuration.title }
    }
}

private struct PodcastSubscriptionSnapshot<Content: View>: View {
    @Environment(AppModel.self) private var model
    let id: String
    @ViewBuilder let content: (PodcastSubscription?) -> Content

    var body: some View {
        content(model.podcasts.subscriptions.first { $0.id == id })
    }
}

/// Each destination owns its confirmation and dismissal, including the full list route.
private struct PodcastSubscriptionActions: ViewModifier {
    @Environment(\.dismiss) private var dismiss
    @State private var confirmUnsubscribe = false
    let feed: PodcastSubscription?
    let busy: Bool
    let refreshing: Bool
    let canWrite: Bool
    let action: @MainActor (String) async -> Void

    func body(content: Content) -> some View {
        content
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    if busy { ProgressView().accessibilityIdentifier("podcast.feed.busy") }
                    else {
                        Menu {
                            Button("podcast.feed.refresh", systemImage: "arrow.clockwise") { Task { await action("refresh") } }
                                .disabled(refreshing || !canWrite)
                            Button("podcast.unsubscribe", systemImage: "minus.circle", role: .destructive) { confirmUnsubscribe = true }
                                .disabled(!canWrite)
                        } label: { Label("podcast.subscription.actions", systemImage: "ellipsis") }
                        .accessibilityIdentifier("subscription-actions")
                    }
                }
            }
            .alert("podcast.unsubscribe.confirm", isPresented: $confirmUnsubscribe) {
                Button("podcast.unsubscribe", role: .destructive) { Task { await action("delete") } }
                Button("Abbrechen", role: .cancel) {}
            } message: { Text("podcast.unsubscribe.hint") }
            .onChange(of: feed?.id) { previous, current in
                if previous != nil && current == nil { dismiss() }
            }
    }
}
