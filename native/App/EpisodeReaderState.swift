import Foundation
import Observation

/// Navigation memory only; never persisted or shared between authenticated generations.
@MainActor @Observable final class EpisodeReaderState {
    var section = "transcript"
    var visited: Set<String> = ["transcript"]
    enum Tool { case search, time }
    var tool: Tool?
    var query = ""
    var time = ""
    var timeline = 0.0
    var selected: Int? {
        didSet { transcriptPosition = nil; navigationRevision &+= 1 }
    }
    var navigationRevision = 0
    var match = -1
    var returnSection: String?
    // UIKit list position is independent of search/citation selection.
    @ObservationIgnored var transcriptPosition: EpisodeListPosition?
    func visibleRange(segmentCount: Int) -> Range<Int> {
        let count = max(0, segmentCount)
        let center = min(max(0, selected ?? 0), max(0, count - 1))
        return max(0, center - 30)..<min(count, max(100, center + 70))
    }
}

struct EpisodeListPosition: Equatable {
    let segment: Int?
    let distanceFromTop: Double
    let contentOffset: Double
}

/// Owned by the podcast library, not a destination that disappears on Back.
@MainActor final class EpisodeReaderSessions {
    private var generation: Int?
    private var states: [String: EpisodeReaderState] = [:]
    func state(for id: String, generation: Int) -> EpisodeReaderState {
        if self.generation != generation {
            states.removeAll()
            self.generation = generation
        }
        if let state = states[id] { return state }
        let state = EpisodeReaderState()
        states[id] = state
        return state
    }
}
