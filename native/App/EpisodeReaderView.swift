import SwiftUI
import KeineMagieCore

private struct SummaryRetryButton: View {
    let job: PodcastJob
    let kind: SummaryRetryKind
    let model: AppModel
    private enum Status { case checking, available, unavailable, submitting, unconfirmed }
    @State private var status = Status.checking
    @State private var request = UUID()
    @State private var confirming = false
    @State private var consent: AppModel.SummaryConsent?
    @State private var presented = false

    private var action: LocalizedStringKey {
        kind == .finalReduction ? "episode.summary.final.action" : "episode.summary.retry.action"
    }
    private var warning: LocalizedStringKey {
        switch kind {
        case .finalReduction: "episode.summary.final.warning"
        case .continuation: "episode.summary.retry.continuation"
        case .recovery: "episode.summary.retry.recovery"
        }
    }
    var body: some View {
        VStack(alignment: .leading) {
            switch status {
            case .available:
                Button(action) { confirming = true; request = UUID() }
                    .frame(minHeight: 44).disabled(confirming)
                    .accessibilityIdentifier(kind == .finalReduction ? "episode-final-reduction" : "episode-summary-retry")
            case .unavailable, .unconfirmed:
                Text(LocalizedStringKey(status == .unconfirmed ? "episode.summary.retry.unconfirmed" : "episode.summary.retry.unavailable"))
                    .foregroundStyle(.secondary)
                Button("episode.summary.final.unavailable") { request = UUID() }
                    .frame(minHeight: 44)
            case .checking, .submitting: ProgressView()
            }
        }
        .task(id: request) {
            let requested = confirming
            if status == .unavailable || status == .unconfirmed {
                status = .checking
                await model.refreshPodcasts()
                guard !Task.isCancelled else { return }
            }
            let offer = try? await model.summaryConsent(job)
            guard !Task.isCancelled else { return }
            confirming = false
            status = offer == nil ? .unavailable : .available
            if requested, let offer { consent = offer; presented = true }
            if requested && offer == nil { await model.refreshPodcasts() }
        }
        .alert(action, isPresented: $presented, presenting: consent) { value in
            Button("podcast.cancel", role: .cancel) { consent = nil }
            Button("episode.summary.final.confirm") {
                consent = nil; status = .submitting
                Task {
                    await model.confirmSummary(value)
                    // A surviving attention row is not proof of acceptance or refusal.
                    status = .unconfirmed
                }
            }
        } message: { _ in Text(warning) }
    }
}

struct EpisodeActionFailure: Equatable {
    let id = UUID()
    let jobID: String
    let generation: Int
    let message: String
}

struct EpisodeReaderView<Header: View, Recovery: View>: View {
    @ViewBuilder let header: () -> Header
    @ViewBuilder let recovery: () -> Recovery
    let title: String
    let failure: String?
    let actionFailure: EpisodeActionFailure?
    @State private var dismissed: Issue?
    @State private var showingDetails = false

    private struct Issue: Equatable {
        let status: String?
        let detail: String?
        let code: String?
        let attempts: Int?
        let offer: PodcastTranslationRecovery?
        let action: EpisodeActionFailure?
        let passageEvent: UUID?
        let learningEvent: UUID?
        let passage: String?
        let learning: String?
        let needsRead: Bool
        let recoveryFailed: Bool
    }
    private var issue: Issue? {
        let passage = section == "transcript" ? model.passageErrors[job.id] : nil
        // The durable summary state replaces a prior create error, including after a lost reply.
        let error = model.learningErrors[job.id]
        let hasSummaryStatus = job.summary?.state == "attention" || job.summary?.result != nil || job.active
        let load = section == "transcript" || (hasSummaryStatus && error == AppL10n.text("episode.summary.attention")) ? nil : error
        guard failure != nil || actionFailure != nil || passage != nil || load != nil else { return nil }
        return Issue(status: failure, detail: job.error, code: job.errorCode, attempts: job.attempts,
                     offer: job.translationRecovery, action: actionFailure,
                     passageEvent: passage == nil ? nil : model.passageFailureEvents[job.id],
                     learningEvent: load == nil ? nil : model.learningFailureEvents[job.id],
                     passage: passage, learning: load,
                     needsRead: model.podcasts.recoveryNeedsRead.contains(job.id),
                     recoveryFailed: model.podcasts.recoveryErrors.contains(job.id))
    }
    private var showBanner: Bool { issue != nil && issue != dismissed && !model.podcasts.recovering(job.id) }
    private func details() { editing = false; dismissed = issue; showingDetails = true }
    private var episodeHeader: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 0) {
                Text(verbatim: title).font(.headline).lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityAddTraits(.isHeader).accessibilityIdentifier("podcast-detail-title")
                if showBanner {
                    Color.clear.frame(width: 44, height: 44).accessibilityHidden(true)
                } else {
                    Button(action: details) {
                        Image(systemName: issue == nil ? "info.circle" : "exclamationmark.triangle")
                            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                            .frame(width: 44, height: 44).contentShape(Rectangle())
                    }.accessibilityLabel(Text(issue == nil ? "episode.info" : "episode.issue"))
                        .accessibilityIdentifier(issue == nil ? "episode-info" : "episode-error-indicator")
                }
            }.buttonStyle(.plain)
            header()
        }.padding(.horizontal)
    }
    private var banner: some View {
        let translationPaused = section == "summary" && job.translationPending == true && job.errorCode == "provider_outcome_uncertain" && job.summary != nil && job.translationRecovery == nil
        let status = translationPaused ? AppL10n.text("episode.summary.final.translation") : failure
        let message = issue?.passage ?? issue?.learning ?? actionFailure?.message ?? status
        let blocked = job.translationPending == true && job.translationRecovery == nil
            && issue?.passage == nil && issue?.learning == nil && actionFailure == nil
        return HStack(spacing: 0) {
            Button(action: details) {
                Label(blocked ? (translationPaused ? "episode.summary.final.translation" : "episode.blocked") : "episode.issue", systemImage: "exclamationmark.triangle.fill")
                    .font(.subheadline.weight(.medium)).lineLimit(1)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading).padding(.leading, 14).contentShape(Rectangle())
            }.accessibilityLabel(Text(verbatim: message ?? "")).accessibilityIdentifier("podcast-detail-error")
            Button { dismissed = issue } label: {
                Image(systemName: "xmark").frame(width: 44, height: 44).contentShape(Rectangle())
            }.accessibilityLabel(Text("episode.close")).accessibilityIdentifier("episode-dismiss-error")
        }.buttonStyle(.plain).dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16))
            .shadow(color: .black.opacity(0.12), radius: 5, y: 2).padding(.horizontal, 12)
    }
    private var detailSheet: some View {
        NavigationStack {
            List {
                Text(verbatim: title).font(.headline).textSelection(.enabled)
                if let issue {
                    if let action = issue.action { Text(verbatim: action.message) }
                    if let status = issue.status { Text(verbatim: status) }
                    recovery()
                    if let error = issue.passage ?? issue.learning {
                        Text(verbatim: error)
                        Button("podcast.retry") { [generation = model.session.generation] in
                            showingDetails = false
                            dismissed = nil
                            Task {
                                guard generation == model.session.generation, model.session.canWrite else { return }
                                if issue.passage != nil { await model.loadPassageGroups(job) }
                                else { await model.loadEpisodeLearning(job) }
                            }
                        }.disabled(!model.session.canWrite)
                    }
                }
                if section == "transcript", job.state == "completed", !job.segments.isEmpty {
                    let studied = learning?.passageGroups?.studiedAt != nil
                    Button { [generation = model.session.generation] in
                        Task {
                            guard generation == model.session.generation else { return }
                            await model.markEpisodeStudied(job)
                        }
                    } label: {
                        Label { Text(studied ? "episode.studied" : "episode.mark.studied", tableName: "PodcastStudy") }
                            icon: { Image(systemName: studied ? "checkmark.circle.fill" : "circle") }
                            .frame(minHeight: 44)
                    }.disabled(studied || !canSavePassage)
                        .accessibilityIdentifier(studied ? "episode-studied" : "episode-mark-studied")
                }
                if !job.segments.isEmpty {
                    Text("episode.transcript.only")
                    if !job.annotationReady { Text("episode.raw.readonly") }
                    else if !(job.sourceVersion ?? "").isEmpty { Text("episode.canonical.reading") }
                }
            }.navigationTitle("episode.info").navigationBarTitleDisplayMode(.inline)
                .toolbar { ToolbarItem(placement: .confirmationAction) {
                    Button("episode.close") { showingDetails = false }.accessibilityIdentifier("episode-done")
                } }
        }.presentationDetents([.medium, .large])
    }
    @Environment(AppModel.self) private var model
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.verticalSizeClass) private var verticalSizeClass
    private var scrollsTools: Bool { dynamicTypeSize.isAccessibilitySize || verticalSizeClass == .compact }
    let job: PodcastJob
    @Bindable var state: EpisodeReaderState
    private let sections = ["summary", "vocabulary", "recommendations", "transcript"]
    private var section: String { get { state.section } nonmutating set { state.section = newValue } }
    private var visited: Set<String> { get { state.visited } nonmutating set { state.visited = newValue } }
    private var query: String { state.query }
    private var time: String { state.time }
    private var timeline: Double { get { state.timeline } nonmutating set { state.timeline = newValue } }
    private var selected: Int? { get { state.selected } nonmutating set { state.selected = newValue } }
    private var match: Int { get { state.match } nonmutating set { state.match = newValue } }
    private var returnSection: String? { get { state.returnSection } nonmutating set { state.returnSection = newValue } }
    private var timelineEnd: Double { job.segments.map(\.end).filter { $0.isFinite && $0 > 0 }.max() ?? 0 }
    @State private var readerWidth: CGFloat = 0
    @State private var showProfile = false
    @State private var vocabularyDraft: EpisodeVocabularyDraft?
    @State private var creatingSummary = false
    @FocusState private var editing: Bool
    private var learning: EpisodeLearning? { model.episodeLearning[job.id] }
    private var matches: [Int] { EpisodeNavigation.matches(query, segments: job.segments) }
    // Windowed rows keep 2113+ segments responsive; stable server array indices are the identity.
    private var visible: Range<Int> { state.visibleRange(segmentCount: job.segments.count) }
    var body: some View {
        VStack(spacing: 0) {
            if !scrollsTools {
                episodeHeader
            }
            ZStack {
                // Stable visited slots retain each native list and its reading position.
                panel("transcript")
                panel("summary")
                panel("vocabulary")
                panel("recommendations")
            }
        }
        .overlay(alignment: .top) { if showBanner { banner } }
        .sheet(isPresented: $showingDetails) { detailSheet }
        .onChange(of: issue) { _, next in
            if next == nil { dismissed = nil }
        }
        .onChange(of: model.podcasts.recovering(job.id)) { _, pending in
            if pending { dismissed = nil }
        }
        .onChange(of: job.active) { _, active in if active { showingDetails = false } }
        .onChange(of: section) { _, key in editing = false; visited.insert(key) }
        .navigationTitle(Text(verbatim: "")).navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .principal) {
                #if targetEnvironment(simulator)
                if ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "episode-review-narrow" {
                    sectionSelector.frame(width: 176)
                } else {
                    sectionSelector
                }
                #else
                sectionSelector
                #endif
            }
        }
        .sheet(isPresented: $showProfile) { LearningProfileView(initialLanguage: job.sourceLanguage) }
        .task(id: "\(job.id)-\(model.session.generation)-\(model.session.canWrite)") { await model.loadEpisodeLearning(job) }
        .background(GeometryReader { geometry in
            Color.clear.onAppear { readerWidth = geometry.size.width }
                .onChange(of: geometry.size.width) { _, width in readerWidth = width }
        })
        .sheet(item: $vocabularyDraft) { draft in
            EpisodeVocabularyForm(draft: draft) { term in
                await model.saveEpisodeVocabulary(draft, term: term)
            }
        }
        .task(id: "passages-\(job.id)-\(model.session.generation)-\(model.session.canWrite)") { await model.loadPassageGroups(job) }
    }
    private func symbol(for key: String) -> String {
        switch key {
        case "summary": "doc.text"
        case "vocabulary": "book"
        case "recommendations": "lightbulb"
        default: "text.alignleft"
        }
    }

    private func sectionButtons(width: CGFloat) -> some View {
        HStack(spacing: 0) {
            ForEach(sections, id: \.self) { key in
                Button { state.section = key } label: {
                    Image(systemName: symbol(for: key))
                        .font(.system(size: 18, weight: .medium))
                        .foregroundStyle(section == key ? Color.accentColor : .primary)
                        .frame(width: width, height: 36)
                        .background(section == key ? Color.accentColor.opacity(0.16) : .clear, in: Capsule())
                        .frame(height: 44)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel(Text(LocalizedStringKey("episode." + key)))
                .accessibilityIdentifier("episode-section-" + key)
                .accessibilityAddTraits(section == key ? .isSelected : [])
            }
        }
        .buttonStyle(.plain)
        .fixedSize()
    }

    private var sectionSelector: some View {
        ViewThatFits(in: .horizontal) {
            sectionButtons(width: 48)
            sectionButtons(width: 44)
            // Only use a checked menu when four minimum-size targets cannot fit.
            Menu {
                Picker("podcast.episode", selection: $state.section) {
                    ForEach(sections, id: \.self) { key in
                        Label(LocalizedStringKey("episode." + key), systemImage: symbol(for: key))
                            .accessibilityIdentifier("episode-section-" + key)
                            .accessibilityAddTraits(section == key ? .isSelected : [])
                            .tag(key)
                    }
                }
            } label: {
                Label(LocalizedStringKey("episode." + section), systemImage: "list.bullet.circle")
                    .labelStyle(.iconOnly).frame(width: 44, height: 44)
            }
        }
    }
    @ViewBuilder private var scrollingHeader: some View {
        if scrollsTools {
            episodeHeader.listRowInsets(EdgeInsets()).listRowSeparator(.hidden)
        }
    }
    @ViewBuilder private func panel(_ key: String) -> some View {
        if visited.contains(key) {
            EpisodeMountedPanel(active: section == key, content:
                VStack(spacing: 0) {
                    if key == "transcript" {
                        if job.segments.isEmpty {
                            if scrollsTools {
                                List {
                                    scrollingHeader
                                    ContentUnavailableView { Label("episode.no.transcript", systemImage: "text.alignleft") }
                                        .listRowSeparator(.hidden)
                                }.listStyle(.plain)
                            } else {
                                ContentUnavailableView { Label("episode.no.transcript", systemImage: "text.alignleft") }
                            }
                        } else { transcript }
                    } else { learningList(key) }
                }.environment(model)
            )
        }
    }
    private func learningList(_ section: String) -> some View {
        List {
            scrollingHeader
            if section == "summary" {
                if let result = learning?.analysis?.result ?? job.summary?.result {
                    ForEach(result.narrative.indices, id: \.self) { point(result.narrative[$0]) }
                    ForEach(result.topics.indices, id: \.self) { index in
                        Section(result.topics[index].title) {
                            ForEach(result.topics[index].keyPoints.indices, id: \.self) { point(result.topics[index].keyPoints[$0]) }
                        }
                    }
                } else {
                    if job.active && job.summary != nil {
                        Text("episode.summary.running").foregroundStyle(.secondary)
                    } else {
                        if job.summary?.state == "attention" {
                            if job.summary?.errorCode == "summary_outcome_unknown" {
                                Text("episode.summary.retry.unknown").foregroundStyle(.secondary)
                            } else {
                                Text("episode.summary.attention").foregroundStyle(.secondary)
                            }
                            if let kind = job.summaryRetryKind, model.session.canWrite, self.section == "summary" {
                                SummaryRetryButton(job: job, kind: kind, model: model)
                                    .id("\(model.session.generation)-\(job.id)-\(job.sourceVersion ?? "")-\(kind.rawValue)")
                            }
                        } else {
                            Text(learning?.analysis == nil ? "episode.not.loaded" : "episode.not.generated").foregroundStyle(.secondary)
                        }
                        if job.canCreateSummary, model.session.canWrite {
                            Button("episode.summary.create") {
                                creatingSummary = true
                                Task { await model.createEpisodeSummary(job); creatingSummary = false }
                            }.frame(minHeight: 44).disabled(creatingSummary).accessibilityIdentifier("episode-summary-create")
                        }
                    }
                }
            } else if section == "vocabulary" {
                if let items = learning?.vocabulary {
                    if items.isEmpty { Text("episode.no.words").foregroundStyle(.secondary) }
                    ForEach(items) { item in
                        VStack(alignment: .leading, spacing: 8) {
                            HStack { Text(item.term).font(.headline); if item.favorite { Image(systemName: "star.fill").accessibilityLabel(Text("episode.favorite")) } }
                            Text(item.translation)
                            Text(LocalizedStringKey("episode.status." + item.status)).font(.caption).foregroundStyle(.secondary)
                            citation(item.citation)
                        }
                    }
                } else { Text("episode.not.loaded").foregroundStyle(.secondary) }
            } else {
                Button("episode.profile") { showProfile = true }.frame(minHeight: 44)
                    .accessibilityIdentifier("episode-profile")
                let items = learning?.analysis?.result?.recommendations ?? []
                if items.isEmpty { Text("episode.no.recommendations").foregroundStyle(.secondary) }
                ForEach(items.indices, id: \.self) { index in
                    let item = items[index]
                    VStack(alignment: .leading, spacing: 8) {
                        Text(item.term + " · " + item.cefr).font(.headline)
                        Text(item.translation); Text(item.reason).foregroundStyle(.secondary)
                        citation(item.citation)
                    }
                }
            }
        }.listStyle(.plain)
        .refreshable { [generation = model.session.generation] in
            await Task { @MainActor in
                guard generation == model.session.generation, model.session.canWrite else { return }
                await model.loadEpisodeLearning(job)
            }.value
        }
    }
    private func point(_ value: LearningPoint) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(value.text).textSelection(.enabled)
            ForEach(value.citations.indices, id: \.self) { citation(value.citations[$0]) }
        }
    }
    @ViewBuilder private func citation(_ value: LearningCitation) -> some View {
        if value.valid(in: job.segments) {
            Button {
                returnSection = section; section = "transcript"; selected = value.segmentID
            } label: {
                Text(EpisodeNavigation.timestamp(job.segments[value.segmentID].start) + " · " + value.quote)
                    .font(.subheadline).multilineTextAlignment(.leading).frame(minHeight: 44, alignment: .leading)
            }.buttonStyle(.borderless).accessibilityIdentifier("episode-citation-\(value.segmentID)")
        }
    }
    private var timeButton: some View {
        Button { state.tool = .time } label: {
            Text(verbatim: EpisodeNavigation.timestamp(timeline)).monospacedDigit()
                .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
        }.accessibilityLabel(Text("episode.time")).accessibilityValue(Text(verbatim: EpisodeNavigation.timestamp(timeline)))
            .accessibilityHint(Text("episode.transcript.only")).accessibilityIdentifier("episode-open-time")
    }
    private var searchButton: some View {
        Button { state.tool = .search } label: {
            Image(systemName: "magnifyingglass").font(.body).dynamicTypeSize(...DynamicTypeSize.xxxLarge).frame(width: 44, height: 44).contentShape(Rectangle())
        }.accessibilityLabel(Text("episode.search")).accessibilityIdentifier("episode-open-search")
    }
    private var slider: some View {
        Slider(value: $state.timeline, in: 0...timelineEnd, onEditingChanged: { changing in
            if !changing { editing = false; selected = EpisodeNavigation.index(at: EpisodeNavigation.timestamp(timeline), segments: job.segments) }
        }).accessibilityLabel(Text("episode.time")).accessibilityHint(Text("episode.transcript.only"))
            .accessibilityValue(Text(verbatim: EpisodeNavigation.timestamp(timeline)))
            .accessibilityIdentifier("episode-timeline").frame(minHeight: 44)
    }
    private var endTime: some View {
        Text(verbatim: EpisodeNavigation.timestamp(timelineEnd)).monospacedDigit().foregroundStyle(.secondary)
    }
    private var closeTools: some View {
        Button { editing = false; state.tool = nil } label: {
            Image(systemName: "xmark").frame(width: 44, height: 44).contentShape(Rectangle())
        }.accessibilityLabel(Text("episode.close")).accessibilityIdentifier("episode-close-tools")
    }
    private var searchField: some View {
        TextField("episode.search", text: $state.query).focused($editing).textInputAutocapitalization(.never)
            .accessibilityIdentifier("episode-search").frame(minHeight: 44).submitLabel(.search)
            .onSubmit { moveMatch(1) }
    }
    private func jump() {
        guard let index = EpisodeNavigation.index(at: time, segments: job.segments) else { return }
        editing = false; state.tool = nil; selected = index
    }
    private var transcriptTools: some View {
        VStack(spacing: 0) {
            if timelineEnd > 0 {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 6) { timeButton.fixedSize(); slider.frame(minWidth: 100); endTime.fixedSize(); searchButton }
                    VStack(spacing: 0) {
                        HStack { timeButton; Spacer(); endTime; searchButton }
                        slider
                    }
                }.font(.subheadline)
            } else {
                HStack { timeButton; Spacer(); searchButton }
            }
            switch state.tool {
            case .search:
                if dynamicTypeSize.isAccessibilitySize { searchField }
                HStack(spacing: 0) {
                    if !dynamicTypeSize.isAccessibilitySize { searchField }
                    Button { moveMatch(-1) } label: { Image(systemName: "chevron.up").frame(width: 44, height: 44) }
                        .accessibilityLabel(Text("episode.previous.match")).accessibilityIdentifier("episode-previous-match").disabled(matches.isEmpty)
                    Button { moveMatch(1) } label: { Image(systemName: "chevron.down").frame(width: 44, height: 44) }
                        .accessibilityLabel(Text("episode.next.match")).accessibilityIdentifier("episode-next-match").disabled(matches.isEmpty)
                    closeTools
                }
                if !query.isEmpty { Text(matches.isEmpty ? AppL10n.text("episode.no.matches") : "\(max(0, match + 1)) / \(matches.count)").font(.caption).foregroundStyle(.secondary) }
            case .time:
                HStack {
                    TextField("00:00", text: $state.time).focused($editing).keyboardType(.numbersAndPunctuation)
                        .accessibilityLabel(Text("episode.time")).accessibilityIdentifier("episode-time").frame(minHeight: 44)
                        .onSubmit(jump)
                    Button("episode.jump", action: jump).frame(minWidth: 44, minHeight: 44)
                        .disabled(EpisodeNavigation.index(at: time, segments: job.segments) == nil).accessibilityIdentifier("episode-jump")
                    closeTools
                }
            case nil: EmptyView()
            }
        }.buttonStyle(.borderless).listRowInsets(EdgeInsets(top: 0, leading: 16, bottom: 0, trailing: 16))
            .onChange(of: state.tool) { _, value in editing = value != nil }
    }
    private var transcript: some View {
        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                List {
                    scrollingHeader
                    // Keep the full remaining reader viewport scrollable at every text size.
                    transcriptTools
                    if let returnSection { Button("episode.return") { section = returnSection; self.returnSection = nil }.frame(minHeight: 44) }
                    if visible.lowerBound > 0 { Button("episode.previous.segments") { selected = max(0, visible.lowerBound - 70) }.frame(minHeight: 44) }
                    ForEach(job.readingUnits.filter { $0.segmentIDs.contains(where: visible.contains) }, id: \.segmentIDs) { unit in
                        let index = unit.segmentIDs[0]
                        let last = unit.segmentIDs.last!
                        let mark = unit.markState(learning?.passageGroups?.starredIDs ?? [])
                        VStack(alignment: .leading, spacing: 8) {
                            HStack {
                                Text(EpisodeNavigation.timestamp(job.segments[index].start) + "–" + EpisodeNavigation.timestamp(job.segments[last].end))
                                    .font(.caption).monospacedDigit().foregroundStyle(.secondary)
                                Spacer()
                                Button { savePassage(index, starred: mark == .all) } label: {
                                    Image(systemName: mark == .mixed ? "star.leadinghalf.filled" : mark == .all ? "star.fill" : "star")
                                        .frame(width: 44, height: 44)
                                }.buttonStyle(.borderless).disabled(!canSavePassage)
                                    .accessibilityLabel(Text("episode.favorite"))
                                    .accessibilityValue(Text(LocalizedStringKey(mark == .mixed ? "episode.mark.mixed" : mark == .all ? "episode.mark.saved" : "episode.mark.unsaved")))
                                    .accessibilityIdentifier("episode-star-\(index)")
                                Menu {
                                    Button("episode.copy.original") { UIPasteboard.general.string = unit.segmentIDs.map { job.segments[$0].text }.joined(separator: "\n") }
                                    if unit.segmentIDs.count == 1, job.annotationReady {
                                        Button("episode.save.word") { vocabularyDraft = model.captureEpisodeVocabulary(job, unit: unit, segment: index, term: "", range: nil) }
                                    }
                                } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
                                    .accessibilityIdentifier("episode-unit-menu-\(index)")
                            }
                            VStack(alignment: .leading, spacing: 12) {
                                ForEach(unit.segmentIDs, id: \.self) { member in
                                    if readerWidth >= 700 && !dynamicTypeSize.isAccessibilitySize {
                                        HStack(alignment: .top, spacing: 20) {
                                            unitMember(unit, index: member, translated: false).frame(minWidth: 300, maxWidth: .infinity, alignment: .leading)
                                            unitMember(unit, index: member, translated: true).frame(minWidth: 300, maxWidth: .infinity, alignment: .leading)
                                        }
                                    } else {
                                        VStack(alignment: .leading, spacing: 12) {
                                            unitMember(unit, index: member, translated: false)
                                            unitMember(unit, index: member, translated: true)
                                        }
                                    }
                                }
                            }
                        }.padding(.vertical, 4).listRowBackground(unit.segmentIDs.contains(selected ?? -1) ? Color.accentColor.opacity(0.1) : nil)
                            .background(EpisodeRowMarker(index: index))
                            .id(index).accessibilityElement(children: .contain).accessibilityIdentifier("episode-segment-\(index)")
                    }
                    if visible.upperBound < job.segments.count { Button("episode.next.segments") { selected = visible.upperBound }.frame(minHeight: 44) }
                    if job.segments.isEmpty { Text("episode.no.transcript").foregroundStyle(.secondary) }
                }.listStyle(.plain)
                    .background(EpisodeListPositionObserver(state: state, active: section == "transcript", revision: state.navigationRevision) { index in
                        proxy.scrollTo(job.unitAnchor(min(max(0, index), max(0, job.segments.count - 1))), anchor: .top)
                    })
                    .onChange(of: state.navigationRevision) { _, _ in
                        if let value = selected, job.segments.indices.contains(value) { timeline = job.segments[value].start; proxy.scrollTo(job.unitAnchor(value), anchor: .top) }
                    }
                    .onChange(of: section) { _, value in
                        if value == "transcript", state.transcriptPosition == nil, let selected { proxy.scrollTo(job.unitAnchor(selected), anchor: .top) }
                    }
                    .onAppear { if state.transcriptPosition == nil, let selected, job.segments.indices.contains(selected) { timeline = job.segments[selected].start; proxy.scrollTo(job.unitAnchor(selected), anchor: .top) } }
            }
        }.onChange(of: query) { _, _ in match = -1 }
    }
    @ViewBuilder private func unitMember(_ unit: TranscriptUnit, index: Int, translated: Bool) -> some View {
        if translated {
            highlighted(job.segments[index].translation ?? "").foregroundStyle(.secondary)
                .textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
        } else {
            TranslationSelectableText(text: job.segments[index].text, actionTitle: AppL10n.text("episode.save.word"), clarify: job.annotationReady ? { range in
                guard let term = PodcastJob.exactUTF16(job.segments[index].text, range.location, NSMaxRange(range)) else { return }
                vocabularyDraft = model.captureEpisodeVocabulary(job, unit: unit, segment: index, term: term, range: range)
            } : nil, highlights: TranscriptSelection.matches(query, in: job.segments[index].text))
        }
    }
    private func highlighted(_ value: String) -> Text {
        // Search only highlights original rows; it never changes group adjacency.
        guard !query.isEmpty else { return Text(value) }
        var text = AttributedString(value)
        var start = value.startIndex
        while let range = value.range(of: query, options: [.caseInsensitive], range: start..<value.endIndex) {
            if let attributed = Range(range, in: text) { text[attributed].backgroundColor = .yellow.opacity(0.35) }
            start = range.upperBound
        }
        return Text(text)
    }
    private func moveMatch(_ delta: Int) {
        let values = matches
        guard !values.isEmpty else { return }
        editing = false
        match = match < 0 ? (delta < 0 ? values.count - 1 : 0) : (match + delta + values.count) % values.count
        selected = values[match]
    }
    private var canSavePassage: Bool {
        job.annotationReady && model.session.canWrite && learning?.passageGroups != nil && model.passageWrites[job.id] == nil
    }
    private func savePassage(_ index: Int, starred: Bool) {
        guard canSavePassage else { return }
        Task { await model.setPassage(job, index: index, favorite: !starred) }
    }
    private func passageButton(_ index: Int, starred: Bool) -> some View {
        Button { savePassage(index, starred: starred) } label: {
            Label(starred ? "episode.passage.unsave" : "episode.passage.save", systemImage: starred ? "star.slash" : "star")
                .frame(minHeight: 44)
        }.tint(.gray).disabled(!canSavePassage).accessibilityIdentifier("episode-star-\(index)")
    }
}

/// Keep native controls mounted while excluding the inactive host from hit testing and AX.
private struct EpisodeMountedPanel<Content: View>: UIViewControllerRepresentable {
    let active: Bool
    let content: Content
    func makeUIViewController(context: Context) -> Container { Container(content: content) }
    func updateUIViewController(_ container: Container, context: Context) {
        container.host.rootView = content
        container.view.isHidden = !active
        container.view.isUserInteractionEnabled = active
        container.view.accessibilityElementsHidden = !active
        container.view.accessibilityElements = active ? nil : []
    }
    final class Container: UIViewController {
        let host: UIHostingController<Content>
        init(content: Content) {
            host = UIHostingController(rootView: content)
            super.init(nibName: nil, bundle: nil)
        }
        required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
        override func viewDidLoad() {
            super.viewDidLoad()
            view.backgroundColor = .clear
            host.safeAreaRegions = []
            host.view.backgroundColor = .clear
            addChild(host)
            host.view.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(host.view)
            NSLayoutConstraint.activate([
                host.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
                host.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
                host.view.topAnchor.constraint(equalTo: view.topAnchor),
                host.view.bottomAnchor.constraint(equalTo: view.bottomAnchor)
            ])
            host.didMove(toParent: self)
        }
    }
}

/// A non-layout marker binds native geometry to the stable server segment index.
private struct EpisodeRowMarker: UIViewRepresentable {
    let index: Int
    func makeUIView(context: Context) -> Marker { Marker() }
    func updateUIView(_ view: Marker, context: Context) { view.index = index }
    final class Marker: UIView {
        var index = 0
        override init(frame: CGRect) { super.init(frame: frame); isUserInteractionEnabled = false; accessibilityElementsHidden = true }
        required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
    }
}

/// Observe the native List without replacing its delegate, gestures or row actions.
private struct EpisodeListPositionObserver: UIViewRepresentable {
    let state: EpisodeReaderState
    let active: Bool
    let revision: Int
    let scrollTo: (Int) -> Void
    func makeUIView(context: Context) -> Probe { Probe(state: state, scrollTo: scrollTo) }
    func updateUIView(_ view: Probe, context: Context) {
        view.scrollTo = scrollTo
        view.update(active: active, revision: revision)
    }
    static func dismantleUIView(_ view: Probe, coordinator: ()) { view.detach() }
    final class Probe: UIView {
        let state: EpisodeReaderState
        var scrollTo: (Int) -> Void
        private var active = true
        private var revision: Int
        private var ticket = 0
        private weak var list: UICollectionView?
        private var observation: NSKeyValueObservation?
        private var restoring = false
        init(state: EpisodeReaderState, scrollTo: @escaping (Int) -> Void) {
            self.state = state; self.scrollTo = scrollTo; revision = state.navigationRevision
            super.init(frame: .zero); isUserInteractionEnabled = false; accessibilityElementsHidden = true
        }
        required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil { DispatchQueue.main.async { [weak self] in self?.attach() } }
            else { cancelRestore() }
        }
        func detach() { cancelRestore(); observation = nil; list = nil }
        private func cancelRestore() { ticket &+= 1; restoring = false }
        func update(active value: Bool, revision newRevision: Int) {
            let returning = value && !active
            if !value || revision != newRevision { cancelRestore() }
            active = value; revision = newRevision
            if returning { beginRestore() }
        }
        private func collection(in view: UIView) -> UICollectionView? {
            if let list = view as? UICollectionView { return list }
            for child in view.subviews { if let list = collection(in: child) { return list } }
            return nil
        }
        private func attach() {
            guard window != nil, list == nil else { return }
            var ancestor = superview
            while let view = ancestor {
                if let found = collection(in: view) {
                    list = found
                    observation = found.observe(\.contentOffset, options: [.new]) { [weak self] _, _ in
                        MainActor.assumeIsolated { self?.record() }
                    }
                    beginRestore()
                    return
                }
                ancestor = view.superview
            }
        }
        private func markers(in view: UIView) -> [EpisodeRowMarker.Marker] {
            if let marker = view as? EpisodeRowMarker.Marker { return [marker] }
            return view.subviews.flatMap { markers(in: $0) }
        }
        private func beginRestore() {
            guard active, list != nil, let saved = state.transcriptPosition else { return }
            cancelRestore(); restoring = true
            let token = ticket, intent = state.navigationRevision
            // ScrollViewProxy must not be invoked during updateUIView's render pass.
            DispatchQueue.main.async { [weak self] in
                guard let self, self.ticket == token, self.active,
                      self.state.navigationRevision == intent, self.state.transcriptPosition == saved,
                      self.window != nil, let list = self.list,
                      !list.isDragging, !list.isTracking, !list.isDecelerating else { return }
                if let segment = saved.segment { self.scrollTo(segment) }
                DispatchQueue.main.async { [weak self] in self?.restore(saved, token: token, revision: intent, remaining: 4) }
            }
        }
        private func restore(_ saved: EpisodeListPosition, token: Int, revision: Int, remaining: Int) {
            guard ticket == token, active, state.navigationRevision == revision,
                  state.transcriptPosition == saved, window != nil, let list,
                  !list.isDragging, !list.isTracking, !list.isDecelerating else {
                if ticket == token { cancelRestore() }
                return
            }
            list.layoutIfNeeded()
            var y = saved.contentOffset
            if let segment = saved.segment,
               let marker = markers(in: list).first(where: { $0.index == segment }) {
                y = marker.convert(marker.bounds, to: list).minY - saved.distanceFromTop
            }
            let lower = -list.adjustedContentInset.top
            let upper = max(lower, list.contentSize.height - list.bounds.height + list.adjustedContentInset.bottom)
            list.setContentOffset(CGPoint(x: list.contentOffset.x, y: min(upper, max(lower, y))), animated: false)
            if remaining > 0 {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) { [weak self] in self?.restore(saved, token: token, revision: revision, remaining: remaining - 1) }
            } else { restoring = false }
        }
        private func record() {
            guard active, window != nil, let list, list.bounds.height > 0,
                  list.isDragging || list.isDecelerating || list.isTracking else { return }
            if restoring { cancelRestore() }
            let top = list.contentOffset.y + list.adjustedContentInset.top
            let rows = markers(in: list).map { ($0.index, $0.convert($0.bounds, to: list)) }
                .filter { $0.1.maxY > top && $0.1.minY < list.bounds.maxY }
                .sorted { $0.1.minY < $1.1.minY }
            state.transcriptPosition = EpisodeListPosition(segment: rows.first?.0,
                distanceFromTop: (rows.first?.1.minY ?? list.contentOffset.y) - list.contentOffset.y,
                contentOffset: list.contentOffset.y)
        }
    }
}

struct LearningProfileView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    var initialLanguage = "de"
    @State private var language = "de"
    @State private var level = "unknown"
    @State private var saving = false
    var body: some View {
        NavigationStack {
            Form {
                Picker("episode.language", selection: $language) { Text(verbatim: "Deutsch").tag("de"); Text(verbatim: "Русский").tag("ru") }.disabled(saving)
                Picker("episode.cefr", selection: $level) {
                    ForEach(LearningProfile.levels, id: \.self) { value in
                        Text(value == "unknown" ? AppL10n.text("episode.unknown") : value).tag(value)
                    }
                }.accessibilityIdentifier("profile-cefr").disabled(saving || !model.session.canWrite || model.learningProfiles[language] == nil)
                Text("episode.self.assessment").font(.footnote).foregroundStyle(.secondary)
                if let error = model.learningErrors["profile-" + language] { Text(error).foregroundStyle(.secondary) }
                Button("episode.save.level") {
                    let selectedLanguage = language
                    let selectedLevel = level
                    saving = true
                    Task { await model.loadLearningProfile(selectedLanguage, assessment: selectedLevel); saving = false; level = model.learningProfiles[language]?.cefr ?? "unknown" }
                }.disabled(saving || !model.session.canWrite || model.learningProfiles[language] == nil || level == model.learningProfiles[language]?.cefr)
                    .accessibilityIdentifier("profile-save")
                Section("episode.assessments") {
                    ForEach(Array((model.learningProfiles[language]?.selfAssessments ?? []).reversed().enumerated()), id: \.offset) { _, value in
                        LabeledContent(value.cefr, value: value.assessedAt)
                    }
                }
                CoachObservationsView()
            }
            .navigationTitle("episode.profile").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Fertig") { dismiss() } } }
            .onAppear { language = initialLanguage }
            .task(id: "\(language)-\(model.session.generation)-\(model.session.canWrite)") {
                let requested = language
                await model.loadLearningProfile(requested)
                if requested == language { level = model.learningProfiles[language]?.cefr ?? "unknown" }
            }
        }
    }
}

private struct EpisodeVocabularyForm: View {
    let draft: EpisodeVocabularyDraft
    let save: (String) async -> Bool
    @Environment(\.dismiss) private var dismiss
    @State private var term = ""
    @State private var saving = false
    @State private var failed = false
    var body: some View {
        NavigationStack {
            Form {
                TextField("episode.word", text: $term).disabled(draft.range != nil || saving)
                if failed { Text("episode.passage.save.error") }
                Button("Save") {
                    guard !saving, draft.range != nil || draft.unit.segmentIDs.count == 1 else { return }
                    saving = true
                    Task { if await save(term) { dismiss() } else { failed = true }; saving = false }
                }.disabled(saving || term.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (draft.range == nil && draft.unit.segmentIDs.count != 1))
            }.navigationTitle("episode.save.word")
                .onAppear { term = draft.term }
        }
    }
}
