import Foundation
import CryptoKit

private final class CacheFence: @unchecked Sendable {
    let lock = NSLock()
    var current: [String: UUID] = [:]
}
/// The lock covers the actual atomic write as well as invalidation: no check-then-write window.
public final class ContentCacheSession: @unchecked Sendable {
    fileprivate let id = UUID()
    fileprivate let server: String
    fileprivate let owner: String
    fileprivate var scope: String { server + "\u{0}" + owner }
    fileprivate let fence: CacheFence
    fileprivate var active = true
    fileprivate init(server: String, owner: String, fence: CacheFence) { self.server = server; self.owner = owner; self.fence = fence }
    public func invalidate() { fence.lock.withLock { active = false } }
}

/// Non-secret personal content only. Credentials never enter this store.
public actor ContentCache {
    private nonisolated let root: URL
    private nonisolated let fence = CacheFence()
    private var revisions: [String: (UUID, Int)] = [:]
    public init(root: URL = URL.applicationSupportDirectory.appendingPathComponent("ContentCache", isDirectory: true)) { self.root = root }
    public nonisolated func openSession(server: String, owner: String) -> ContentCacheSession {
        try? purgeExpiredCoachPhotos()
        let session = ContentCacheSession(server: server, owner: owner, fence: fence)
        fence.lock.withLock { fence.current[session.scope] = session.id }
        return session
    }
    public func save(_ data: Data, dataset: String, session: ContentCacheSession, revision: Int) throws {
        try fence.lock.withLock {
            guard session.active, fence.current[session.scope] == session.id else { return }
            let key = session.scope + "\u{0}" + dataset
            if let previous = revisions[key], previous.0 == session.id, previous.1 >= revision { return }
            try save(data, dataset: dataset, server: session.server, owner: session.owner)
            revisions[key] = (session.id, revision)
        }
    }
    /// Explicit logout/account boundary cleanup. A later session cannot be erased by a queued cleanup.
    public func remove(session: ContentCacheSession) throws {
        try fence.lock.withLock {
            guard fence.current[session.scope] == session.id else { return }
            for dataset in ["history", "podcasts", "learning", "coach", "coach-answer-drafts", "coach-photo-draft", "coach-spoken-previews", "dictation", "translation-discussions"] {
                let url = path(dataset: dataset, server: session.server, owner: session.owner)
                if FileManager.default.fileExists(atPath: url.path) { try FileManager.default.removeItem(at: url) }
                revisions[session.scope + "\u{0}" + dataset] = nil
            }
        }
    }
    /// Expired private photo drafts are reclaimed across abandoned owners on access.
    public nonisolated func purgeExpiredCoachPhotos(now: Date = Date()) throws {
        try fence.lock.withLock {
            guard FileManager.default.fileExists(atPath: root.path) else { return }
            for url in try FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: [.fileSizeKey]) where url.pathExtension == "json" {
                let size = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
                // Frozen requests include a second base64 copy; JSON slash escaping
                // can bring a bounded 512 KiB image record close to 3 MiB.
                guard size <= 4 * 1024 * 1024, let data = try? Data(contentsOf: url),
                      let map = try? JSONSerialization.jsonObject(with: data) as? [String: Any], map["kind"] as? String == "coach-camera-draft-v1" else { continue }
                let deadline = (map["expiresAt"] as? NSNumber)?.doubleValue ?? 0
                if !deadline.isFinite || deadline <= now.timeIntervalSince1970 { try FileManager.default.removeItem(at: url) }
            }
        }
    }
    private nonisolated func path(dataset: String, server: String, owner: String) -> URL {
        let key = Data((server + "\u{0}" + owner + "\u{0}" + dataset).utf8)
        let digest = SHA256.hash(data: key).map { String(format: "%02x", $0) }.joined()
        return root.appendingPathComponent(digest + ".json")
    }
    /// Remove the unpublished legacy preview format, which had no expiry. The
    /// exact shape is required so unrelated owner caches remain untouched.
    public nonisolated func purgeLegacySpokenPreviews() throws {
        try fence.lock.withLock {
            guard FileManager.default.fileExists(atPath: root.path) else { return }
            for url in try FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: nil) where url.pathExtension == "json" {
                guard let data = try? Data(contentsOf: url),
                      let map = try? JSONSerialization.jsonObject(with: data) as? [String: Any], !map.isEmpty else { continue }
                let legacy = map.values.allSatisfy { value in
                    guard let item = value as? [String: Any] else { return false }
                    return Set(item.keys) == Set(["transcript", "preview", "revision"]) && item["transcript"] is String && item["preview"] is String && item["revision"] is NSNumber
                }
                if legacy { try FileManager.default.removeItem(at: url) }
            }
        }
    }
    /// Synchronous small journal writes close the debounce/termination loss window.
    /// Caller is the session-owned MainActor store; the same lease lock fences logout.
    public nonisolated func saveImmediately(_ data: Data, dataset: String, session: ContentCacheSession) throws {
        try fence.lock.withLock {
            guard session.active, fence.current[session.scope] == session.id else { throw CancellationError() }
            try save(data, dataset: dataset, server: session.server, owner: session.owner)
        }
    }
    public nonisolated func loadImmediately(dataset: String, server: String, owner: String) throws -> Data? {
        try fence.lock.withLock {
            let url = path(dataset: dataset, server: server, owner: owner)
            guard FileManager.default.fileExists(atPath: url.path) else { return nil }
            return try Data(contentsOf: url)
        }
    }
    public func load(dataset: String, server: String, owner: String) throws -> Data? {
        let url = path(dataset: dataset, server: server, owner: owner)
        guard FileManager.default.fileExists(atPath: url.path) else { return nil }
        return try Data(contentsOf: url)
    }
    public nonisolated func save(_ data: Data, dataset: String, server: String, owner: String) throws {
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        var directory = root
        var values = URLResourceValues(); values.isExcludedFromBackup = true
        try directory.setResourceValues(values)
        let url = path(dataset: dataset, server: server, owner: owner)
        #if os(iOS)
        try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        #else
        try data.write(to: url, options: .atomic)
        #endif
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
    }
}
