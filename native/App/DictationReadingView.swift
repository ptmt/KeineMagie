import SwiftUI
import KeineMagieCore

/// First reading only. Source text and translation never enter the draft journal.
struct DictationReadingView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var typeSize
    let attempt: String
    let active: Bool
    @State private var reading: DictationPreview?
    @State private var problem: String?
    @State private var retry = 0
    @State private var requestedTranslation = false

    private var columns: Bool { sizeClass == .regular && !typeSize.isAccessibilitySize }
    var body: some View {
        let layout = columns ? AnyLayout(HStackLayout(alignment: .top, spacing: 0))
                             : AnyLayout(VStackLayout(alignment: .leading, spacing: 0))
        layout {
            VStack(alignment: .leading, spacing: 10) {
                Text(AppL10n.text("Original") + " · Deutsch").font(.subheadline.bold()).foregroundStyle(.secondary)
                if let reading {
                    Text(verbatim: reading.text).lineSpacing(5).textSelection(.enabled)
                        .accessibilityIdentifier("dictation-preview-source")
                } else if problem != nil { failure }
                else { ProgressView() }
            }.frame(maxWidth: .infinity, alignment: .leading).padding(16)
            if let reading {
                Divider()
                VStack(alignment: .leading, spacing: 10) {
                    Text(AppL10n.text("preview.translation") + " · Русский").font(.subheadline.bold()).foregroundStyle(.secondary)
                    if !reading.translation.isEmpty {
                        Text(verbatim: reading.translation).lineSpacing(5).textSelection(.enabled)
                            .accessibilityIdentifier("dictation-preview-translation")
                    } else if problem != nil { failure }
                    else { ProgressView("preview.translating").font(.callout) }
                }.frame(maxWidth: .infinity, alignment: .leading).padding(16).background(.quaternary.opacity(0.35))
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(.quaternary))
        .task(id: active ? retry : nil) {
            guard active, reading?.translation.isEmpty != false, problem == nil else { return }
            await load()
        }
    }

    @ViewBuilder private var failure: some View {
        if let problem {
            Text(AppL10n.text(problem)).font(.callout).foregroundStyle(.secondary)
            Button("preview.retry") {
                self.problem = nil
                requestedTranslation = false
                retry += 1
            }.frame(minHeight: 44)
        }
    }

    private func load() async {
        let generation = model.session.generation
        func current() -> Bool {
            !Task.isCancelled && model.session.generation == generation && model.session.canWrite &&
            model.dictationDrafts.record(attempt)?.canPreview == true && model.dictationDrafts.conflict(attempt) == nil
        }
        guard current() else { return }
        do {
            let api = try model.podcastAPI()
            let preview = try await api.dictationPreview(id: attempt)
            guard current() else { return }
            reading = preview
            guard preview.translation.isEmpty else { return }
            guard preview.canTranslate else { problem = "preview.connect"; return }
            // On foreground return, first check for a saved result. A new charge
            // after an interrupted request requires an explicit retry.
            guard !requestedTranslation else { problem = "preview.failed"; return }
            requestedTranslation = true
            let result = try await api.dictationPreview(id: attempt, translate: true)
            guard current() else { return }
            reading = result
        } catch {
            guard current() else { return }
            if case APIError.http(401) = error {
                model.session.rejectUnauthorized()
                model.resetSessionContent()
            } else { problem = reading == nil ? "preview.unavailable" : "preview.failed" }
        }
    }
}
