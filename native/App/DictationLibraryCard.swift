import SwiftUI
import KeineMagieCore

struct DictationLibraryCard: View {
    let item: DictationRecord
    @Environment(\.locale) private var locale
    @Environment(\.colorScheme) private var scheme
    private let stages = ["added", "ready", "started", "completed"]

    private var metadata: String {
        var parts: [String] = []
        if let n = item.wordCount, n > 0 {
            var plural = n == 1 ? "one" : "other"
            if locale.language.languageCode?.identifier == "ru" {
                switch (n % 100, n % 10) {
                case (11...14, _): plural = "many"
                case (_, 1): plural = "one"
                case (_, 2...4): plural = "few"
                default: plural = "many"
                }
            }
            parts.append(dictationText("dictation.words." + plural, ["n": n.formatted()]))
        }
        if let duration = item.audioDurationSeconds, duration > 0, let rounded = Int(exactly: duration.rounded()) {
            let seconds = max(1, rounded)
            parts.append(String(format: "%d:%02d", seconds / 60, seconds % 60))
        }
        return parts.joined(separator: " · ")
    }

    private func milestone(_ stage: String, current: String) -> some View {
        let active = stage == current
        let color: Color = switch stage {
        case "ready": .purple
        case "started": .orange
        case "completed": .green
        default: .blue
        }
        return Text(AppL10n.text("dictation.lifecycle." + stage))
            .font(.caption.weight(active ? .semibold : .regular))
            .foregroundStyle(active ? Color.primary : .secondary)
            .padding(.horizontal, 5).padding(.vertical, 3)
            .background(active ? color.opacity(scheme == .dark ? 0.32 : 0.15) : Color.clear,
                        in: RoundedRectangle(cornerRadius: 5))
            .accessibilityHidden(!active)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            HStack(alignment: .firstTextBaseline) {
                Text(item.title).font(.headline).fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 4)
                Image(systemName: "chevron.right").font(.caption.bold()).foregroundStyle(.tertiary).accessibilityHidden(true)
            }
            if !metadata.isEmpty { Text(metadata).font(.subheadline).foregroundStyle(.secondary).monospacedDigit() }
            if let current = item.checked ? "completed" : item.lifecycleStage, stages.contains(current) {
                DictationFlow(spacing: 3) {
                    ForEach(stages, id: \.self) { milestone($0, current: current) }
                }.padding(.horizontal, -5)
            }
        }
        .padding(16).frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 15))
        .overlay(RoundedRectangle(cornerRadius: 15).stroke(.quaternary))
        .contentShape(RoundedRectangle(cornerRadius: 15))
        .accessibilityElement(children: .combine)
    }
}
