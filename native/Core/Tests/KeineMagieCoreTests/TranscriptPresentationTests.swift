import Foundation
import Testing
@testable import KeineMagieCore

@Suite struct TranscriptPresentationTests {
    private func segments(_ texts: [String]) throws -> [PodcastSegment] {
        try JSONDecoder().decode([PodcastSegment].self, from: JSONSerialization.data(withJSONObject: texts.enumerated().map { i, text in
            ["start": Double(30 + i * 3), "end": Double(33 + i * 3), "text": text, "translation": "Перевод \(i)"] as [String: Any]
        }))
    }
    @Test func sentenceBoundariesAndAbbreviations() throws {
        for (texts, expected) in [
            (["Wir sprechen heute,", "weil Sprache verbindet.", "Dann gehen wir hinaus", "und sehen die Stadt."], [[0,1],[2,3]]),
            (["Das sagt Dr.", "Müller z. B.", "heute,", "„Wir kommen!“", "Danach."], [[0,1,2,3],[4]]),
            (["Es kostet 3,", "z.B.", "mehr usw.", "als gestern."], [[0,1,2,3]])
        ] {
            #expect(TranscriptPresentation.groups(try segments(texts)).map(\.indices) == expected)
        }
    }
    @Test func boundsClippingAndImmutableUnicode() throws {
        let values = try segments([" 😀 Grüße e\u{301},  ", "«до свидания.»"])
        let encoder = JSONEncoder(); encoder.outputFormatting = .sortedKeys
        let before = try encoder.encode(values)
        #expect(TranscriptPresentation.groups(values).map(\.indices) == [[0,1]])
        #expect(try encoder.encode(values) == before)
        #expect(LearningCitation(segmentID: 0, quote: "e\u{301}").valid(in: values))
        #expect(EpisodeNavigation.matches("свидания", segments: values) == [1])
        let many = try segments(Array(repeating: "Ein Gedanke", count: 2113))
        let groups = TranscriptPresentation.groups(many)
        #expect(groups.flatMap(\.indices) == Array(many.indices))
        #expect(groups.allSatisfy { $0.indices.count <= 6 })
        let clipped = TranscriptPresentation.visible(groups, in: 1997..<2010)
        #expect(clipped.flatMap(\.indices) == Array(1997..<2010))
        #expect(clipped.first?.id == 1992)
        #expect(TranscriptPresentation.anchor(for: 1997, in: clipped) == 1992)
        #expect(TranscriptPresentation.groups(try segments([String(repeating: "a", count: 700), "weiter", "Ende."])).map(\.indices) == [[0],[1,2]])
    }
    @Test func timingCompletenessAndMetadataAreFences() throws {
        for patch: [String: Any] in [["start":50,"end":53], ["start": -1,"end":3], ["start":1,"end":4], ["speaker":"B"], ["speaker_id":"b"], ["source_language":"ru"], ["target_language":"en"], ["language":"ru"], ["text":""], ["translation":""]] {
            var rows = (0..<3).map { i in ["start":30+i*3,"end":33+i*3,"text":"weiter","translation":"дальше","speaker":"A","speaker_id":"a","source_language":"de","target_language":"ru","language":"de"] as [String: Any] }
            rows[1].merge(patch) { _, new in new }
            let values = try JSONDecoder().decode([PodcastSegment].self, from: JSONSerialization.data(withJSONObject: rows))
            #expect(!TranscriptPresentation.groups(values).contains { $0.indices.contains(0) && $0.indices.contains(1) })
        }
    }
    @Test func timingAndUTF16LimitsAreInclusive() throws {
        func grouped(_ rows: [[String: Any]]) throws -> [[Int]] {
            let values = try JSONDecoder().decode([PodcastSegment].self, from: JSONSerialization.data(withJSONObject: rows))
            return TranscriptPresentation.groups(values).map(\.indices)
        }
        func row(_ start: Double, _ end: Double, _ text: String = "weiter") -> [String: Any] {
            ["start":start, "end":end, "text":text, "translation":"t"]
        }
        #expect(try grouped([row(0, 10), row(11.5, 24)]) == [[0,1]])
        #expect(try grouped([row(0, 10), row(11.501, 24)]) == [[0],[1]])
        #expect(try grouped([row(0, 10), row(9.75, 24)]) == [[0,1]])
        #expect(try grouped([row(0, 10), row(9.749, 24)]) == [[0],[1]])
        #expect(try grouped([row(0, 10), row(10, 24.001)]) == [[0],[1]])
        // 338 emoji are 676 UTF16 units, plus two translations and a separator.
        #expect(try grouped([row(0, 1, String(repeating: "😀", count: 338)), row(1, 2, "")]) == [[0],[1]])
        #expect(try grouped([row(0, 1, String(repeating: "😀", count: 337)), row(1, 2, "ab")]) == [[0,1]])
        #expect(try grouped([row(0, 1, String(repeating: "😀", count: 338)), row(1, 2, "ab")]) == [[0],[1]])
        let invalid = PodcastSegment(start: .nan, end: 1, text: "a", translation: "b", speaker: nil, speakerID: nil, sourceLanguage: nil, targetLanguage: nil, language: nil)
        #expect(TranscriptPresentation.groups([invalid, invalid]).map(\.indices) == [[0],[1]])
    }
    @Test func sizeDurationAndLayoutBoundaries() throws {
        let long = try segments(Array(repeating: String(repeating: "x", count: 220), count: 30))
        #expect(TranscriptPresentation.groups(long).allSatisfy { $0.indices.count <= 2 })
        #expect(!TranscriptPresentation.parallel(width: 699, accessibility: false))
        #expect(TranscriptPresentation.parallel(width: 700, accessibility: false))
        #expect(!TranscriptPresentation.parallel(width: 1200, accessibility: true))
    }
}
