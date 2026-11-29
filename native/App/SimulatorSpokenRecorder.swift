import Foundation
import KeineMagieCore
#if targetEnvironment(simulator)
import AVFoundation

/// Explicit generated-speech loopback. Actual AVAudioEngine offline rendering
/// captures a synthetic source; it does not claim a physical microphone exists.
@MainActor final class SimulatorSpokenRecorder: SpokenRecorder {
    private var input: Data?
    private var started: Date?
    func permission() async -> Bool {
        guard await AVAudioApplication.requestRecordPermission(),
              let raw = ProcessInfo.processInfo.environment["KM_SPOKEN_FIXTURE_URL"],
              let url = URL(string: raw + "/__fixture/speech.wav"), url.scheme == "http", url.host == "127.0.0.1" else { return false }
        do {
            let (data, response) = try await URLSession.shared.data(from: url)
            guard (response as? HTTPURLResponse)?.statusCode == 200, data.count <= 2 << 20 else { return false }
            input = data; return true
        } catch { return false }
    }
    func start() throws {
        guard input != nil else { throw APIError.invalidResponse }
        started = Date()
    }
    func stop() throws -> Data {
        guard let started, let input else { throw APIError.invalidResponse }
        let duration = min(30, max(0.1, Date().timeIntervalSince(started)))
        defer { cancel() }
        let root = URL.temporaryDirectory.appendingPathComponent("KMSpokenSynthetic", isDirectory: true)
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let source = root.appendingPathComponent(UUID().uuidString + ".wav")
        let output = root.appendingPathComponent(UUID().uuidString + ".wav")
        defer { try? FileManager.default.removeItem(at: source); try? FileManager.default.removeItem(at: output) }
        try input.write(to: source)
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: source.path)
        let engine = AVAudioEngine(), player = AVAudioPlayerNode()
        let file = try AVAudioFile(forReading: source)
        let format = AVAudioFormat(standardFormatWithSampleRate: 16000, channels: 1)!
        engine.attach(player); engine.connect(player, to: engine.mainMixerNode, format: file.processingFormat)
        try engine.enableManualRenderingMode(.offline, format: format, maximumFrameCount: 1024)
        player.scheduleFile(file, at: nil)
        try engine.start(); player.play()
        defer { player.stop(); engine.stop() }
        let settings: [String: Any] = [AVFormatIDKey: kAudioFormatLinearPCM, AVSampleRateKey: 16000, AVNumberOfChannelsKey: 1, AVLinearPCMBitDepthKey: 16, AVLinearPCMIsFloatKey: false, AVLinearPCMIsBigEndianKey: false]
        var recorded: AVAudioFile? = try AVAudioFile(forWriting: output, settings: settings, commonFormat: .pcmFormatFloat32, interleaved: false)
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: output.path)
        let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: 1024)!
        let total = min(AVAudioFramePosition(duration * 16000), AVAudioFramePosition(Double(file.length) / file.processingFormat.sampleRate * 16000))
        var frames: AVAudioFramePosition = 0
        while frames < total {
            let count = AVAudioFrameCount(min(1024, total - frames))
            let status = try engine.renderOffline(count, to: buffer)
            guard status == .success, buffer.frameLength > 0 else { throw APIError.invalidResponse }
            try recorded?.write(from: buffer); frames += AVAudioFramePosition(buffer.frameLength)
        }
        recorded = nil
        return try Data(contentsOf: output)
    }
    func cancel() { input = nil; started = nil }
}
#endif

@MainActor enum SpokenRecorderFactory {
    static func store() -> SpokenRecordingStore {
        #if targetEnvironment(simulator)
        if ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "spoken-local",
           ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_INPUT"] == "1",
           ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_STORAGE_FAILURE"] == "1" {
            // Actual ENOTDIR from the simulator filesystem; no mocked store.
            return SpokenRecordingStore(root: URL(fileURLWithPath: "/dev/null/km003-spoken"))
        }
        #endif
        return SpokenRecordingStore(root: URL.applicationSupportDirectory.appendingPathComponent("SpokenRecordings"))
    }

    static func make() -> any SpokenRecorder {
        #if targetEnvironment(simulator)
        if ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "spoken-local",
           ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_INPUT"] == "1" { return SimulatorSpokenRecorder() }
        #endif
        return SpokenAVRecorder()
    }
}
