import SwiftUI
import UIKit

func selectionCopy(_ locale: Locale) -> [String] {
    switch locale.language.languageCode?.identifier {
    case "de": ["Auswahl klären", "Was möchtest du ändern?"]
    case "ru": ["Уточнить выделенное", "Что вы хотите изменить?"]
    case "es": ["Aclarar selección", "¿Qué quieres cambiar?"]
    case "fr": ["Préciser la sélection", "Que souhaitez-vous modifier ?"]
    default: ["Clarify selection", "What would you like to change?"]
    }
}

/// System selection/menu with exact UTF-16 offsets; no inference on selection.
struct TranslationSelectableText: UIViewRepresentable {
    let text: String
    let actionTitle: String
    var clarify: ((NSRange) -> Void)?
    var highlights: [NSRange] = []
    func makeCoordinator() -> Coordinator { Coordinator() }
    func makeUIView(context: Context) -> UITextView {
        let view = UITextView()
        view.isEditable = false; view.isSelectable = true; view.isScrollEnabled = false
        view.backgroundColor = .clear; view.textContainerInset = .zero
        view.textContainer.lineFragmentPadding = 0
        view.adjustsFontForContentSizeCategory = true
        view.delegate = context.coordinator
        view.accessibilityIdentifier = "translation-result-text"
        view.accessibilityTraits = .staticText
        return view
    }
    func updateUIView(_ view: UITextView, context: Context) {
        if Array(view.text.utf16) != Array(text.utf16) || context.coordinator.highlights != highlights {
            let attributed = NSMutableAttributedString(string: text)
            for range in highlights where range.location >= 0 && NSMaxRange(range) <= attributed.length {
                attributed.addAttribute(.backgroundColor, value: UIColor.systemYellow.withAlphaComponent(0.35), range: range)
            }
            view.attributedText = attributed
            context.coordinator.highlights = highlights
        }
        view.font = .preferredFont(forTextStyle: .title3)
        view.textColor = .label
        view.accessibilityLabel = text
        context.coordinator.text = text
        context.coordinator.title = actionTitle
        context.coordinator.clarify = clarify
    }
    func sizeThatFits(_ proposal: ProposedViewSize, uiView: UITextView, context: Context) -> CGSize? {
        guard let width = proposal.width else { return nil }
        return uiView.sizeThatFits(CGSize(width: width, height: .greatestFiniteMagnitude))
    }
    @MainActor final class Coordinator: NSObject, UITextViewDelegate {
        var highlights: [NSRange] = []
        var text = ""
        var title = ""
        var clarify: ((NSRange) -> Void)?
        func textView(_ textView: UITextView, editMenuForTextIn range: NSRange, suggestedActions: [UIMenuElement]) -> UIMenu? {
            guard range.length > 0, let clarify else { return nil }
            let captured = text
            let action = UIAction(title: title, image: UIImage(systemName: "text.bubble")) { [weak self, weak textView] _ in
                guard let self, let textView, Array(self.text.utf16) == Array(captured.utf16), Array(textView.text.utf16) == Array(captured.utf16) else { return }
                clarify(range)
            }
            return UIMenu(children: [action] + suggestedActions)
        }
    }
}
