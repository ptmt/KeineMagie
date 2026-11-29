import Foundation
import CryptoKit
import Observation

public struct SpokenAnswerRecord: Codable, Sendable, Identifiable {
    public let id: String
    public let turnID: String
    public let originalTurnID: String
    public let state: String
    public let transcript: String
    public let preview: String
    public let revision: Int
    public let createdAt: String
    public let expiresAt: String
    public let error: String?
    enum CodingKeys: String, CodingKey {
        case id, state, transcript, preview, revision, error
        case turnID = "turn_id", originalTurnID = "original_turn_id", createdAt = "created_at", expiresAt = "expires_at"
    }
    public var mayUpload: Bool { state == "ready" }
    /// Applying is an explicit editing action. It cannot replace another draft.
    public func applying(to existing: String) throws -> String {
        guard state == "completed", existing.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { throw APIError.invalidResponse }
        return preview
    }
}
public struct SpokenAnswerConfiguration: Decodable, Sendable {
    public let configurationRequired: Bool
    public let model: String
    public let maxSeconds: Int
    public let maxBytes: Int
    enum CodingKeys: String, CodingKey { case model; case configurationRequired = "configuration_required", maxSeconds = "max_seconds", maxBytes = "max_bytes" }
}

// Separate private audio storage: no transcript edits can change these bytes.
// Scope includes origin, owner and exercise; there is no shared-account fallback.
public struct SpokenRecordingStore: Sendable {
    public let root: URL
    public init(root: URL) { self.root = root }
    private struct Envelope: Codable { let audio: Data?; let expiresAt: Date; var preview: SpokenPreviewDraft? = nil }
    private func path(origin: String, owner: String, exercise: String) -> URL {
        let digest = SHA256.hash(data: Data([origin, owner, exercise].joined(separator: "\u{0}").utf8))
        return root.appendingPathComponent(digest.map { String(format: "%02x", $0) }.joined() + ".json")
    }
    /// Remove crash-abandoned capture files on the next native access. Active
    /// captures last at most 30 seconds; the fixed 24-hour cutoff never renews.
    public static func sweepAbandonedCaptures(in temporaryRoot: URL, now: Date = Date()) throws {
        let files = FileManager.default
        for name in ["KMSpokenCapture", "KMSpokenSynthetic"] {
            let root = temporaryRoot.appendingPathComponent(name, isDirectory: true)
            guard files.fileExists(atPath: root.path) else { continue }
            for url in try files.contentsOfDirectory(at: root, includingPropertiesForKeys: [.contentModificationDateKey, .isRegularFileKey, .isSymbolicLinkKey]) where url.pathExtension == "wav" {
                let values = try url.resourceValues(forKeys: [.contentModificationDateKey, .isRegularFileKey, .isSymbolicLinkKey])
                if values.isRegularFile == true, values.isSymbolicLink != true, let date = values.contentModificationDate, date <= now.addingTimeInterval(-86400) { try files.removeItem(at: url) }
            }
        }
    }
    public func sweep(now: Date = Date()) throws {
        let files = FileManager.default
        guard files.fileExists(atPath: root.path) else { return }
        for url in try files.contentsOfDirectory(at: root, includingPropertiesForKeys: nil) where url.pathExtension == "json" {
            let size = try files.attributesOfItem(atPath: url.path)[.size] as? NSNumber
            guard let size, size.intValue <= 3 << 20 else { throw APIError.invalidResponse }
            let envelope = try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: url))
            if envelope.expiresAt <= now { try files.removeItem(at: url) }
        }
    }
    public func save(audio: Data, origin: String, owner: String, exercise: String, now: Date = Date(), expiresAt limit: Date? = nil) throws {
        guard !owner.isEmpty, !exercise.isEmpty, !audio.isEmpty, audio.count <= 2 << 20 else { throw APIError.invalidResponse }
        let files = FileManager.default
        try files.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        try sweep(now: now)
        let destination = path(origin: origin, owner: owner, exercise: exercise)
        let existing = try files.contentsOfDirectory(at: root, includingPropertiesForKeys: nil)
        guard existing.count < 50 || files.fileExists(atPath: destination.path) else { throw APIError.invalidResponse }
        let expiresAt: Date
        if files.fileExists(atPath: destination.path) {
            let prior = try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: destination))
            guard prior.audio == nil || prior.audio == audio else { throw APIError.invalidResponse }
            expiresAt = prior.expiresAt
        } else { expiresAt = now.addingTimeInterval(86400) }
        let old = files.fileExists(atPath: destination.path) ? try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: destination)) : nil
        let data = try JSONEncoder().encode(Envelope(audio: audio, expiresAt: min(expiresAt, limit ?? expiresAt), preview: old?.preview))
        #if os(iOS)
        try data.write(to: destination, options: [.atomic, .completeFileProtectionUnlessOpen])
        #else
        try data.write(to: destination, options: .atomic)
        #endif
        try files.setAttributes([.posixPermissions: 0o600], ofItemAtPath: destination.path)
    }
    public func load(origin: String, owner: String, exercise: String, now: Date = Date()) throws -> Data? {
        try sweep(now: now)
        let url = path(origin: origin, owner: owner, exercise: exercise)
        guard FileManager.default.fileExists(atPath: url.path) else { return nil }
        let size = try FileManager.default.attributesOfItem(atPath: url.path)[.size] as? NSNumber
        guard let size, size.intValue <= 3 << 20 else { throw APIError.invalidResponse }
        let envelope = try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: url))
        guard envelope.expiresAt > now else { try FileManager.default.removeItem(at: url); return nil }
        return envelope.audio
    }
    public func expiry(origin: String, owner: String, exercise: String, now: Date = Date()) throws -> Date? {
        try sweep(now: now)
        let url = path(origin: origin, owner: owner, exercise: exercise)
        guard FileManager.default.fileExists(atPath: url.path) else { return nil }
        return try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: url)).expiresAt
    }
    public func savePreview(_ preview: SpokenPreviewDraft, origin: String, owner: String, exercise: String, now: Date = Date()) throws {
        try sweep(now: now)
        guard !owner.isEmpty, !exercise.isEmpty, preview.expiresAt > now, preview.preview.unicodeScalars.count <= 2000 else { throw APIError.invalidResponse }
        let files = FileManager.default
        try files.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let url = path(origin: origin, owner: owner, exercise: exercise)
        let existing = files.fileExists(atPath: url.path) ? try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: url)) : nil
        let count = try files.contentsOfDirectory(atPath: root.path).count
        guard existing != nil || count < 50 else { throw APIError.invalidResponse }
        let deadline = min(existing?.expiresAt ?? preview.expiresAt, preview.expiresAt)
        let saved = SpokenPreviewDraft(transcript: preview.transcript, preview: preview.preview, revision: preview.revision, expiresAt: deadline, serverPreview: preview.serverPreview)
        let data = try JSONEncoder().encode(Envelope(audio: existing?.audio, expiresAt: deadline, preview: saved))
        #if os(iOS)
        try data.write(to: url, options: [.atomic, .completeFileProtectionUnlessOpen])
        #else
        try data.write(to: url, options: .atomic)
        #endif
        try files.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
    }
    public func loadPreview(origin: String, owner: String, exercise: String, now: Date = Date()) throws -> SpokenPreviewDraft? {
        try sweep(now: now)
        let url = path(origin: origin, owner: owner, exercise: exercise)
        guard FileManager.default.fileExists(atPath: url.path) else { return nil }
        return try JSONDecoder().decode(Envelope.self, from: Data(contentsOf: url)).preview
    }
    public func remove(origin: String, owner: String, exercise: String) throws {
        let url = path(origin: origin, owner: owner, exercise: exercise)
        if FileManager.default.fileExists(atPath: url.path) { try FileManager.default.removeItem(at: url) }
    }
}

@MainActor public protocol SpokenRecorder: AnyObject {
    func permission() async -> Bool
    func start() throws
    func stop() throws -> Data
    func cancel()
}

@MainActor @Observable public final class SpokenCaptureCoordinator {
    public enum Phase: String, Sendable { case idle, permission, recording, preview }
    public private(set) var phase: Phase = .idle
    public private(set) var audio: Data?
    public private(set) var error: String?
    public private(set) var expiresAt: Date?
    public private(set) var expired = false
    @ObservationIgnored private var expiryTask: Task<Void, Never>?
    @ObservationIgnored private let recorder: any SpokenRecorder
    @ObservationIgnored private let store: SpokenRecordingStore
    @ObservationIgnored private var generation = 0
    @ObservationIgnored private var origin = ""
    @ObservationIgnored private var owner = ""
    @ObservationIgnored private var exercise = ""
    @ObservationIgnored private var deadline: Task<Void, Never>?
    public init(recorder: any SpokenRecorder, store: SpokenRecordingStore) { self.recorder = recorder; self.store = store }
    public func identity(origin: String, owner: String, exercise: String) {
        guard self.origin != origin || self.owner != owner || self.exercise != exercise else { return }
        close()
        self.origin = origin; self.owner = owner; self.exercise = exercise
        do {
            audio = try store.load(origin: origin, owner: owner, exercise: exercise)
            phase = audio == nil ? .idle : .preview
            if let expiry = try store.expiry(origin: origin, owner: owner, exercise: exercise) { constrainExpiry(expiry) }
        } catch { self.error = "storage" }
    }
    public func record() async {
        guard enforceExpiry(), phase == .idle, !owner.isEmpty, !exercise.isEmpty else { return }
        generation += 1
        let version = generation
        if let expiresAt { constrainExpiry(expiresAt) }
        phase = .permission; error = nil
        let allowed = await recorder.permission()
        guard version == generation, !Task.isCancelled else { return }
        guard allowed else { phase = .idle; error = "permission_denied"; return }
        do {
            try recorder.start()
            phase = .recording
            deadline = Task { [weak self] in
                try? await Task.sleep(for: .seconds(30))
                guard !Task.isCancelled, let self, self.generation == version, self.phase == .recording else { return }
                do { try self.stop() } catch { if self.audio == nil { self.error = "recording_failed"; self.close() } }
            }
        } catch { recorder.cancel(); phase = .idle; self.error = "recording_failed" }
    }
    public func stop() throws {
        guard enforceExpiry() else { return }
        if phase == .recording {
            deadline?.cancel(); deadline = nil
            let bytes = try recorder.stop()
            guard !bytes.isEmpty, bytes.count <= 2 << 20 else { recorder.cancel(); phase = .idle; error = "too_large"; throw APIError.invalidResponse }
            // The recorder has consumed its file. Own the bounded bytes before
            // persistence, including failure and automatic-duration Stop.
            audio = bytes; phase = .preview
            constrainExpiry(Date().addingTimeInterval(86400))
        } else if phase != .preview || error != "storage" { return }
        guard let audio, enforceExpiry() else { return }
        do {
            try store.save(audio: audio, origin: origin, owner: owner, exercise: exercise, expiresAt: expiresAt)
            error = nil
        } catch { self.error = "storage"; throw error }
    }
    /// The earliest local/server deadline owns all active private content.
    public func constrainExpiry(_ date: Date) {
        expiresAt = min(expiresAt ?? date, date)
        expiryTask?.cancel()
        guard enforceExpiry(), let expiresAt else { return }
        let version = generation
        expiryTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(max(0, expiresAt.timeIntervalSinceNow)))
            guard !Task.isCancelled, let self, self.generation == version else { return }
            _ = self.enforceExpiry()
        }
    }
    @discardableResult public func enforceExpiry(now: Date = Date()) -> Bool {
        guard !expired else { return false }
        guard let expiresAt, expiresAt <= now else { return true }
        close(); expired = true
        try? store.remove(origin: origin, owner: owner, exercise: exercise)
        return false
    }
    public func cancel() throws {
        close()
        try store.remove(origin: origin, owner: owner, exercise: exercise)
    }
    /// Navigation/owner replacement discards active recording, while an explicitly
    /// stopped private draft remains scoped for restore until expiry or Cancel.
    public func close() {
        generation += 1; deadline?.cancel(); deadline = nil
        expiryTask?.cancel(); expiryTask = nil; expiresAt = nil; expired = false
        recorder.cancel(); audio = nil; phase = .idle
    }
}

public struct SpokenAnswerServiceError: Error, Sendable {
    public let status: Int
    public let code: String
}

public struct SpokenPreviewDraft: Codable, Sendable {
    public let transcript: String
    public let preview: String
    public let revision: Int
    public let expiresAt: Date
    public let serverPreview: String?
    public var hasUnsavedEdits: Bool { serverPreview == nil || preview != serverPreview }
    public init(transcript: String, preview: String, revision: Int, expiresAt: Date = Date().addingTimeInterval(86400), serverPreview: String? = nil) { self.transcript = transcript; self.preview = preview; self.revision = revision; self.expiresAt = expiresAt; self.serverPreview = serverPreview }
    public func acknowledging(preview: String, revision: Int) -> SpokenPreviewDraft { SpokenPreviewDraft(transcript: transcript, preview: self.preview, revision: revision, expiresAt: expiresAt, serverPreview: preview) }
}
