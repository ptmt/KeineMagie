import Foundation
import Observation

/// Navigation memory only; never persisted or shared between authenticated generations.
@MainActor @Observable final class EpisodeReaderState {
    var section = "transcript"
    var visited: Set<String> = ["transcript"]
    var query = ""
    var time = ""
    var timeline = 0.0
    var selected: Int?
    var match = -1
    var returnSection: String?
    func visibleRange(segmentCount: Int) -> Range<Int> {
        let count = max(0, segmentCount)
        let center = min(max(0, selected ?? 0), max(0, count - 1))
        return max(0, center - 30)..<min(count, max(100, center + 70))
    }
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
