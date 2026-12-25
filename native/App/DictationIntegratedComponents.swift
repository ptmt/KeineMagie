import SwiftUI
import KeineMagieCore

func dictationText(_ key: String, _ values: [String:String] = [:]) -> String {
    values.reduce(AppL10n.text(key)) { $0.replacingOccurrences(of:"{\($1.key)}",with:$1.value) }
}

struct DictationPacingTimeline: View {
    let record: DictationRecord
    let waiting: Bool
    @State private var expanded = false
    @State private var openSentences: Set<Int> = []
    @Environment(\.dynamicTypeSize) private var typeSize
    @Environment(\.horizontalSizeClass) private var sizeClass
    private var anchors: [Int] { record.plan.indices.filter { record.plan[$0].kind != "sentence_repeat" } }
    private func steps(_ anchor: Int) -> [Int] {
        let end=anchors.first(where:{$0 > anchor}) ?? record.plan.count
        return Array(anchor..<end)
    }
    private func completedCount(_ anchor: Int) -> Int {
        steps(anchor).filter { step in record.playback?.listens?.contains(where:{$0.step == step && $0.ended == true && $0.stopped != true && $0.intent == "planned"}) == true }.count
    }
    private func complete(_ anchor: Int) -> Bool { completedCount(anchor) == steps(anchor).count }
    private func progress(_ anchor: Int) -> String {
        dictationText("pacing.progress",["n":String(completedCount(anchor)),"total":String(steps(anchor).count)])
    }
    private var current: Int {
        let next = anchors.last(where:{$0 <= record.policyStep}) ?? 0
        // The cursor already names the next fragment while the user is writing.
        // Keep the last heard phase current until explicit Next admits playback.
        if record.needsManualNext, !waiting {
            return anchors.last(where:{$0 < next}) ?? next
        }
        return next
    }
    private func title(_ anchor: Int) -> String {
        if anchor == 0 { return AppL10n.text("pacing.intro") }
        if record.plan[anchor].kind == "final" { return AppL10n.text("Optional final reading") }
        let segment = record.plan[anchor]
        if let sentence = segment.sentence, groups.first(where: { $0.contains(anchor) })?.count == 1 {
            return dictationText("pacing.sentence", ["n": String(sentence)])
        }
        let number = segment.sentence.flatMap { sentence in segment.fragment.map { "\(sentence).\($0)" } } ?? String(anchors.firstIndex(of:anchor) ?? 1)
        return dictationText("pacing.fragment",["n":number])
    }
    private func status(_ anchor:Int) -> String {
        guard anchor == current else { return AppL10n.text(complete(anchor) ? "pacing.completed" : "pacing.upcoming") }
        if record.checked { return AppL10n.text(complete(anchor) ? "pacing.completed" : "pacing.current") }
        if record.playback?.active?.intent == "extra" { return AppL10n.text("pacing.extra") }
        if waiting { return dictationText("pacing.gap",["n":String(Int(record.repeatGap))]) }
        if record.needsManualNext { return AppL10n.text("pacing.writing") }
        if record.playback?.active != nil, record.plan.indices.contains(record.policyStep), record.plan[record.policyStep].kind.hasPrefix("sentence") {
            return dictationText("pacing.repeat",["n":String(record.policyStep-anchor+1),"total":String(steps(anchor).count)])
        }
        return AppL10n.text("pacing.current")
    }
    @Environment(\.colorScheme) private var colorScheme
    private var quietColor: Color { colorScheme == .dark ? Color(red:0.67,green:0.67,blue:0.71) : Color(red:0.41,green:0.41,blue:0.44) }
    private var completedColor: Color { colorScheme == .dark ? Color(red:0.63,green:0.84,blue:0.70) : Color(red:0.16,green:0.38,blue:0.24) }
    // Only contiguous, explicitly mapped phases form a sentence. Repeat steps
    // belong to their anchor; neither asset deduplication nor repeats add items.
    private var groups: [[Int]] {
        var result: [[Int]] = []
        for anchor in record.mode == "sentences" ? anchors : Array(anchors.prefix(1)) {
            let segment = record.plan[anchor]
            if let sentence = segment.sentence, segment.fragment != nil,
               let last = result.last?.last, record.plan[last].sentence == sentence,
               record.plan[last].fragment != nil {
                result[result.count-1].append(anchor)
            } else { result.append([anchor]) }
        }
        return result
    }
    private func row(_ anchor:Int, displayTitle:String?=nil) -> some View {
        HStack(alignment:.firstTextBaseline,spacing:8) {
            Image(systemName:complete(anchor) ? "checkmark.circle.fill" : anchor == current ? "circle.inset.filled" : "circle")
                .font(.caption).accessibilityHidden(true)
            ViewThatFits(in:.horizontal) {
                HStack(alignment:.firstTextBaseline,spacing:8) {
                    Text(displayTitle ?? title(anchor)).fontWeight(anchor == current ? .semibold : .regular)
                    rowStatus(anchor)
                }.fixedSize(horizontal:true,vertical:false)
                VStack(alignment:.leading,spacing:2) {
                    Text(displayTitle ?? title(anchor)).fontWeight(anchor == current ? .semibold : .regular)
                    rowStatus(anchor)
                }
            }
        }.fixedSize(horizontal:false,vertical:true)
            .foregroundStyle(complete(anchor) ? completedColor : anchor == current ? Color.primary : quietColor)
            .accessibilityElement(children:.contain)
            .accessibilityValue((displayTitle == nil ? "" : title(anchor) + " · ") + status(anchor) + " · " + progress(anchor))
            .accessibilityIdentifier("dictation-timeline-step-\(anchor)")
    }
    @ViewBuilder private func rowStatus(_ anchor:Int) -> some View {
        if anchor == current { Text(status(anchor)).font(.caption).foregroundStyle(quietColor) }
        else if completedCount(anchor) > 0 && !complete(anchor) { Text(progress(anchor)).font(.caption).foregroundStyle(quietColor) }
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if sizeClass == .regular && !typeSize.isAccessibilitySize {
                Text("pacing.plan").font(.headline)
                listeningPlan(maxHeight: 420)
            } else {
                DisclosureGroup(isExpanded: $expanded) {
                    listeningPlan(maxHeight: 210).padding(.top, 8)
                } label: {
                    VStack(alignment: .leading, spacing: 3) {
                        if expanded {
                            Text("pacing.plan").font(.headline)
                        } else {
                            Text(title(current)).font(.subheadline.weight(.semibold))
                            Text(status(current)).font(.caption).foregroundStyle(.secondary)
                        }
                    }
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentShape(Rectangle())
                    .accessibilityLabel(Text("pacing.plan"))
                    .accessibilityValue(title(current) + " · " + status(current))
                }
                .tint(.primary)
                .accessibilityIdentifier("dictation-plan-toggle")
            }
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .background(.quaternary.opacity(0.25), in: RoundedRectangle(cornerRadius: 14))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("dictation-pacing-timeline")
        .onChange(of: current, initial: true) { previous, next in
            for group in groups where group.count > 1 {
                if group.contains(next) { openSentences.insert(group[0]) }
                else if group.contains(previous) { openSentences.remove(group[0]) }
            }
        }
    }

    // Keep the draft and controls within reach even for long recordings.
    private func listeningPlan(maxHeight: CGFloat) -> some View {
        ViewThatFits(in: .vertical) {
            plan.fixedSize(horizontal: false, vertical: true)
            ScrollViewReader { proxy in
                ScrollView {
                    plan
                }
                .onChange(of: current, initial: true) { _, step in
                    let anchor = groups.first(where: { $0.contains(step) })?.first ?? step
                    proxy.scrollTo(anchor, anchor: .center)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: maxHeight, alignment: .topLeading)
    }

    private var plan: some View {
        VStack(alignment:.leading,spacing:8) {
            ForEach(groups, id: \.first) { group in
                let anchor = group[0]
                Group {
                    let segment = record.plan[anchor]
                    if let sentence = segment.sentence, segment.fragment != nil {
                        let heading = dictationText("pacing.sentence",["n":String(sentence)])
                        if group.count == 1 {
                            row(anchor,displayTitle:heading)
                        } else {
                            DisclosureGroup(isExpanded: Binding(
                                get: { openSentences.contains(anchor) },
                                set: { if $0 { openSentences.insert(anchor) } else { openSentences.remove(anchor) } }
                            )) {
                                DictationFlow {
                                    ForEach(group,id:\.self) { child in
                                        row(child,displayTitle:"\(sentence).\(record.plan[child].fragment!)")
                                    }
                                }.padding(.vertical, 6)
                            } label: {
                                HStack {
                                    Text(heading).fontWeight(.medium)
                                    Spacer()
                                    Text(verbatim: "\(group.filter(complete).count)/\(group.count)").monospacedDigit().font(.caption)
                                }.foregroundStyle(group.contains(current) ? Color.primary : quietColor)
                                    .frame(minHeight: 44)
                            }
                            .accessibilityIdentifier("dictation-sentence-\(sentence)")
                        }
                    } else { row(anchor) }
                }.id(anchor)
            }
        }.font(.subheadline).frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// Noninteractive text phases wrap at their measured Dynamic Type size.
struct DictationFlow: Layout {
    var spacing: CGFloat = 16
    private func frames(width:CGFloat, subviews:Subviews) -> [CGRect] {
        var frames:[CGRect] = [], x:CGFloat = 0, y:CGFloat = 0, height:CGFloat = 0
        for view in subviews {
            let ideal = view.sizeThatFits(.unspecified)
            let size = view.sizeThatFits(ProposedViewSize(width:min(width,ideal.width),height:nil))
            if x > 0 && x + size.width > width { x = 0; y += height + 6; height = 0 }
            frames.append(CGRect(origin:CGPoint(x:x,y:y),size:size))
            x += size.width + spacing; height = max(height,size.height)
        }
        return frames
    }
    func sizeThatFits(proposal:ProposedViewSize,subviews:Subviews,cache:inout ()) -> CGSize {
        let width = proposal.width ?? subviews.reduce(CGFloat(0)) { $0 + $1.sizeThatFits(.unspecified).width + spacing }
        let frames = frames(width:width,subviews:subviews)
        return CGSize(width:width,height:frames.map(\.maxY).max() ?? 0)
    }
    func placeSubviews(in bounds:CGRect,proposal:ProposedViewSize,subviews:Subviews,cache:inout ()) {
        for (view,frame) in zip(subviews,frames(width:bounds.width,subviews:subviews)) {
            view.place(at:CGPoint(x:bounds.minX+frame.minX,y:bounds.minY+frame.minY),proposal:ProposedViewSize(frame.size))
        }
    }
}

struct DictationAssessmentView: View {
    let receipt: DictationAssessmentReceipt
    let recover: () -> Void
    let cancel: () -> Void
    private func passage(source: Bool) -> Text {
        receipt.alignment.spans.filter{$0.kind != "unattempted"}.reduce(Text(verbatim:"")) { result, span in
            let literal=source ? span.original : span.written
            let color: Color = span.kind == "equal" ? .primary : span.kind == "omission" ? .red : span.kind == "addition" ? .blue : .orange
            return result + Text(verbatim:literal).foregroundColor(color)
        }
    }
    var body: some View {
        VStack(alignment:.leading,spacing:12) {
            Text("assessment.title").font(.headline)
            Text(dictationText("assessment.coverage",["exact":String(receipt.alignment.exactWords),"attempted":String(receipt.alignment.attemptedWords),"total":String(receipt.alignment.sourceWords)])).font(.callout)
            Text(AppL10n.text(receipt.alignment.complete ? "assessment.complete" : "assessment.partial")).font(.footnote).foregroundStyle(.secondary)
            Text("Original").font(.caption); passage(source:true).textSelection(.enabled)
            Text("What you heard").font(.caption); passage(source:false).textSelection(.enabled)
            if receipt.alignment.unattemptedWords > 0 {
                DisclosureGroup(dictationText("assessment.unattempted",["words":String(receipt.alignment.unattemptedWords)])) {
                    ScrollView { Text(verbatim:receipt.alignment.spans.filter{$0.kind == "unattempted"}.map(\.original).joined()).textSelection(.enabled) }.frame(maxHeight:180)
                }
            }
            Text(AppL10n.text("assessment.state."+receipt.state)).font(.callout).accessibilityIdentifier("dictation-assessment-state")
            if receipt.state == "pending" {
                ProgressView();Button("Cancel",action:cancel).frame(minHeight:44)
            }
            if receipt.state == "failed" {
                Text(AppL10n.text(receipt.error == "llm_quota" ? "assessment.llmQuota" : "assessment.failure")).font(.footnote)
            }
            ForEach(Array((receipt.result?.notes ?? []).enumerated()),id:\.offset) { _, note in
                VStack(alignment:.leading,spacing:6) {
                    Text(AppL10n.text("assessment."+note.category)).font(.caption.bold())
                    Text(verbatim:"\(note.sourceQuote) → \(note.answerQuote)").font(.callout)
                    Text(verbatim:note.explanation).textSelection(.enabled)
                }
            }
            Button("assessment.recover",action:recover).frame(minHeight:44)
            DisclosureGroup("assessment.context") {
                VStack(alignment:.leading,spacing:8) {
                    Text(AppL10n.text(receipt.assisted ? "assessment.assisted" : "assessment.unassisted"))
                    Text(AppL10n.text(receipt.assistanceSummary?.tracking == "partial" ? "assessment.acceptedOnly" : "assessment.replaysUnknown"))
                    ForEach(Array((receipt.assistanceSummary?.segments ?? []).enumerated()),id:\.offset) { _, segment in
                        Text(dictationText("assessment.replayCounts",["n":String(segment.step),"planned":String(segment.plannedStarted),"extra":String(segment.extraRequested),"started":String(segment.started),"ended":String(segment.completed)]))
                    }
                }.font(.footnote).foregroundStyle(.secondary)
            }
        }.accessibilityElement(children: .contain)
            .accessibilityIdentifier("dictation-assessment")
    }
}
