import Foundation

public enum TranscriptSelection {
    /// NSString's canonical-equivalence search returns ranges in the original UTF-16.
    public static func matches(_ query: String, in source: String) -> [NSRange] {
        guard !query.isEmpty else { return [] }
        let text = source as NSString
        var result: [NSRange] = []
        var cursor = 0
        while cursor < text.length {
            let range = text.range(of: query, options: [.caseInsensitive], range: NSRange(location: cursor, length: text.length - cursor))
            guard range.location != NSNotFound, range.length > 0 else { break }
            result.append(range)
            // Resume one original Unicode scalar after the start, preserving
            // overlaps even inside joined emoji without splitting a surrogate pair.
            let first = text.character(at: range.location)
            cursor = range.location + ((0xD800...0xDBFF).contains(first) ? 2 : 1)
        }
        return result
    }
}
extension PodcastAPI {
    public func vocabularySaveRequest(job: PodcastJob, unit: TranscriptUnit, segment: Int, term: String, range: NSRange?, translated: Bool) throws -> URLRequest {
        guard job.annotationReady, !translated, job.segments.indices.contains(segment),
              job.readingUnits.contains(where: { $0.id == unit.id && $0.segmentIDs == unit.segmentIDs }),
              unit.segmentIDs.contains(segment), !term.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              range != nil || unit.segmentIDs.count == 1 else { throw APIError.invalidResponse }
        let text = job.segments[segment].text
        var payload: [String: Any] = ["job_id": job.id, "segment_id": segment, "quote": text, "term": term, "kind": "word", "source_version": job.sourceVersion ?? ""]
        if let range {
            guard range.location >= 0, range.length > 0, range.location <= text.utf16.count, range.length <= text.utf16.count - range.location,
                  let selected = PodcastJob.exactUTF16(text, range.location, NSMaxRange(range)),
                  Array(selected.utf16) == Array(term.utf16) else { throw APIError.invalidResponse }
            payload["source_text"] = text
            payload["from_utf16"] = range.location
            payload["to_utf16"] = NSMaxRange(range)
        }
        var request = try passageRequest(id: job.id, owner: "vocabulary")
        request.url = vocabularyURL()
        request.setValue(nil, forHTTPHeaderField: "X-Passage-Owner")
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: payload)
        return request
    }
}
