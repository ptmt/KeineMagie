import Foundation

public struct TranscriptProvenance: Codable, Sendable {
    public let rawIndex: Int
    public let fromUTF16: Int
    public let toUTF16: Int
    public let unitFromUTF16: Int
    public let unitToUTF16: Int
    enum CodingKeys: String, CodingKey {
        case rawIndex = "raw_index", fromUTF16 = "from_utf16", toUTF16 = "to_utf16"
        case unitFromUTF16 = "unit_from_utf16", unitToUTF16 = "unit_to_utf16"
    }
}
public struct TranscriptUnit: Codable, Sendable, Identifiable {
    public let id: String
    public let kind: String
    public let segmentIDs: [Int]
    enum CodingKeys: String, CodingKey { case id, kind, segmentIDs = "segment_ids" }
    public enum MarkState: Equatable { case none, mixed, all }
    public func markState(_ favorites: Set<Int>) -> MarkState {
        let count = segmentIDs.filter(favorites.contains).count
        return count == 0 ? .none : count == segmentIDs.count ? .all : .mixed
    }
}

extension PodcastJob {
    func validateTranscript() throws {
        guard segmentationVersion == nil || segmentationVersion == "" || segmentationVersion == "canonical-v1" else { throw APIError.invalidResponse }
        if let units = transcriptUnits {
            guard units.flatMap(\.segmentIDs) == Array(segments.indices),
                  Set(units.filter { !$0.id.isEmpty }.map(\.id)).count == units.filter({ !$0.id.isEmpty }).count,
                  units.allSatisfy({ unit in
                      !unit.segmentIDs.isEmpty && (unit.kind == "canonical-v1" ? !(sourceVersion ?? "").isEmpty : (sourceVersion ?? "").isEmpty) && ["canonical-v1", "legacy-view-v1", "raw-recognition-v1"].contains(unit.kind) &&
                      (unit.kind == "raw-recognition-v1" ? unit.id.isEmpty && !annotationReady : !unit.id.isEmpty) &&
                      (unit.kind != "canonical-v1" || unit.segmentIDs.count == 1 && unit.id == segments[unit.segmentIDs[0]].canonicalID)
                  }) else { throw APIError.invalidResponse }
        }
        guard let version = sourceVersion, !version.isEmpty else {
            guard segments.allSatisfy({ ($0.canonicalID ?? "").isEmpty && ($0.provenance ?? []).isEmpty }) else { throw APIError.invalidResponse }
            return
        }
        guard segmentationVersion == "canonical-v1", version.range(of: "^cs1_[a-f0-9]{64}$", options: .regularExpression) != nil,
              let raw = rawSegments, !raw.isEmpty, !segments.isEmpty else { throw APIError.invalidResponse }
        var consumed = Array(repeating: 0, count: raw.count)
        var lastRaw = -1
        for (index, segment) in segments.enumerated() {
            guard segment.canonicalID == "\(version).u\(index)", segment.text.utf16.count <= 600,
                  segment.end > segment.start, segment.end - segment.start <= 24,
                  let spans = segment.provenance, let first = spans.first, let last = spans.last,
                  raw.indices.contains(first.rawIndex), raw.indices.contains(last.rawIndex),
                  segment.start == raw[first.rawIndex].start, segment.end == raw[last.rawIndex].end else { throw APIError.invalidResponse }
            var end = 0
            for span in spans {
                guard raw.indices.contains(span.rawIndex), span.rawIndex >= lastRaw,
                      span.fromUTF16 == consumed[span.rawIndex],
                      (raw[span.rawIndex].text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (segment.speaker == raw[span.rawIndex].speaker && segment.speakerID == raw[span.rawIndex].speakerID)), span.toUTF16 > span.fromUTF16,
                      span.unitFromUTF16 >= end,
                      let original = Self.exactUTF16(raw[span.rawIndex].text, span.fromUTF16, span.toUTF16),
                      let unit = Self.exactUTF16(segment.text, span.unitFromUTF16, span.unitToUTF16),
                      Array(original.utf16) == Array(unit.utf16),
                      let gap = Self.exactUTF16(segment.text, end, span.unitFromUTF16), gap.isEmpty || gap == " " else { throw APIError.invalidResponse }
                consumed[span.rawIndex] = span.toUTF16
                lastRaw = span.rawIndex
                end = span.unitToUTF16
            }
            guard end == segment.text.utf16.count else { throw APIError.invalidResponse }
        }
        guard zip(consumed, raw).allSatisfy({ $0 == $1.text.utf16.count }) else { throw APIError.invalidResponse }
    }
    public static func exactUTF16(_ text: String, _ from: Int, _ to: Int) -> String? {
        let units = Array(text.utf16)
        func boundary(_ i: Int) -> Bool { i >= 0 && i <= units.count && (i == units.count || !(0xDC00...0xDFFF).contains(units[i])) }
        guard from <= to, boundary(from), boundary(to) else { return nil }
        return String(decoding: units[from..<to], as: UTF16.self)
    }
}
