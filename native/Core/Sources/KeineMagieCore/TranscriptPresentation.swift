import Foundation

/// Ephemeral reading blocks. Every member remains an original array index;
/// blocks are never learning, citation, search, or save targets.
public enum TranscriptPresentation {
    public struct Group: Identifiable, Equatable, Sendable {
        public let id: Int
        public let indices: [Int]
    }
    public static func parallel(width: Double, accessibility: Bool) -> Bool {
        width >= 700 && !accessibility
    }
    public static func groups(_ segments: [PodcastSegment]) -> [Group] {
        var result: [Group] = []
        var size = 0
        for index in segments.indices {
            let segment = segments[index]
            let length = segment.text.utf16.count + (segment.translation?.utf16.count ?? 0)
            if let group = result.last, index > 0 {
                let previous = segments[index - 1]
                if complete(segment), complete(previous), timed(segment), timed(previous),
                   !sentenceEnd(previous.text), segment.start >= previous.start,
                   segment.start - previous.end <= 1.5, segment.start >= previous.end - 0.25,
                   segment.speaker == previous.speaker, segment.speakerID == previous.speakerID,
                   segment.sourceLanguage == previous.sourceLanguage, segment.targetLanguage == previous.targetLanguage,
                   segment.language == previous.language, group.indices.count < 6,
                   segment.end - segments[group.id].start <= 24, size + length + 2 <= 680 {
                    result[result.count - 1] = Group(id: group.id, indices: group.indices + [index])
                    size += length + 2
                    continue
                }
            }
            result.append(Group(id: index, indices: [index]))
            size = length
        }
        return result
    }
    /// Group on full immutable input, then clip membership to the navigation window.
    public static func visible(_ groups: [Group], in window: Range<Int>) -> [Group] {
        groups.compactMap { group in
            let indices = group.indices.filter { window.contains($0) }
            return indices.isEmpty ? nil : Group(id: group.id, indices: indices)
        }
    }
    /// Only the List scroll target changes; selected/cited/saved indices never do.
    public static func anchor(for index: Int, in groups: [Group]) -> Int {
        groups.first(where: { $0.indices.contains(index) })?.id ?? index
    }
    private static func complete(_ segment: PodcastSegment) -> Bool {
        !segment.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
        !(segment.translation ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }
    private static func timed(_ segment: PodcastSegment) -> Bool {
        segment.start.isFinite && segment.end.isFinite && segment.start >= 0 && segment.end >= segment.start
    }
    private static func sentenceEnd(_ text: String) -> Bool {
        let tail = text.trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: #"[”“’"'»›)\]}]+$"#, with: "", options: .regularExpression)
        guard tail.range(of: #"[.!?…。！？]$"#, options: .regularExpression) != nil else { return false }
        return tail.range(of: #"(?:\b(?:Dr|Prof|Hr|Fr|bzw|usw|ca|Nr|vgl|etc)|\bz\s*\.\s*B|\bd\s*\.\s*h|\bu\s*\.\s*a|\b[A-ZÄÖÜ])\.$"#, options: [.regularExpression, .caseInsensitive]) == nil
    }
}
