import SwiftUI
import AVFoundation
import KeineMagieCore

struct DictationView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.scenePhase) private var phase
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Binding var showAdd: Bool
    @Binding var showSettings: Bool
    @Binding var path: [String]
    let isSelected: Bool
    private struct PhotoPresentation: Identifiable {
        let id = UUID()
        let context: DictationPhotoInsertion
    }
    private struct OptionsPresentation: Identifiable {
        let id = UUID()
        let attempt: String
        let generation: Int
    }
    private enum OptionsAction { case reveal, write, delete, newAttempt, replay(Int) }
    @State private var readingDismissed: String?
    @State private var options: OptionsPresentation?
    @State private var pendingOptionsAction: (OptionsPresentation, OptionsAction)?
    @State private var revealTarget: OptionsPresentation?
    @State private var photo: PhotoPresentation?
    @State private var items: [DictationRecord] = []
    @State private var record: DictationRecord?
    @State private var busy = false
    @State private var loaded = false
    @State private var historyConfirmed = false
    @State private var loadedGeneration: Int?
    @State private var error: String?
    @State private var title = ""
    @State private var original = ""
    @Environment(DictationPlaybackCoordinator.self) private var playbackSession
    private var player: DictationPlayer { playbackSession.player }
    @State private var task: Task<Void, Never>?
    @State private var saveTask: Task<Void, Never>?
    @State private var epoch = 0
    private var saving: Bool { saveFence.isSaving }
    @State private var saveFence = DictationSaveFence()
    @State private var draftVersion = 0
    @State private var confirmDelete = false
    @State private var deleteTarget: String?
    @State private var deleteGeneration: Int?
    @State private var deleting: Set<String> = []
    @State private var confirmReveal = false
    @State private var originalVisible: String?
    @State private var completeAttempt = false
    @State private var speechSpend: DictationSpeechSpend?
    private var preparing: Bool { playbackSession.preparing }
    private var policyPlayer: DictationPlaybackController? { playbackSession.controller }
    @AccessibilityFocusState private var menuAXFocused: Bool
    @FocusState private var menuFocused: Bool
    @FocusState private var draftFocused: Bool
    private var mediaRevision: String {
        guard let value = model.dictationDrafts.record(record?.id ?? "") else { return "" }
        return "\(value.id)-\(value.playback?.revision ?? -1)-\(value.ready)-\(value.step)-\(value.assessment?.state ?? "")"
    }
    var body: some View {
        // Each tab owns its navigation stack; RootView resets all of them on owner change.
        NavigationStack(path: $path) {
                List {
                    if !loaded { ProgressView() }
                    if model.session.canWrite && historyConfirmed && loaded && !busy && error == nil && items.isEmpty && model.dictationDrafts.records.isEmpty && model.dictationDrafts.recoveries.isEmpty && model.dictationDrafts.addForm.title.isEmpty && model.dictationDrafts.addForm.original.isEmpty && model.dictationDrafts.addForm.pending == nil {
                        VStack(alignment: .leading, spacing: 8) {
                            Text("No dictations yet.")
                            Text("dictation.onboarding").font(.callout)
                            Button("Add text") { showAdd = true }
                                .buttonStyle(.borderedProminent).frame(minHeight: 44)
                                .accessibilityIdentifier("dictation-empty-create")
                        }.foregroundStyle(.secondary)
                    }
                    if model.session.canWrite && (!model.dictationDrafts.addForm.title.isEmpty || !model.dictationDrafts.addForm.original.isEmpty || model.dictationDrafts.addForm.pending != nil) {
                        Button {
                            title = model.dictationDrafts.addForm.title
                            original = model.dictationDrafts.addForm.original
                            showAdd = true
                        } label: {
                            VStack(alignment: .leading) {
                                if !model.dictationDrafts.addForm.title.isEmpty { Text(model.dictationDrafts.addForm.title) }
                                Text(AppL10n.text("In progress")).font(.caption).foregroundStyle(.secondary)
                            }
                        }.accessibilityIdentifier("dictation-resume-create")
                    }

                    ForEach(items) { item in
                        Button { if let cached = model.dictationDrafts.record(item.id) { record = cached; path = [cached.id] }; perform { api, current in let value = try await api.dictation(id: item.id); if current() { try accept(value) } } } label: {
                            DictationLibraryCard(item: item)
                        }.buttonStyle(.plain)
                        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                        .listRowSeparator(.hidden).listRowBackground(Color.clear)
                        .accessibilityIdentifier("dictation-row")
                        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                            if model.session.canWrite && !busy && !saving && !deleting.contains(item.id) {
                                // No destructive role: keep the row until server acknowledgement.
                                Button("history.delete", systemImage: "trash") { requestDelete(item.id) }
                                    .tint(.red)
                                    .accessibilityIdentifier("dictation-swipe-delete")
                            }
                        }
                        .disabled(busy || saving || deleting.contains(item.id))
                    }
                    ForEach(model.dictationDrafts.recoveries) { recovery in
                        VStack(alignment: .leading) {
                            Text(recovery.title).font(.headline)
                            Text("Deleted on another device · draft saved locally").font(.caption)
                            ShareLink("Export draft", item: recovery.draft)
                        }.accessibilityIdentifier("dictation-recovery")
                    }
                    if let error { Text(error).font(.footnote).foregroundStyle(.secondary) }
                    VStack(alignment:.leading,spacing:4) {
                        Text(dictationText("spend.monthly",["amount":speechSpend?.scope == "owner_attributed_speech_receipts" ? speechSpend?.reportedMicroUSD.map { (Double($0)/1_000_000).formatted(.currency(code:"USD").precision(.fractionLength(4))) } ?? AppL10n.text("spend.unknown") : AppL10n.text("spend.unknown")]))
                        if let spend=speechSpend, spend.unsettledReservations > 0 {Text(dictationText("spend.unsettled",["n":String(spend.unsettledReservations)]))}
                        Text("spend.scope")
                    }.font(.caption2).foregroundStyle(.secondary).accessibilityIdentifier("dictation-speech-spend")
                        .listRowSeparator(.hidden).listRowBackground(Color.clear)
                }.listStyle(.plain).scrollContentBackground(.hidden)
                .background(Color(uiColor: .systemGroupedBackground))
                .refreshable { load(); await task?.value }
                .navigationTitle("feature.dictation")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar(.visible, for: .navigationBar)
                .toolbar {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button("Add text", systemImage: "plus") { showAdd = true }
                            .accessibilityIdentifier("dictation-add").disabled(!model.session.canWrite)
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button("Einstellungen", systemImage: "gearshape") { showSettings = true }
                            .accessibilityIdentifier("main-settings")
                    }
                }
                .navigationDestination(for: String.self) { id in
                    if let value = record, value.id == id {
                        practice(value)
                            .disabled(deleting.contains(value.id))
                            .navigationTitle(value.title)
                            .navigationBarTitleDisplayMode(.inline)
                            .toolbar(.visible, for: .navigationBar)
                            .toolbar {
                                ToolbarItem(placement: .topBarTrailing) { attemptMenu(value).disabled(deleting.contains(value.id)) }
                            }
                    }
                }
        }
        .onChange(of: path) { old, next in
            if let id = next.last, record?.id != id { record = model.dictationDrafts.record(id) }
            if !old.isEmpty && next.isEmpty {
                draftFocused = false; readingDismissed = nil
                options = nil; pendingOptionsAction = nil; revealTarget = nil
                photo = nil
                // Back/swipe-back never waits on the network; the local draft was
                // persisted on every keystroke. Show locally created attempts even
                // when a previous save is still in flight, then refresh if possible.
                items = model.dictationDrafts.records.sorted { $0.created == $1.created ? $0.id < $1.id : $0.created > $1.created }
                save { load() }
            }
        }
        .onChange(of: isSelected) { _, selected in if !selected { options=nil; pendingOptionsAction=nil; revealTarget=nil; photo=nil; save() } }
        .task(id: model.session.generation) {
            guard loadedGeneration != model.session.generation else { return }
            loadedGeneration = model.session.generation
            let destination = path.last
            clear(); load()
            if let destination, let saved = model.dictationDrafts.record(destination) { record = saved; path = [destination] }
        }
        .onChange(of: phase) { _, next in if next != .active { save() } }
        .onChange(of: record?.id) { _, id in
            options=nil; pendingOptionsAction=nil; revealTarget=nil
            photo = nil;completeAttempt=false; readingDismissed = nil
            if let record { playbackSession.select(record, model:model) };originalVisible=nil
            path = id.map { [$0] } ?? []
        }
        .onDisappear { photo=nil;save() }
        .onChange(of: playbackSession.openRequest) { _, _ in
            guard let value = playbackSession.record else { return }
            // Reuse the existing destination if already open: no fetch, create, or focus reset.
            if record?.id != value.id { record = value }
            if path != [value.id] { path = [value.id] }
        }
        .onChange(of: mediaRevision) { _, _ in
            guard let latest = model.dictationDrafts.record(record?.id ?? "") else { return }
            record?.playback = latest.playback
            record?.ready = latest.ready
            record?.step = latest.step
            if latest.checked { record = latest }
        }
        .onChange(of: record?.checked) { _, checked in if checked == true { photo=nil } }
        .sheet(item: $options, onDismiss: finishOptionsAction) { presentation in
            NavigationStack {
                Form {
                    if let value = record, optionsAreCurrent(presentation) {
                        optionsContent(value, presentation: presentation)
                    }
                }
                .navigationTitle("More options")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) {
                        Button { options = nil } label: {
                            Text("Fertig").frame(minWidth:44,minHeight:44).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("dictation-options-close")
                    }
                }
            }
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .sheet(item: $photo) { presentation in
            DictationCameraSheet(ownerID: String(presentation.context.generation), attemptID: presentation.context.attempt,
                onInsert: { text, replace in
                    guard photo?.id == presentation.id, isSelected, path.last == presentation.context.attempt,
                          let current = record, !current.checked, !busy,
                          model.dictationDrafts.record(current.id) != nil,
                          model.dictationDrafts.conflict(current.id) == nil,
                          let next = presentation.context.applying(text, replacing: replace, to: current.draft,
                              generation: model.session.generation, attempt: current.id) else { return false }
                    editDraft(next)
                    photo = nil
                    return true
                }, onCancel: { if photo?.id == presentation.id { photo=nil } })
        }
        .confirmationDialog("Showing the original counts as help for this attempt. Continue?", isPresented:$confirmReveal,titleVisibility:.visible) {
            Button("Show original") {
                guard let context = revealTarget, optionsAreCurrent(context) else { return }
                revealTarget = nil; action("reveal")
            }
            Button("Cancel",role:.cancel) {menuAXFocused=true;menuFocused=true}
        }
        .confirmationDialog("Delete this attempt and its draft?", isPresented: $confirmDelete) {
            Button("Delete attempt", role: .destructive) {
                guard let id = deleteTarget, deleteGeneration == model.session.generation else { return }
                deleteTarget = nil
                if record?.id == id { save { deleteAttempt(id) } }
                else { deleteAttempt(id) }
            }
        }
        .sheet(isPresented: $showAdd) {
            NavigationStack {
                Form {
                    TextField("Title", text: Binding(get:{title},set:{title=$0;saveAddForm()})).disabled(model.dictationDrafts.addForm.pending != nil).accessibilityIdentifier("dictation-title")
                    Picker("Text language", selection: .constant("de")) { Text(verbatim: "Deutsch").tag("de") }
                    TextEditor(text: Binding(get:{original},set:{original=$0;saveAddForm()})).disabled(model.dictationDrafts.addForm.pending != nil).frame(minHeight: 180).accessibilityIdentifier("dictation-original")
                    Text("German · up to 1800 characters / 300 words. Computer-generated voice.").font(.footnote)
                    if let error { Text(error).font(.footnote) }
                }.navigationTitle("Add text").navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) { Button("Cancel") { showAdd = false } }
                        ToolbarItem(placement: .confirmationAction) { Button("Save") {
                            perform { api, current in
                                let body = try model.dictationDrafts.pendingCreate()
                                let value: DictationRecord
                                do { value = try await api.dictation(method:"POST",body:body) }
                                catch APIError.http(400) {
                                    if current() { try model.dictationDrafts.rejectCreate();self.error = AppL10n.text("Use German text up to 1800 characters / 300 words and a title up to 80 characters.") }
                                    return
                                }
                                guard current() else { return }
                                try model.dictationDrafts.finishCreate(value); record = model.dictationDrafts.record(value.id); title = ""; original = ""; showAdd = false
                            }
                        }.disabled(busy || title.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty || original.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty || original.unicodeScalars.count > 1800).accessibilityIdentifier("dictation-create") }
                    }
            }
        }
    }
    private func isReading(_ value: DictationRecord) -> Bool {
        value.id != readingDismissed && value.canPreview && model.dictationDrafts.conflict(value.id) == nil
    }
    private func practice(_ value: DictationRecord) -> some View {
        let reading = isReading(value)
        let outlined = !reading && value.playbackPolicyVersion == 2 && value.mode == "sentences" && !value.plan.isEmpty
        let wide = outlined && sizeClass == .regular && !textSize.isAccessibilitySize
        let layout = wide ? AnyLayout(HStackLayout(alignment: .top, spacing: 24))
                          : AnyLayout(VStackLayout(alignment: .leading, spacing: 16))
        return ScrollViewReader { proxy in
            ScrollView {
                layout {
                    if outlined {
                        DictationPacingTimeline(record: value, waiting: policyPlayer?.waiting == true)
                            .frame(width: wide ? 260 : nil).id(value.id)
                    }
                    VStack(alignment: .leading, spacing: 16) {
                        if reading {
                            DictationReadingView(attempt: value.id, active: isSelected && path.last == value.id &&
                                phase == .active && model.session.canWrite && !busy && !deleting.contains(value.id))
                                .id(value.id)
                        } else if value.playbackPolicyVersion != 2 {
                            DictationRules(record: value)
                        }
                        if !value.checked { transport(value, reading: reading) }
                        if let failure = playbackSession.error { Text(failure).font(.footnote).foregroundStyle(.secondary) }
                        if value.assisted { Text("With hint · assisted").font(.caption) }
                        if !reading && value.segment != nil {
                            if value.supportsPlaybackPolicy {
                                Text(AppL10n.text("dictation.listens").replacingOccurrences(of:"{n}",with:String(value.playback?.wholeStarts ?? 0)).replacingOccurrences(of:"{total}",with:"4")).font(.caption).foregroundStyle(.secondary).accessibilityIdentifier("dictation-starts")
                                if value.mode == "sentences" && value.playbackPolicyVersion != 2 {Text(AppL10n.text("dictation.policy.step").replacingOccurrences(of:"{n}",with:String(value.policyStep)).replacingOccurrences(of:"{total}",with:String(max(1,value.plan.count-1)))).font(.caption).foregroundStyle(.secondary)}
                            }
                            if value.supportsPlaybackPolicy && (value.playback?.wholeStarts ?? 0) >= 4 {Text("dictation.limit").font(.footnote).foregroundStyle(.secondary)}
                            if value.playbackPolicyVersion == nil && !value.checked && value.mode == "sentences" && value.step < value.plan.count - 1 { Button("Next") { transition(.next) }.disabled(busy || saving).accessibilityIdentifier("dictation-next") }
                        }
                        if !reading { writingArea(value) }
                        if let server = model.dictationDrafts.conflict(value.id) {
                            VStack(alignment: .leading, spacing: 8) {
                                Text("Draft conflict").font(.headline)
                                Text("Your draft").font(.caption); Text(value.draft).textSelection(.enabled)
                                Text("Server draft").font(.caption); Text(server.draft).textSelection(.enabled)
                                ShareLink("Export draft", item: value.draft)
                                HStack {
                                    Button("Rebase my draft") { do { try model.dictationDrafts.rebase(value.id);record=model.dictationDrafts.record(value.id);save() } catch { self.error=AppL10n.text("Not saved. Retry before leaving.") } }.disabled(server.checked)
                                    Button("Use server draft") { do { try model.dictationDrafts.useServer(value.id);record=model.dictationDrafts.record(value.id) } catch { self.error=AppL10n.text("Not saved. Retry before leaving.") } }
                                }
                            }.accessibilityIdentifier("dictation-conflict")
                        }
                        if let text = value.text, value.assisted || originalVisible == value.id { Text("Original").font(.headline); Text(text).textSelection(.enabled).accessibilityIdentifier("dictation-revealed") }
                        if let receipt=value.assessment {
                            DictationAssessmentView(receipt:receipt,recover:{recoverAssessment()},cancel:{recoverAssessment(cancel:true)})
                        } else if value.checked {
                            Text("Exact text comparison, not a language-level assessment.").font(.caption)
                            if value.differences?.isEmpty != false { Text("Matches the original.") }
                            ForEach(Array((value.differences ?? []).enumerated()), id: \.offset) { _, d in Text(verbatim: "\(AppL10n.text(d.kind)): \(d.original.isEmpty ? "—" : d.original) → \(d.written.isEmpty ? "—" : d.written)").font(.callout) }
                        }
                        if busy && !preparing { ProgressView() }
                        if let error { Text(error).font(.footnote).foregroundStyle(.secondary) }
                    }.frame(maxWidth: .infinity, alignment: .leading)
                }.frame(maxWidth: 920, alignment: .leading).padding()
            }
            .scrollDismissesKeyboard(.interactively)
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardDidShowNotification)) { _ in
                if draftFocused { proxy.scrollTo("dictation-draft-header", anchor: .bottom) }
            }
        }
    }

    private func transport(_ value: DictationRecord, reading: Bool) -> some View {
        let label = preparing ? "Cancel preparation" : playbackSession.canStop ? "Stop" : playbackSession.label
        let symbol = preparing ? "xmark" : playbackSession.canStop ? "stop.fill" : label == "Next" ? "forward.end.fill" : "play.fill"
        return Button {
            if reading { readingDismissed = value.id }
            if preparing { playbackSession.interrupt() }
            else if playbackSession.canStop { playbackSession.stop() }
            else { playbackSession.activate() }
        } label: {
            Label(AppL10n.text(label), systemImage: symbol)
                .font(.headline).frame(maxWidth: .infinity, minHeight: 44)
        }
        .buttonStyle(.borderedProminent).tint(.primary)
        .foregroundStyle(Color(uiColor: .systemBackground))
        .disabled(busy || saving || (!preparing && !playbackSession.canStop && playbackSession.disabled))
        .accessibilityIdentifier("dictation-manual-transport")
    }

    @ViewBuilder private func writingArea(_ value: DictationRecord) -> some View {
        TextField("", text: Binding(get: { record?.draft ?? "" }, set: editDraft),
                  prompt: Text("What you heard"), axis: .vertical)
            .lineLimit((textSize.isAccessibilitySize ? 2 : 4)...14)
            .focused($draftFocused).autocorrectionDisabled().textInputAutocapitalization(.never)
            .padding(14).background(.quaternary.opacity(0.2), in: RoundedRectangle(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(.quaternary))
            .disabled(value.checked || (busy && !preparing))
            .accessibilityLabel("What you heard").accessibilityIdentifier("dictation-draft")
        if !value.checked {
            HStack {
                Button {
                    draftFocused = false
                    cancelTransport()
                    photo = PhotoPresentation(context: DictationPhotoInsertion(generation: model.session.generation, attempt: value.id))
                } label: { Image(systemName:"camera").font(.system(size:22)).frame(width:44,height:44).contentShape(Rectangle()) }
                    .buttonStyle(.plain)
                    .accessibilityLabel(Text("dictation.camera.title", tableName:"DictationCamera"))
                    .accessibilityIdentifier("dictation-camera")
                    .disabled(busy || model.dictationDrafts.conflict(value.id) != nil)
                Spacer()
                Button("Check") { action("check") }.buttonStyle(.borderedProminent).controlSize(.large).tint(.primary).foregroundStyle(Color(uiColor:.systemBackground)).frame(minHeight:44).disabled(value.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty || busy || saving).accessibilityIdentifier("dictation-check")
            }.dynamicTypeSize(...DynamicTypeSize.xxxLarge).id("dictation-draft-header")
        }
    }

    private func attemptMenu(_ value: DictationRecord) -> some View {
        Button {
            options = OptionsPresentation(attempt: value.id, generation: model.session.generation)
        } label: { Label("More options", systemImage: "ellipsis").labelStyle(.iconOnly).frame(width:44,height:44) }
        .accessibilityIdentifier("dictation-menu").accessibilityFocused($menuAXFocused).focused($menuFocused)
    }
    private func optionsAreCurrent(_ context: OptionsPresentation) -> Bool {
        context.generation == model.session.generation && context.attempt == record?.id && path.last == context.attempt && isSelected
    }
    private func queueOptionsAction(_ action: OptionsAction, context: OptionsPresentation) {
        guard optionsAreCurrent(context), options?.id == context.id else { return }
        pendingOptionsAction = (context, action)
        options = nil
    }
    private func finishOptionsAction() {
        menuAXFocused = true; menuFocused = true
        guard let (context, action) = pendingOptionsAction else { return }
        pendingOptionsAction = nil
        guard optionsAreCurrent(context), let value = record else { return }
        switch action {
        case .write:
            readingDismissed = value.id
            draftFocused = true
        case .reveal:
            if value.checked { originalVisible = value.id }
            else { revealTarget = context; confirmReveal = true }
        case .delete: requestDelete(value.id)
        case .replay(let step):
            guard !busy, !saving, playbackSession.canReplay(step: step) else { return }
            playbackSession.replay(step: step)
        case .newAttempt:
            save { perform { api, current in
                guard optionsAreCurrent(context) else { return }
                let body = try model.dictationDrafts.pendingAttempt(source: value.id)
                let next = try await api.dictation(id: value.id, action: "attempts", method: "POST", body: body)
                guard current(), optionsAreCurrent(context) else { return }
                try model.dictationDrafts.finishAttempt(source: value.id, value: next)
                record = model.dictationDrafts.record(next.id)
            } }
        }
    }
    @ViewBuilder private func optionsContent(_ value: DictationRecord, presentation: OptionsPresentation) -> some View {
        if !value.checked {
            Section("dictation.options.playback") {
                Picker("Mode", selection: Binding(get:{record?.mode ?? "whole"},set:{ mode in
                    guard optionsAreCurrent(presentation) else { return }
                    transition(mode == "whole" ? .whole : .sentences)
                })) {
                    Text("Whole text").tag("whole"); Text("By sentences").tag("sentences")
                }.pickerStyle(.inline)
                    .disabled(busy || saving || policyPlayer?.busy == true)
                    .accessibilityIdentifier("dictation-mode")
                VStack(alignment: .leading) {
                    Text("Speed")
                    Picker("Speed", selection: Binding(get:{player.rate},set:{ if optionsAreCurrent(presentation) { player.rate=$0 } })) {
                        Text(verbatim:"0.75×").tag(Float(0.75)); Text(verbatim:"1×").tag(Float(1)); Text(verbatim:"1.25×").tag(Float(1.25))
                    }.pickerStyle(.segmented).accessibilityIdentifier("dictation-options-speed")
                }
                if !player.playing && policyPlayer?.waiting != true && value.playback?.active == nil {
                    if value.playbackPolicyVersion == 2 && (value.playback?.listens?.isEmpty != false) {
                        VStack(alignment: .leading) {
                            Text("pacing.repeats")
                            // Missing pacing on an old plan is not a new preference.
                            // New attempts receive the server's default of three.
                            Picker("pacing.repeats", selection: Binding(get:{record?.pacing?.repeats ?? 2},set:{
                                if optionsAreCurrent(presentation) { configurePacing(repeats:$0,gap:record?.pacing?.gapSeconds ?? 3) }
                            })) {
                                Text(verbatim:"2×").tag(2); Text(verbatim:"3×").tag(3)
                            }.pickerStyle(.segmented).disabled(busy || saving).accessibilityIdentifier("dictation-pacing-repeats")
                        }
                        Toggle("pacing.long", isOn: Binding(get:{record?.pacing?.gapSeconds == 8},set:{
                            if optionsAreCurrent(presentation) { configurePacing(repeats:record?.pacing?.repeats ?? 2,gap:$0 ? 8 : 3) }
                        })).disabled(busy || saving).accessibilityIdentifier("dictation-pacing-long")
                    } else if value.playbackPolicyVersion != 2 {
                        Button("pacing.upgrade") { configurePacing(repeats:2,gap:3) }.disabled(busy || saving)
                    }
                    if model.dictationDrafts.pacingRequest(id:value.id) != nil {
                        Button("pacing.retry") { configurePacing(repeats:value.pacing?.repeats ?? 2,gap:value.pacing?.gapSeconds ?? 3) }.disabled(busy || saving)
                    }
                }
                if let step = value.lastCompletedFragment {
                    Button("pacing.extra") { queueOptionsAction(.replay(step), context:presentation) }
                        .disabled(busy || saving || !playbackSession.canReplay(step:step))
                        .accessibilityIdentifier("dictation-extra-replay")
                }
            }
        }
        Section("dictation.options.assistance") {
            if isReading(value) {
                Button("preview.write") { queueOptionsAction(.write, context: presentation) }
                    .accessibilityIdentifier("dictation-write")
            } else if !value.checked {
                Toggle("assessment.finished", isOn:$completeAttempt).disabled(busy).accessibilityIdentifier("dictation-complete")
            }
            if !isReading(value) && !(value.text != nil && (value.assisted || originalVisible == value.id)) {
                Button("Show original") { queueOptionsAction(.reveal, context:presentation) }
                    .disabled(busy || saving).accessibilityIdentifier("dictation-reveal")
            }
        }
        Section {
            DisclosureGroup("Audio details") {
                Text("dictation.paid.notice"); Text("dictation.budget.notice"); Text("assessment.budget")
            }
        }
        Section {
            Button("New attempt") { queueOptionsAction(.newAttempt, context:presentation) }
                .disabled(busy || saving || !model.session.canWrite)
            Button("Delete attempt", role:.destructive) { queueOptionsAction(.delete, context:presentation) }
                .disabled(busy || saving || deleting.contains(value.id) || !model.session.canWrite)
        }
    }
    private func requestDelete(_ id: String) {
        guard model.session.canWrite, !busy, !saving, !deleting.contains(id) else { return }
        deleteTarget = id; deleteGeneration = model.session.generation; confirmDelete = true
    }
    private func deleteAttempt(_ id: String) {
        guard model.session.canWrite, !deleting.contains(id),
              let value = model.dictationDrafts.record(id) ?? items.first(where: { $0.id == id }),
              let api = try? model.podcastAPI() else { return }
        let generation = model.session.generation
        deleting.insert(id); error = nil
        if playbackSession.attemptID == id { playbackSession.interrupt() }
        Task { @MainActor in
            let current = { model.session.generation == generation && model.session.canWrite }
            defer { if current() { deleting.remove(id) } }
            do {
                guard current(), !Task.isCancelled else { return }
                try await model.dictationDrafts.flush(id: id) { id, body in
                    try await api.dictation(id: id, method: "PUT", body: body)
                }
                guard current() else { return }
                let revision = model.dictationDrafts.record(id)?.revision ?? value.revision
                try await api.deleteDictation(id: id, revision: revision)
                guard current() else { return }
                try model.dictationDrafts.remove(id)
                items.removeAll { $0.id == id }
                if record?.id == id { record = nil }
            } catch {
                guard current() else { return }
                if case APIError.http(401) = error {
                    model.session.rejectUnauthorized(); model.resetSessionContent(); clear()
                } else if case APIError.http(409) = error {
                    await resolveConflict(id: id, api: api, current: current)
                } else {
                    // Retain the exact row and durable draft until acknowledgement.
                    self.error = AppL10n.text("Could not complete. Check your connection or speech-engine availability, then retry.")
                }
            }
        }
    }
    private func editDraft(_ draft: String) {
        record?.draft = String(draft.prefix(2400))
        if let record {
            do { try model.dictationDrafts.update(record) }
            catch { self.error = AppL10n.text("Not saved. Retry before leaving.") }
        }
        draftVersion += 1
        saveTask?.cancel()
        saveTask = Task {
            try? await Task.sleep(for: .milliseconds(700))
            if !Task.isCancelled { save() }
        }
    }
    private func policyController(_ value: DictationRecord) -> DictationPlaybackController? {
        playbackSession.select(value, model:model)
        return playbackSession.controller
    }
    private func cancelTransport() { playbackSession.interrupt();task?.cancel();task=nil;epoch += 1;busy=false }
    private func transition(_ event: DictationEvent) {
        if let value=record,value.supportsPlaybackPolicy,event == .whole || event == .sentences {
            let controller=policyController(value)
            perform {_,current in
                try await controller?.cancel()
                guard current() else {return}
                record?.transition(event)
                if let record {try model.dictationDrafts.update(record)}
            }
        } else {player.stop(resetTiming:event != .ended);record?.transition(event);if let record {do {try model.dictationDrafts.update(record)} catch {self.error=AppL10n.text("Not saved. Retry before leaving.")}};save()}
    }
    private func clear() { options=nil;pendingOptionsAction=nil;revealTarget=nil;confirmReveal=false;confirmDelete=false;deleteTarget=nil;deleteGeneration=nil;deleting=[];originalVisible=nil;epoch += 1;saveFence.reset();task?.cancel();saveTask?.cancel();path=[];items=[];speechSpend=nil;record=nil;title="";original="";error=nil;busy=false;loaded=false;historyConfirmed=false;showAdd=false }
    private func saveAddForm() { do { try model.dictationDrafts.editAdd(title:title,original:original) } catch { self.error=AppL10n.text("Not saved. Retry before leaving.") } }
    private func accept(_ value: DictationRecord) throws { try model.dictationDrafts.accept(value);record = model.dictationDrafts.record(value.id);path=[value.id] }
    private func load() {
        guard deleting.isEmpty else { return }
        do { try model.hydrateDictations();title=model.dictationDrafts.addForm.title;original=model.dictationDrafts.addForm.original;items = model.dictationDrafts.records;loaded = true } catch { self.error = AppL10n.text("Not saved. Retry before leaving.");return }
        perform { api, current in let history = try await api.dictations(); let value=history.items; if current() { speechSpend=history.speechSpend; try model.dictationDrafts.reconcile(value);items = value; loaded = true;historyConfirmed = true;if let selected=record,model.dictationDrafts.record(selected.id)==nil {player.stop();record=nil} } }
    }
    private func save(_ completion: @escaping @MainActor () -> Void = {}) {
        guard !saving, !busy else { return }
        guard let value=record,!value.checked else { completion();return }
        do { try model.dictationDrafts.update(value) } catch { self.error=AppL10n.text("Not saved. Retry before leaving.");return }
        guard model.session.canWrite, let api=try? model.podcastAPI() else { completion();return }
        guard let ticket=saveFence.begin() else { return }
        let generation=model.session.generation, version=draftVersion
        Task { @MainActor in
            defer { saveFence.finish(ticket) }
            do {
                guard saveFence.isCurrent(ticket),model.session.generation==generation,record?.id==value.id else{return}
                try await model.dictationDrafts.flushRecoveringDeletion(id:value.id) { id,body in try await api.dictation(id:id,method:"PUT",body:body) }
                guard let updated=model.dictationDrafts.record(value.id) else { return }
                guard saveFence.isCurrent(ticket),model.session.generation==generation,record?.id==value.id else{return}
                record?.revision=updated.revision
                if version==draftVersion { _=saveFence.finish(ticket);completion() }
                else { Task { @MainActor in await Task.yield();save(completion) } }
            } catch { if saveFence.isCurrent(ticket) && generation==model.session.generation && model.session.canWrite {
                if case APIError.http(401) = error { model.session.rejectUnauthorized();model.resetSessionContent();clear() }
                else if case APIError.http(404) = error {
                    record=nil;items.removeAll { $0.id==value.id }
                }
                else if case APIError.http(409) = error { await resolveConflict(id:value.id,api:api,current:{ saveFence.isCurrent(ticket) && model.session.generation==generation }) }
                else { self.error=AppL10n.text("Not saved. Retry before leaving.") }
            } }
        }
    }
    private func configurePacing(repeats:Int,gap:Int) {
        guard let value=record else {return}
        perform {api,current in
            try await model.dictationDrafts.flush(id:value.id) { id,body in try await api.dictation(id:id,method:"PUT",body:body) }
            guard current() else {return}
            let body=try model.dictationDrafts.pendingPacing(id:value.id,repeats:repeats,gapSeconds:gap)
            let result=try await api.dictation(id:value.id,action:"pacing",method:"POST",body:body)
            guard current() else {return}
            try model.dictationDrafts.finishPacing(id:value.id,body:body,value:result)
            record=model.dictationDrafts.record(value.id)
            if let record {playbackSession.select(record,model:model)}
        }
    }
    private func recoverAssessment(cancel:Bool=false) {
        guard let id=record?.id else {return}
        let generation=model.session.generation
        Task { @MainActor in
            do {
                if cancel {try await model.cancelDictationAssessment(id:id)} else {try await model.recoverDictationAssessment(id:id)}
                if model.session.generation == generation, record?.id == id {record=model.dictationDrafts.record(id)}
            } catch {if model.session.generation == generation {self.error=AppL10n.text("Could not save. Retry.")}}
        }
    }
    private func action(_ action: String) {
        guard let value=record else{return}
        let controller=value.supportsPlaybackPolicy ? policyController(value) : nil
        guard model.dictationDrafts.conflict(value.id)==nil else {self.error=AppL10n.text("Draft conflict");return}
        perform { api, current in
            if let controller {try await controller.cancel()} else {player.stop()}
            guard current() else {return}
            try model.dictationDrafts.update(value)
            try await model.dictationDrafts.flush(id:value.id) { id,body in try await api.dictation(id:id,method:"PUT",body:body) }
            guard current() else { return }; record = model.dictationDrafts.record(value.id)
            if action == "check" {
                try await model.checkDictation(id:value.id,complete:completeAttempt,locale:Locale.current.language.languageCode?.identifier ?? "en")
                if current() {record=model.dictationDrafts.record(value.id)}
                return
            }
            let checked = try await api.dictation(id:value.id,action:action,method:"POST",body:JSONEncoder().encode(["revision":record?.revision ?? value.revision]))
            if current() { try accept(checked);if action == "reveal" {originalVisible=value.id;menuAXFocused=true;menuFocused=true} }
        }
    }
    private func resolveConflict(id:String,api:PodcastAPI,current: @escaping @MainActor () -> Bool) async {
        do {
            let server=try await api.dictation(id:id)
            guard current() else { return }
            try model.dictationDrafts.markConflict(id:id,server:server)
            self.error=AppL10n.text("Draft conflict")
        } catch {
            guard current() else { return }
            if case APIError.http(401) = error {
                model.session.rejectUnauthorized();model.resetSessionContent();clear()
            } else if case APIError.http(404) = error {
                do { try model.dictationDrafts.reconcileDeleted(id);if current() {record=nil;items.removeAll { $0.id==id }} }
                catch { self.error=AppL10n.text("Not saved. Retry before leaving.") }
            } else { self.error=AppL10n.text("conflict") }
        }
    }
    private func perform(_ operation: @escaping @MainActor (PodcastAPI, @escaping @MainActor () -> Bool) async throws -> Void) {
        guard !busy,!saving,model.session.canWrite,let api=try? model.podcastAPI() else{return}
        let generation=model.session.generation,current=epoch
        busy=true;error=nil
        task=Task { @MainActor in
            defer { if epoch==current {busy=false;if record != nil {save()} } }
            guard !Task.isCancelled,generation == model.session.generation,current == epoch,model.session.canWrite else{return}
            do { try await operation(api, { !Task.isCancelled && generation == model.session.generation && current == epoch && model.session.canWrite }) }
            catch {
                if case APIError.http(401) = error,generation==model.session.generation {model.session.rejectUnauthorized();model.resetSessionContent();clear()}
                else if epoch==current && generation==model.session.generation && model.session.canWrite && !Task.isCancelled {
                if case APIError.http(409) = error,let id=record?.id { await resolveConflict(id:id,api:api,current:{ epoch==current && generation==model.session.generation }) }
                else if case APIError.http(404) = error,let id=record?.id {
                    do {try model.dictationDrafts.reconcileDeleted(id);record=nil;items.removeAll{$0.id==id}}
                    catch {self.error=AppL10n.text("Not saved. Retry before leaving.")}
                }
                else { self.error = AppL10n.text("Could not complete. Check your connection or speech-engine availability, then retry.") }
            } }
            if generation != model.session.generation && epoch == current { clear() }
        }
    }
}
