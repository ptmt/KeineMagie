import AVFoundation
import KeineMagieCore

/// The shipping recorder captures to a private temporary PCM WAV, then removes
/// that file after the immutable bytes enter the owner-scoped draft store.
@MainActor final class SpokenAVRecorder: NSObject, SpokenRecorder {
    static var diagnostic = "idle"
    private var recorder: AVAudioRecorder?
    private var file: URL?
    func permission() async -> Bool {
        let allowed = await AVAudioApplication.requestRecordPermission()
        Self.diagnostic = allowed ? "allowed" : "denied"
        return allowed
    }
    func start() throws {
        cancel()
        try SpokenRecordingStore.sweepAbandonedCaptures(in: .temporaryDirectory)
        let root = URL.temporaryDirectory.appendingPathComponent("KMSpokenCapture", isDirectory: true)
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let url = root.appendingPathComponent(UUID().uuidString + ".wav")
        file = url
        var stage = 0
        do {
            let session = AVAudioSession.sharedInstance()
            stage = 1
            try session.setCategory(.playAndRecord, mode: .default, options: [.defaultToSpeaker])
            stage = 2
            try session.setActive(true)
            stage = 3
            let next = try AVAudioRecorder(url: url, settings: [AVFormatIDKey: kAudioFormatLinearPCM, AVSampleRateKey: 16000, AVNumberOfChannelsKey: 1, AVLinearPCMBitDepthKey: 16, AVLinearPCMIsFloatKey: false, AVLinearPCMIsBigEndianKey: false])
            stage = 4
            guard next.prepareToRecord() else { throw APIError.invalidResponse }
            stage = 5
            try FileManager.default.setAttributes([.posixPermissions: 0o600, .protectionKey: FileProtectionType.completeUnlessOpen], ofItemAtPath: url.path)
            stage = 6
            guard next.record(forDuration: 30) else { throw APIError.invalidResponse }
            recorder = next
        } catch {
            Self.diagnostic = "start-" + String(stage) + "-" + String((error as NSError).code)
            #if targetEnvironment(simulator)
            if ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "spoken-local" { NSLog("spoken_capture stage=\(stage) code=\((error as NSError).code)") }
            #endif
            cancel(); throw error
        }
    }
    func stop() throws -> Data {
        guard let recorder, let file else { throw APIError.invalidResponse }
        recorder.stop()
        defer { cancel() }
        let attributes = try FileManager.default.attributesOfItem(atPath: file.path)
        guard let size = attributes[.size] as? NSNumber, size.intValue <= 2 << 20 else { throw APIError.invalidResponse }
        return try Data(contentsOf: file)
    }
    func cancel() {
        recorder?.stop(); recorder = nil
        if let file { try? FileManager.default.removeItem(at: file) }
        file = nil
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }
}
