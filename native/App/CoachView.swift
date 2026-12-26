import SwiftUI
import KeineMagieCore

// Explicit opaque text and surfaces: secondary labels/placeholders stay readable
// independently of system material opacity and background blending.
private enum CoachPalette {
    static let secondary = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(white: 0.78, alpha: 1) : UIColor(white: 0.32, alpha: 1) })
    static let surface = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(white: 0.15, alpha: 1) : UIColor(white: 0.94, alpha: 1) })
    static let onColor = Color.white
    static let success = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.12, green: 0.38, blue: 0.25, alpha: 1) : UIColor(red: 0.09, green: 0.39, blue: 0.24, alpha: 1) })
    static let incorrect = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.95, green: 0.40, blue: 0.44, alpha: 0.14) : UIColor(red: 0.85, green: 0.28, blue: 0.32, alpha: 0.08) })
    static let incorrectBorder = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.80, green: 0.43, blue: 0.46, alpha: 1) : UIColor(red: 0.65, green: 0.30, blue: 0.33, alpha: 1) })
    static let user = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.34, green: 0.25, blue: 0.70, alpha: 1) : UIColor(red: 0.34, green: 0.25, blue: 0.78, alpha: 1) })
}

/// Exercise and quoted target language use a book face; learner answers and
/// ordinary conversation share the system face.
enum CoachType {
    static func target(_ style: Font.TextStyle) -> Font { .system(style, design: .serif) }
}

private struct CoachReduceMotionOverride: EnvironmentKey { static let defaultValue = false }
extension EnvironmentValues {
    var coachReduceMotionOverride: Bool {
        get { self[CoachReduceMotionOverride.self] }
        set { self[CoachReduceMotionOverride.self] = newValue }
    }
}

struct CoachView: View {
    var isSelected = true
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    private struct CameraPresentation: Identifiable {
        let id = UUID(); let ownerID: String; let generation: Int; let library: Bool
    }
    @State private var cameraPresentation: CameraPresentation?
    @State private var nearBottom = true
    @State private var showEarlier = 0
    @State private var historyNow = Date()
    @State private var followQuickReply = false
    @State private var visibleTurns: Set<String> = []
    @State private var hydrated = false
    @State private var followedSendRevision = 0
    @State private var contentHeight: CGFloat = 0
    @State private var presented = false
    @State private var viewport = CGRect.zero
    @State private var pinnedTurnID: String?
    /// A background entry turns slow only when it generates the daily exercise.
    @State private var entrySlow = false
    /// The exercise the learner chose to ask about instead of answering.
    @State private var askTurnID: String?
    @State private var spokenTurn: CoachTurn?
    /// The open exercise the single composer answers, unless the learner asks instead.
    private var answerTurn: CoachTurn? {
        guard model.session.canWrite, let turns = model.coach?.turns,
              let turn = turns.last(where: { $0.isVisible && $0.kind != nil && !["clarification", "nudge"].contains($0.kind ?? "") }),
              turn.attempt == nil, turn.prompt != nil, !["pending", "failed", "canceled"].contains(turn.state) else { return nil }
        return turn
    }
    private var answering: CoachTurn? { answerTurn.flatMap { turn in
        let ownedID = turn.id == askTurnID ? nil : turn.id
        return CoachComposerIntent.answerTurnID(ownedID, hasPhoto: model.coachPhoto != nil) == nil ? nil : turn
    } }
    private var quietEntry: Bool { model.coachBusy && model.coachAction == "entry" && !entrySlow }
    @Environment(AppModel.self) private var model
    @Environment(\.accessibilityReduceMotion) private var systemReduceMotion
    @Environment(\.coachReduceMotionOverride) private var reduceMotionOverride
    private var reduceMotion: Bool { systemReduceMotion || reduceMotionOverride }

    @FocusState private var composerFocused: Bool
    private var motionContract: String {
        #if targetEnvironment(simulator)
        if ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "coach-arrival" {
            return "\(reduceMotion ? "static" : "animated");system=\(UIAccessibility.isReduceMotionEnabled);injected=\(ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_REDUCE_MOTION"] == "1")"
        }
        #endif
        return ""
    }
    var body: some View {
        @Bindable var model = model
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    if model.coach?.turns.contains(where: { $0.isVisible && !$0.isRecent(now: historyNow) }) == true {
                        Button {
                            let count = model.coach?.turns.filter { $0.isVisible && !$0.isRecent(now: historyNow) }.count ?? 0
                            showEarlier = showEarlier < count ? showEarlier + 50 : 0
                        } label: {
                            HStack(spacing: 12) {
                                Rectangle().fill(Color(uiColor: .separator)).frame(height: 0.5)
                                Label("coach.earlier", systemImage: "chevron.up").fixedSize()
                                Rectangle().fill(Color(uiColor: .separator)).frame(height: 0.5)
                            }
                            .frame(minHeight: 44).contentShape(Rectangle())
                        }
                            .buttonStyle(.plain).foregroundStyle(CoachPalette.secondary)
                            .font(.footnote).accessibilityIdentifier("coach-earlier")
                    }
                    if !model.session.canWrite { Text("Offline. Showing saved history").font(.footnote).foregroundStyle(.secondary) }
                    if model.coach == nil && !model.coachLoaded && model.session.canWrite {
                        CoachSkeletonView()
                    } else if model.coach?.turns.filter(\.isVisible).isEmpty != false {
                        Text("coach.welcome").foregroundStyle(CoachPalette.secondary)
                            .multilineTextAlignment(.center)
                            .frame(maxWidth: .infinity).padding(.vertical, 48)
                    }
                    let history = CoachTurn.historyWindow(model.coach?.turns ?? [], now: historyNow, earlierLimit: showEarlier, pinnedID: pinnedTurnID)
                    let firstExerciseID = history.first(where: \.isExercise)?.id
                    ForEach(history) { turn in
                        if turn.isExercise, turn.id != firstExerciseID {
                            Divider().padding(.vertical, 6).accessibilityHidden(true)
                        }
                        if !turn.text.isEmpty { HStack { Spacer(minLength: 32); VStack(alignment: .trailing) {
                            Text(turn.text)
                            if let data = turn.image?.bytes(), let image = UIImage(data: data) {
                                Image(uiImage: image).resizable().scaledToFit().frame(maxWidth: 160, maxHeight: 120).accessibilityLabel(Text("coach.photo")).accessibilityIdentifier("coach-photo-history-" + turn.id)
                                Button("coach.photo.remove") { model.sendCoach("delete_image", turnID: turn.id, preserveDraft: true) }.disabled(model.coachBusy || !model.session.canWrite).accessibilityIdentifier("coach-photo-delete-" + turn.id)
                            }
                        }.padding(14).foregroundStyle(CoachPalette.onColor).background(CoachPalette.user, in: RoundedRectangle(cornerRadius: 18)) } }
                        CoachTurnView(turn: turn)
                            .id(turn.id)
                            .transition(reduceMotion || !hydrated ? .identity : .opacity.combined(with: .move(edge: .bottom)))
                            .onGeometryChange(for: CGRect.self, of: { $0.frame(in: .global) }) { frame in
                                let visible = frame.intersection(viewport).height >= min(frame.height, viewport.height) * 0.6 && viewport.height > 0
                                if visible { visibleTurns.insert(turn.id) } else { visibleTurns.remove(turn.id) }
                                if visible && nearBottom && presented && scenePhase == .active { Task { await model.seeCoach(turn) } }
                            }
                    }
                    if model.coachBusy && !quietEntry && !(model.coach?.turns.contains { $0.state == "pending" || $0.attempt?.assessmentState == "pending" } ?? false) {
                        CoachCheckingView(reduceMotion: reduceMotion)
                    }
                    if let error = model.coachError { Text(error).font(.callout).foregroundStyle(.secondary).accessibilityIdentifier("coach-error") }
                    Color.clear.frame(height: 1).id("coach-bottom")
                        .onGeometryChange(for: CGRect.self, of: { $0.frame(in: .global) }) { frame in
                            nearBottom = viewport.height > 0 && frame.maxY <= viewport.maxY + 80
                        }
                }.padding(.horizontal).padding(.vertical, 16)
                    .onGeometryChange(for: CGFloat.self, of: { $0.size.height }) { contentHeight = $0 }

            }
            .defaultScrollAnchor(.bottom)
            .safeAreaInset(edge: .top, spacing: 0) { ActivityStrip(isSelected: isSelected).background(.background) }
            .scrollDismissesKeyboard(.interactively)
            .onGeometryChange(for: CGRect.self, of: { $0.frame(in: .global) }) { frame in
                let shrank = frame.height < viewport.height
                let wasNearBottom = nearBottom
                viewport = frame
                // The keyboard opens under the one composer: keep the exercise in view.
                if shrank, composerFocused, wasNearBottom { proxy.scrollTo("coach-bottom", anchor: .bottom) }
            }
            .safeAreaInset(edge: .bottom) {
                VStack(alignment: .leading, spacing: 4) {
                    historyControls(proxy: proxy)
                    composerChips
                    if let photo = model.coachPhoto, Date() < photo.expires, let image = UIImage(data: photo.data) {
                        HStack {
                            Image(uiImage: image).resizable().scaledToFit().frame(maxWidth: dynamicTypeSize.isAccessibilitySize ? 48 : 120, maxHeight: 96).accessibilityLabel(Text("coach.photo")).accessibilityIdentifier("coach-photo-preview-image")
                            let actions = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout())
                            actions {
                                Button("coach.photo.remove") { model.coachPhoto = nil }.disabled(model.coachBusy).accessibilityIdentifier("coach-photo-remove")
                                Button("coach.photo.retake") { openCamera(library: false) }.disabled(model.coachBusy || !model.session.canWrite).accessibilityIdentifier("coach-photo-retake")
                            }
                        }.frame(maxWidth: .infinity, alignment: .leading).background(.background).accessibilityElement(children: .contain).accessibilityIdentifier("coach-photo-preview")
                    }
                    VStack(spacing: 0) {
                        HStack(alignment: .bottom, spacing: 4) {
                            if !dynamicTypeSize.isAccessibilitySize { actionsMenu }
                            composerField
                                .lineLimit(1...5).focused($composerFocused)
                                .padding(.horizontal, dynamicTypeSize.isAccessibilitySize ? 8 : 0).padding(.vertical, 12)
                                .accessibilitySortPriority(1)
                            if !dynamicTypeSize.isAccessibilitySize { sendButton }
                        }
                        if dynamicTypeSize.isAccessibilitySize {
                            HStack { actionsMenu; Spacer(minLength: 0); sendButton }
                        }
                    }.padding(.horizontal, 4).modifier(CoachComposerSurface())
                        .accessibilityElement(children: .contain)
                        .accessibilityIdentifier("coach-composer-container")
                }.padding(.horizontal).padding(.vertical, 8)
            }
            .task(id: "\(scrollRevision)-\(model.coachOwnSendRevision)-\(model.coachLoaded)-\(viewport.height > 0)-\(contentHeight > 0)") {
                guard model.coachLoaded, viewport.height > 0, contentHeight > 0 else { return }
                let initial = !hydrated
                let shouldFollow = initial || nearBottom || followQuickReply || followedSendRevision != model.coachOwnSendRevision
                guard shouldFollow else { return }
                await Task.yield()
                guard !Task.isCancelled else { return }
                hydrated = true
                followedSendRevision = model.coachOwnSendRevision
                proxy.scrollTo("coach-bottom", anchor: .bottom)
                if !model.coachBusy { followQuickReply = false }
            }
            .onChange(of: scenePhase) { _, phase in
                model.coachForeground = presented && phase == .active
                if phase == .active && presented && model.session.canWrite { model.sendCoach("entry") }
                if phase == .active && nearBottom && presented { for turn in model.coach?.turns ?? [] where visibleTurns.contains(turn.id) { Task { await model.seeCoach(turn) } } }
            }
        }
        .onChange(of: nearBottom) { _, near in
            if near && scenePhase == .active && presented { for turn in model.coach?.turns ?? [] where visibleTurns.contains(turn.id) { Task { await model.seeCoach(turn) } } }
        }
        .onChange(of: model.coachBusy) { _, busy in
            if busy { pinnedTurnID = model.coach?.turns.last(where: { $0.isVisible && $0.kind != "clarification" && $0.kind != nil })?.id }
            if !busy && scenePhase == .active && nearBottom && presented { for turn in model.coach?.turns ?? [] where visibleTurns.contains(turn.id) { Task { await model.seeCoach(turn) } } }
        }
        .onAppear { presented = isSelected; model.coachForeground = isSelected && scenePhase == .active }
        .onChange(of: isSelected) { _, selected in
            presented = selected; model.coachForeground = selected && scenePhase == .active
            if selected { historyNow = Date() } else { visibleTurns.removeAll() }
        }
        .onDisappear { presented = false; model.coachForeground = false; visibleTurns.removeAll() }
        .onChange(of: model.session.generation) { _, _ in showEarlier = 0; hydrated = false; historyNow = Date(); visibleTurns.removeAll(); pinnedTurnID = nil; askTurnID = nil }
        .animation(reduceMotion || !hydrated ? nil : .easeOut(duration: 0.2), value: model.coach?.turns.map(\.id))
        .task(id: "\(model.session.generation)-\(model.session.canWrite)-\(isSelected)") {
            guard isSelected else { return }
            await model.loadCoach(replacingRead: true)
            if !Task.isCancelled && model.session.canWrite && scenePhase == .active && presented && model.consumeCoachEntryPermission() { model.sendCoach("entry") }
        }
        .sheet(item: $spokenTurn) { turn in SpokenAnswerView(turn: turn) }
         .sheet(item: $cameraPresentation) { presentation in
            CoachCameraSheet(ownerID: presentation.ownerID, generation: presentation.generation, libraryFirst: presentation.library) { data, ownerID, generation in
                guard cameraPresentation?.id == presentation.id else { return }
                model.attachCoachPhoto(data, ownerID: ownerID, generation: generation)
            }
        }
        .onChange(of: model.session.generation) { _, _ in cameraPresentation = nil; model.expireCoachPhotos() }
        .task(id: model.coachAction == "entry" ? model.coachPendingID : nil) {
            entrySlow = false
            guard model.coachAction == "entry" else { return }
            try? await Task.sleep(for: .milliseconds(700))
            if !Task.isCancelled { entrySlow = true }
        }
        .task {
            while !Task.isCancelled {
                model.expireCoachPhotos()
                try? await Task.sleep(for: .seconds(30))
            }
        }
        .refreshable { await Task { await model.loadCoach() }.value }

    }
    private var scrollRevision: String {
        "\(model.coach?.turns.filter(\.isVisible).map { "\($0.id):\($0.state):\($0.messageVersion ?? ""):\($0.attempt?.id ?? ""):\($0.attempt?.assessmentState ?? "")" }.joined(separator: "|") ?? "")"
    }
    private var pendingID: String? {
        (quietEntry ? nil : model.coachPendingID) ?? model.coach?.turns.last(where: { $0.attempt?.assessmentState == "pending" })?.attempt?.id ?? model.coach?.turns.last(where: { $0.state == "pending" })?.id
    }
    @ViewBuilder private var sendButton: some View {
        if let pendingID {
            Button { model.sendCoach("cancel", turnID: pendingID) } label: {
                Image(systemName: "stop.circle.fill").font(.system(size: 28)).frame(width: 44, height: 44)
            }
            .accessibilityLabel("coach.stop").accessibilityIdentifier("coach-stop")
            .disabled(!model.session.canWrite || (model.coachBusy && model.coachPendingID == nil))
        } else if let turn = answering {
            let answer = model.coachAnswerDraft(for: turn.id)
            Button { model.sendCoach("answer", text: answer, turnID: turn.id) } label: {
                Image(systemName: "arrow.up.circle.fill").font(.system(size: 28)).frame(width: 44, height: 44)
            }
                .accessibilityLabel("coach.check").accessibilityIdentifier("coach-check-" + turn.id)
                .disabled(!model.session.canWrite || model.coachBusy || answer.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || answer.unicodeScalars.count > 300)
        } else {
            Button {
                followQuickReply = true
                model.sendCoach("message", text: model.coachDraft)
                composerFocused = false
            } label: { Image(systemName: "arrow.up.circle.fill").font(.system(size: 28)).frame(width: 44, height: 44) }
                .accessibilityLabel("coach.send").accessibilityIdentifier("coach-send")
                .disabled(!model.session.canWrite || model.coachBusy || model.coachDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || model.coachDraft.unicodeScalars.count > 2000)
        }
    }
    @ViewBuilder private var composerField: some View {
        @Bindable var model = model
        if let turn = answering {
            TextField("coach.answerPlaceholder", text: Binding(get: { model.coachAnswerDraft(for: turn.id) }, set: { text in do { try model.saveCoachAnswerDraft(text, for: turn.id) } catch { model.reportCoachDraftFailure() } }), prompt: Text("coach.answerPlaceholder").foregroundStyle(CoachPalette.secondary), axis: .vertical)
                .font(.body)
                .accessibilityIdentifier("coach-answer-" + turn.id)
                .accessibilityLabel("coach.answer")
        } else {
            TextField("coach.message", text: $model.coachDraft, prompt: Text("coach.message").foregroundStyle(CoachPalette.secondary), axis: .vertical)
                .accessibilityIdentifier("coach-composer")
                .accessibilityLabel("coach.message")
        }
    }
    /// Alternatives to typing an answer, above the one composer.
    @ViewBuilder private var composerChips: some View {
        if let turn = answerTurn {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    if answering != nil {
                        chip("coach.skip", id: "coach-skip-" + turn.id) { model.sendCoach("skip", turnID: turn.id) }
                        chip(LocalizedStringKey(SpokenCopy.text(0)), id: "coach-spoken-" + turn.id) { spokenTurn = turn }
                        chip("coach.ask", id: "coach-ask") { askTurnID = turn.id; composerFocused = true }
                    } else {
                        chip("coach.backToAnswer", id: "coach-back-to-answer") { askTurnID = nil; composerFocused = true }
                    }
                }.padding(.horizontal, 2)
            }
        }
    }
    private func chip(_ title: LocalizedStringKey, id: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title).font(.footnote).padding(.horizontal, 12).frame(minHeight: 44).contentShape(Capsule())
        }
        .buttonStyle(.plain).foregroundStyle(CoachPalette.secondary)
        .overlay { Capsule().strokeBorder(Color.primary.opacity(0.18), lineWidth: 1).padding(.vertical, 6) }
        .disabled(!model.session.canWrite || model.coachBusy)
        .accessibilityIdentifier(id)
    }
    private var actionsMenu: some View {
        Menu {
            Button { openCamera(library: false) } label: { Label("coach.camera", systemImage: "camera") }.disabled(!model.session.canWrite || model.coachBusy).accessibilityIdentifier("coach-camera")
            Button { openCamera(library: true) } label: { Label("coach.photo", systemImage: "photo") }.disabled(!model.session.canWrite || model.coachBusy).accessibilityIdentifier("coach-photo-library")
            ForEach(Array((model.coach?.quickActions ?? []).enumerated()), id: \.offset) { _, action in
                Button {
                    followQuickReply = action.action != "reveal"
                    model.sendCoach(action.action, text: action.action == "reveal" ? "source" : AppL10n.text("coach.quick." + action.action), turnID: action.turnID, preserveDraft: true)
                } label: {
                    Label(LocalizedStringKey(action.action == "progress" ? "coach.menu.progress" : "coach.quick." + action.action), systemImage: actionSymbol(action.action))
                }
                .disabled(!model.session.canWrite || model.coachBusy)
                .accessibilityIdentifier("coach-" + action.action)
            }
        } label: {
            Image(systemName: "plus").font(.system(size: 22, weight: .medium))
                .frame(width: 44, height: 44).contentShape(Rectangle())
        }
        .accessibilityLabel("coach.actions").accessibilityIdentifier("coach-actions")
        .accessibilityValue(motionContract)
        // Keep commands discoverable while busy/offline; only their execution is disabled.

    }
    private func openCamera(library: Bool) {
        guard model.session.canWrite, !model.coachBusy, let owner = model.session.user?.id else { return }
        cameraPresentation = CameraPresentation(ownerID: owner, generation: model.session.generation, library: library)
    }
    private func actionSymbol(_ action: String) -> String {
        switch action {
        case "reveal": "lightbulb"
        case "progress": "chart.bar"
        case "explain": "text.bubble"
        case "practice", "more": "pencil"
        default: "text.bubble"
        }
    }
    private func historyControls(proxy: ScrollViewProxy) -> some View {
        let layout = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6)) : AnyLayout(HStackLayout())
        return layout {
            if let active = model.coach?.turns.last(where: { $0.isVisible && $0.kind != nil && !["clarification", "nudge"].contains($0.kind ?? "") }), active.attempt == nil, !active.isRecent(now: historyNow), !CoachTurn.historyWindow(model.coach?.turns ?? [], now: historyNow, earlierLimit: showEarlier, pinnedID: pinnedTurnID).contains(where: { $0.id == active.id }) {
                Button("coach.awaiting") {
                    let older = (model.coach?.turns ?? []).filter { $0.isVisible && !$0.isRecent(now: historyNow) }
                    let index = older.firstIndex(where: { $0.id == active.id }) ?? 0
                    showEarlier = ((older.count - index - 1) / 50 + 1) * 50
                    Task { await Task.yield(); proxy.scrollTo(active.id, anchor: .center) }
                }.font(.footnote).frame(minHeight: 44).accessibilityIdentifier("coach-active-earlier")
            }
            if !nearBottom {
                if !dynamicTypeSize.isAccessibilitySize { Spacer(minLength: 0) }
                Button { proxy.scrollTo("coach-bottom", anchor: .bottom) } label: { Image(systemName: "arrow.down.circle").frame(minWidth: 44, minHeight: 44) }.accessibilityLabel("coach.latest").accessibilityIdentifier("coach-latest")
            }
        }
    }
}

// Glass belongs to the floating control layer, never to the transcript.
// Keep native editing/menu controls and one shared glass surface (no glass-on-glass).
private struct CoachComposerSurface: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    func body(content: Content) -> some View {
        if #available(iOS 26.0, *), !reduceTransparency {
            GlassEffectContainer(spacing: 8) {
                content.glassEffect(.regular, in: RoundedRectangle(cornerRadius: 26))
            }
        } else {
            content.background(CoachPalette.surface, in: RoundedRectangle(cornerRadius: 26))
                .overlay { RoundedRectangle(cornerRadius: 26).strokeBorder(Color.primary.opacity(0.2), lineWidth: 1) }
        }
    }
}

private struct CoachCheckingView: View {
    let reduceMotion: Bool
    var body: some View {
        Text(verbatim: "•••")
            .font(.title3.weight(.semibold)).tracking(4)
            .foregroundStyle(CoachPalette.secondary)
            .padding(.vertical, 4)
            .accessibilityLabel("coach.working")
            .accessibilityIdentifier("coach-typing")
    }
}

/// Placeholder rows while the first read is in flight; replaced in place.
private struct CoachSkeletonView: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            RoundedRectangle(cornerRadius: 18).fill(CoachPalette.surface).frame(width: 220, height: 44)
            HStack { Spacer(); RoundedRectangle(cornerRadius: 18).fill(CoachPalette.surface).frame(width: 140, height: 44) }
            RoundedRectangle(cornerRadius: 18).fill(CoachPalette.surface).frame(maxWidth: 300).frame(height: 72)
        }
        .accessibilityHidden(true).accessibilityIdentifier("coach-skeleton")
    }
}

private extension CoachTurn {
    var isExercise: Bool {
        guard let kind, !["clarification", "nudge"].contains(kind) else { return false }
        return prompt != nil
    }
}

private struct CoachAssistantBubble: ViewModifier {
    var unread = false
    var status = "neutral"
    /// Exercises sit in a card; plain assistant text has no bubble, like any chat.
    var card = false
    private var plain: Bool { status == "neutral" && !card }
    private var surface: Color {
        switch status {
        case "incorrect": CoachPalette.incorrect
        case "success": CoachPalette.success
        default: CoachPalette.surface
        }
    }
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    func body(content: Content) -> some View {
        content.foregroundStyle(status == "success" ? CoachPalette.onColor : Color.primary)
            .padding(.horizontal, plain ? 0 : 14).padding(.vertical, plain ? 2 : 14)
            .background(plain ? Color.clear : status == "neutral" ? Color(uiColor: .secondarySystemGroupedBackground) : surface, in: RoundedRectangle(cornerRadius: 18))
            .overlay {
                if status == "incorrect" || (card && status != "success") {
                    RoundedRectangle(cornerRadius: 18)
                        .strokeBorder(status == "incorrect" ? CoachPalette.incorrectBorder : Color.primary.opacity(0.12), lineWidth: 1)
                }
            }
            .overlay(alignment: .leading) {
                if unread { RoundedRectangle(cornerRadius: 2).fill(.primary.opacity(0.65)).frame(width: 3).padding(.vertical, plain ? 2 : 12).offset(x: plain ? -9 : 0) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.trailing, dynamicTypeSize.isAccessibilitySize || plain ? 0 : 24)
    }
}

/// A visual quotation rule never becomes part of the source string or spoken text.
private struct CoachQuoteRule: ViewModifier {
    func body(content: Content) -> some View {
        content.padding(.leading, 12)
            .overlay(alignment: .leading) {
                Rectangle().fill(Color(uiColor: .separator)).frame(width: 2)
                    .accessibilityHidden(true)
            }
    }
}

private struct CoachTurnView: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(AppModel.self) private var model
    @Environment(\.accessibilityReduceMotion) private var systemReduceMotion
    @Environment(\.coachReduceMotionOverride) private var reduceMotionOverride
    private var reduceMotion: Bool { systemReduceMotion || reduceMotionOverride }
    let turn: CoachTurn
    @State private var recheckAttemptID: String?
    private var writable: Bool { model.session.canWrite && !model.coachBusy }
    private var masked: Bool {
        if let attempt = turn.attempt, model.continuedCoachAttempts.contains(attempt.id) { return false }
        return turn.masksAnswer(latestID: model.coach?.turns.last(where: \.isVisible)?.id)
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if turn.isExercise, let prompt = turn.prompt {
                VStack(alignment: .leading, spacing: 12) {
                    Text(highlightedPrompt(prompt)).font(CoachType.target(.title3)).textSelection(.enabled)
                        .modifier(CoachQuoteRule())
                        .accessibilityIdentifier("coach-prompt-" + turn.id)
                        .accessibilityValue(turn.taskKind == "context_translation" ? turn.targetText ?? "" : "")
                    if let message = turn.instructionText, turn.showsInstruction {
                        Text(message).font(.footnote).foregroundStyle(CoachPalette.secondary).textSelection(.enabled)
                    }
                    if let clue = turn.clue, !clue.isEmpty, turn.instructionText?.contains(clue) != true {
                        Text(clue).font(.subheadline).foregroundStyle(CoachPalette.secondary).textSelection(.enabled)
                            .accessibilityIdentifier("coach-clue-" + turn.id)
                    }
                    if let source = turn.sourceReference,
                       (turn.sourceReveals ?? 0) > 0 || (turn.attempt != nil && !masked) {
                        Menu {
                            Button("coach.openSource") { Task { await model.openCoachOriginal(turn) } }
                                .accessibilityIdentifier("coach-source-" + turn.id)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "link").accessibilityHidden(true)
                                Text(LocalizedStringKey(source.labelKey), tableName: "CoachSources")
                                Image(systemName: "chevron.down").font(.caption2.bold()).accessibilityHidden(true)
                            }
                            .font(.footnote.weight(.medium))
                            .frame(minHeight: 44).contentShape(Rectangle())
                        }
                        .accessibilityLabel(Text(LocalizedStringKey(source.labelKey), tableName: "CoachSources"))
                        .accessibilityIdentifier("coach-source-menu-" + turn.id)
                        .disabled(!writable)
                        .padding(.vertical, -8)
                    }
                    if masked {
                        Button("coach.showAnswer") { model.sendCoach("reveal", text: "answer", turnID: turn.id) }.disabled(!writable)
                    }
                    if turn.attempt == nil, (turn.sourceReveals ?? 0) > 0, let quote = turn.quote {
                        Text("coach.hint").font(.caption)
                        Text(quote).textSelection(.enabled).modifier(CoachQuoteRule())
                        if let explanation = turn.explanation { Text(explanation).font(.callout) }
                    }
                }.modifier(CoachAssistantBubble(unread: turn.isUnread, card: true))
            } else if let message = turn.message, !message.isEmpty {
                Text(message).textSelection(.enabled).modifier(CoachAssistantBubble(unread: turn.isUnread))
            }
            if let attempt = turn.attempt, !masked {
                if !attempt.answer.isEmpty {
                    HStack {
                        Spacer(minLength: 32)
                        VStack(alignment: .trailing, spacing: 4) {
                            Text("coach.answerPlaceholder").font(.caption.weight(.medium))
                                .foregroundStyle(CoachPalette.secondary)
                            Text(attempt.answer).font(.body).textSelection(.enabled)
                                .padding(14).foregroundStyle(CoachPalette.onColor)
                                .background(CoachPalette.user, in: RoundedRectangle(cornerRadius: 18))
                                .accessibilityIdentifier("coach-submitted-" + turn.id)
                        }.accessibilityElement(children: .contain)
                    }
                }
                if attempt.assessmentState == "pending", model.coachError == nil {
                    CoachCheckingView(reduceMotion: reduceMotion)
                } else {
                    VStack(alignment: .leading, spacing: 10) {
                        if attempt.assessmentState != "pending" {
                            HStack(alignment: .firstTextBaseline, spacing: 8) {
                                if turn.presentationStatus == "success" || turn.presentationStatus == "incorrect" {
                                    Image(systemName: turn.presentationStatus == "success" ? "checkmark.circle.fill" : "xmark.circle.fill")
                                        .accessibilityHidden(true)
                                }
                                Text(LocalizedStringKey(attempt.feedbackKey))
                                    .accessibilityIdentifier("coach-feedback")
                            }.font(.callout.weight(.semibold))
                        }
                        if attempt.assessmentState == "failed" {
                            Text("coach.assessment.saved").font(.callout)
                        }
                        if let assessment = attempt.assessment, !assessment.correctedAnswer.isEmpty {
                            Text(assessment.correctedAnswer).font(CoachType.target(.body)).textSelection(.enabled)
                                .accessibilityIdentifier("coach-correction")
                        }
                        if let explanation = attempt.assessment?.explanation ?? turn.explanation,
                           attempt.assessmentState == nil || attempt.assessmentState == "completed" {
                            Text(explanation).font(.callout).textSelection(.enabled)
                                .accessibilityIdentifier("coach-explanation")
                        }
                        if attempt.assisted { Text("coach.assisted").font(.caption) }
                        if attempt.canRecheck, attempt.assessmentState == "failed" || attempt.assessmentState == "canceled" {
                            Button { recheckAttemptID = attempt.id } label: {
                                Label("coach.assessment.retry", systemImage: "arrow.clockwise")
                                    .font(.callout.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
                            }
                            .buttonStyle(.borderedProminent).controlSize(.large)
                            .tint(CoachPalette.user).foregroundStyle(CoachPalette.onColor)
                            .disabled(!writable)
                        } else if attempt.canRecheck {
                            Menu { Button("coach.assessment.recheck") { recheckAttemptID = attempt.id } } label: {
                                Image(systemName: "ellipsis").frame(minWidth: 44, minHeight: 44)
                            }.accessibilityLabel("coach.assessment.recheck").disabled(!writable)
                        }
                    }.modifier(CoachAssistantBubble(status: turn.presentationStatus, card: true))
                }
            }
            if turn.state == "pending" { CoachCheckingView(reduceMotion: reduceMotion) }
            else if turn.state == "failed" || turn.state == "canceled" {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Circle().fill(CoachPalette.incorrectBorder).frame(width: 6, height: 6).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 1 }
                            .accessibilityHidden(true)
                        Text(LocalizedStringKey("coach." + turn.state))
                    }.font(.footnote).foregroundStyle(CoachPalette.secondary)
                    if turn.id == model.coach?.turns.last?.id, model.coach?.quickActions.contains(where: { $0.action == "more" }) == true {
                        Button { model.sendCoach("more", text: AppL10n.text("coach.quick.more"), preserveDraft: true) } label: {
                            Text("coach.retry").font(.footnote.weight(.medium)).padding(.horizontal, 14).frame(minHeight: 44).contentShape(Capsule())
                        }
                        .buttonStyle(.plain)
                        .overlay { Capsule().strokeBorder(Color.primary.opacity(0.25), lineWidth: 1).padding(.vertical, 5) }
                        .disabled(!writable).accessibilityIdentifier("coach-retry")
                    }
                }.frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .confirmationDialog("coach.assessment.confirm", isPresented: Binding(
            get: { recheckAttemptID != nil },
            set: { if !$0 { recheckAttemptID = nil } }
        ), titleVisibility: .visible, presenting: recheckAttemptID) { confirmedID in
            Button("coach.assessment.recheck") {
                model.sendCoach("recheck", turnID: turn.id, expectedAttemptID: confirmedID)
            }
        }
    }
    private func highlightedPrompt(_ prompt: String) -> AttributedString {
        var text = AttributedString(prompt)
        if let blank = text.range(of: "___") {
            text[blank].foregroundColor = Color.accentColor
            text[blank].font = CoachType.target(.title3).bold()
        }
        if turn.taskKind == "context_translation", let target = turn.targetText, !target.isEmpty, let range = text.range(of: target) {
            text[range].font = CoachType.target(.title3).bold()
            text[range].underlineStyle = .single
        }
        return text
    }
}

struct CoachObservationsView: View {
    @Environment(AppModel.self) private var model
    @State private var confirmReset = false
    var body: some View {
        Section("coach.skills") {
            if model.coach?.observations.isEmpty != false { Text("coach.separate").font(.footnote).foregroundStyle(.secondary) }
            else { Text("episode.self.assessment").font(.footnote).foregroundStyle(.secondary) }
            ForEach(model.coach?.observations ?? []) { item in
                VStack(alignment: .leading, spacing: 5) {
                    Text(LocalizedStringKey("coach.target." + item.target)).font(.headline)
                    Text(item.language).font(.caption).foregroundStyle(.secondary)
                    Text(verbatim: "\(AppL10n.text("coach.answers")): \(item.count) · \(AppL10n.text("coach.examples")): \(item.distinctExamples)")
                    Text(verbatim: "\(AppL10n.text("coach.correct")): \(item.correct) · \(AppL10n.text("coach.wrong")): \(item.needsPractice)")
                    Text(verbatim: "\(AppL10n.text("coach.assisted")): \(item.assisted) · \(AppL10n.text("coach.limited"))").font(.caption).foregroundStyle(.secondary)
                }
            }
            ForEach((model.coach?.turns ?? []).filter { $0.attempt != nil }) { turn in
                VStack(alignment: .leading, spacing: 6) {
                    Text(turn.prompt ?? "").font(.callout)
                    Text(turn.attempt?.answer ?? "").italic()
                    Menu("coach.review") {
                        Button("coach.count.correct") { model.sendCoach("review", text: "correct", turnID: turn.id) }
                        Button("coach.count.wrong") { model.sendCoach("review", text: "wrong", turnID: turn.id) }
                        Button("coach.exclude") { model.sendCoach("review", text: "excluded", turnID: turn.id) }
                    }.disabled(!model.session.canWrite || model.coachBusy || (turn.attempt?.assessmentState != nil && turn.attempt?.assessmentState != "completed"))
                }
            }
            Button("coach.reset") { confirmReset = true }.disabled(!model.session.canWrite || model.coachBusy)
        }
        .confirmationDialog("coach.reset.confirm", isPresented: $confirmReset, titleVisibility: .visible) {
            Button("coach.reset", role: .destructive) { model.sendCoach("reset") }
        }
        .task { await model.loadCoach() }
    }
}
