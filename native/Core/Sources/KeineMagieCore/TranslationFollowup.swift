import Foundation

public struct TranslationSelection: Codable, Equatable, Sendable {
    public let field: String
    public let unit: String
    public let start: Int
    public let end: Int
    public let text: String
    public static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.field == rhs.field && lhs.unit == rhs.unit && lhs.start == rhs.start && lhs.end == rhs.end && lhs.text.utf16.elementsEqual(rhs.text.utf16)
    }
    public init?(field: String = "translation", start: Int, end: Int, source: String, translation: String) {
        guard field == "source" || field == "translation" else { return nil }
        let value = field == "source" ? source : translation
        let units = Array(value.utf16)
        guard start >= 0, end > start, end <= units.count else { return nil }
        func split(_ i: Int) -> Bool { i > 0 && i < units.count && (0xD800...0xDBFF).contains(units[i-1]) && (0xDC00...0xDFFF).contains(units[i]) }
        guard !split(start), !split(end) else { return nil }
        self.field = field; unit = "UTF-16"; self.start = start; self.end = end
        text = String(decoding: units[start..<end], as: UTF16.self)
    }
    public func isValid(source: String, translation: String) -> Bool {
        guard let exact = Self(field: field, start: start, end: end, source: source, translation: translation) else { return false }
        return unit == exact.unit && Array(text.utf16) == Array(exact.text.utf16)
    }
}

public struct TranslationFollowup: Codable, Identifiable, Sendable {
    public let requestID: String
    public var id: String { requestID }
    public let question: String
    public let answer: String
    public let revisedText: String?
    public let revisedSourceText: String?
    public let currentSource: String?
    public let currentTranslation: String?
    public let selection: TranslationSelection?
    public let createdAt: Date
    public func proposalSource(original: String) -> String { revisedSourceText ?? currentSource ?? original }
    enum CodingKeys: String, CodingKey {
        case requestID = "request_id", question, answer, revisedText = "revised_text"
        case revisedSourceText = "revised_source_text", currentSource = "current_source"
        case currentTranslation = "current_translation", createdAt = "created_at", selection
    }
}

/// Immutable accepted snapshot. Retry reuses this entire body, not a new request ID.
public struct TranslationFollowupInput: Codable, Equatable, Sendable {
    public let historyID: String
    public let requestID: String
    public let question: String
    public let locale: String
    public let expectedTurns: Int
    public let currentSource: String
    public let currentTranslation: String
    public let selection: TranslationSelection?
    public init(historyID: String, requestID: String = UUID().uuidString, question: String, locale: String, expectedTurns: Int, currentSource: String, currentTranslation: String, selection: TranslationSelection? = nil) {
        self.historyID = historyID; self.requestID = requestID; self.question = question; self.locale = locale
        self.expectedTurns = expectedTurns; self.currentSource = currentSource; self.currentTranslation = currentTranslation
        self.selection = selection
    }
    public var isValid: Bool {
        !historyID.isEmpty && historyID.utf8.count <= 128 && !historyID.contains(where: { $0 == "/" || $0 == "\\" }) &&
        !requestID.isEmpty && requestID.utf8.count <= 128 && !question.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
        question.unicodeScalars.count <= 2000 && (0..<6).contains(expectedTurns) &&
        ["en", "de", "ru", "es", "fr"].contains(locale) && currentSource.unicodeScalars.count <= 8000 && currentTranslation.unicodeScalars.count <= 8000 && (selection?.isValid(source: currentSource, translation: currentTranslation) ?? true)
    }
    public func matchesSelectionContext(_ other: Self) -> Bool {
        selection == other.selection && currentSource.utf16.elementsEqual(other.currentSource.utf16) && currentTranslation.utf16.elementsEqual(other.currentTranslation.utf16)
    }
    public func validates(_ record: TranslationRecord, original: TranslationRecord) -> Bool {
        record.id == historyID && record.text.utf16.elementsEqual(original.text.utf16) && record.translation.utf16.elementsEqual(original.translation.utf16) &&
        record.sourceLanguage == original.sourceLanguage && record.targetLanguage == original.targetLanguage &&
        record.instructions == original.instructions &&
        record.followups.count > expectedTurns && record.followups.count <= 6 &&
        record.followups.prefix(original.followups.count).map(\.requestID) == original.followups.map(\.requestID) &&
        record.followups.contains { $0.requestID == requestID && $0.question.utf16.elementsEqual(question.utf16) && $0.currentSource?.utf16.elementsEqual(currentSource.utf16) == true && $0.currentTranslation?.utf16.elementsEqual(currentTranslation.utf16) == true && $0.selection == selection } &&
        Set(record.followups.map(\.requestID)).count == record.followups.count &&
        record.followups.allSatisfy { turn in
            !turn.answer.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && turn.answer.unicodeScalars.count <= 12000 &&
            (turn.revisedText == nil || (!turn.revisedText!.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && turn.revisedText!.unicodeScalars.count <= 16000)) &&
            (turn.revisedSourceText == nil || (turn.revisedText != nil && !turn.revisedSourceText!.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && turn.revisedSourceText!.unicodeScalars.count <= 8000))
        }
    }
    enum CodingKeys: String, CodingKey {
        case historyID = "history_id", requestID = "request_id", question, locale, expectedTurns = "expected_turns"
        case currentSource = "current_source", currentTranslation = "current_translation", selection
    }
}

/// Owner-scoped cache only; never grants identity or starts work on restoration.
public struct TranslationDiscussionDraft: Codable, Sendable {
    public var question: String
    public var request: TranslationFollowupInput?
    public var selectionQuestion: String?
    public var selectionRequest: TranslationFollowupInput?
    public init(question: String = "", request: TranslationFollowupInput? = nil) { self.question = question; self.request = request }
}
