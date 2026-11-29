import Foundation

@main struct EpisodeReaderStateTests {
    @MainActor static func main() {
        let sessions = EpisodeReaderSessions()
        let first = sessions.state(for: "episode-A", generation: 1)
        first.section = "vocabulary"; first.visited.insert("vocabulary")
        first.query = "literal Привет"; first.time = "12:30"; first.timeline = 750
        first.selected = 75; first.match = 2; first.returnSection = "summary"
        let restored = sessions.state(for: "episode-A", generation: 1)
        precondition(first === restored)
        precondition(restored.section == "vocabulary" && restored.query == "literal Привет")
        precondition(restored.time == "12:30" && restored.timeline == 750 && restored.selected == 75 && restored.match == 2)
        precondition(restored.returnSection == "summary" && restored.visited.contains("vocabulary"))
        precondition(sessions.state(for: "episode-B", generation: 1).query.isEmpty)
        let nextOwner = sessions.state(for: "episode-A", generation: 2)
        precondition(nextOwner !== first && nextOwner.query.isEmpty && nextOwner.section == "transcript")
        precondition(nextOwner.visited == ["transcript"])
        first.selected = 500
        precondition(first.visibleRange(segmentCount: 0).isEmpty)
        precondition(first.visibleRange(segmentCount: 10) == 0..<10)
        first.selected = -20
        precondition(first.visibleRange(segmentCount: 120) == 0..<100)
        first.selected = 75
        precondition(first.visibleRange(segmentCount: 120) == 45..<120)
        first.transcriptPosition = EpisodeListPosition(segment: 85, distanceFromTop: -17.5, contentOffset: 4200)
        let revision = first.navigationRevision
        first.selected = 75 // An explicit repeated citation is still navigation.
        precondition(first.navigationRevision != revision, "Queued restoration must lose its captured navigation revision")
        precondition(first.transcriptPosition == nil, "Repeated same-ID navigation must invalidate free-scroll restoration")
        print("PASS: same-episode state identity, separate episode, owner-generation purge, repeated navigation")
    }
}
