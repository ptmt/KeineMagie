import Foundation
import Testing
import KeineMagieCore
@testable import Lifecycle

@MainActor final class PassageGate {
    var stars = Set<Int>()
    var revision = 0
    var calls: [URLRequest] = []
    var holdWrite = false
    var holdRead = false
    var releases: [CheckedContinuation<Void, Never>] = []
    var unauthorized = false
    var offline = false
    var owner = "passage-owner"
    var proof: SavedNativeIdentity?
    var failWrite = false
    var useUnits = false
    var failReadback = false
    var loseACK = false
    var wire: String {
        let ids = stars.sorted()
        let groups = ids.map { "{\"id\":\"pg_\($0)\",\"job_id\":\"\(job.id)\",\"segment_ids\":[\($0)],\"start\":0,\"end\":10}" }.joined(separator: ",")
        return "{\"version\":1,\"revision\":\(revision),\"job_id\":\"\(job.id)\",\"favorite_segment_ids\":\(ids),\"groups\":[\(groups)]}"
    }
    var job: PodcastJob {
        var object = try! JSONSerialization.jsonObject(with: Data(LearningGate.job.utf8)) as! [String: Any]
        if useUnits { object["transcript_units"] = [["id":"lv1_atomic", "kind":"legacy-view-v1", "segment_ids":[0]]] }
        return try! JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: object))
    }
    func send(_ r: URLRequest) async throws -> AuthResponse {
        calls.append(r)
        if offline { throw URLError(.notConnectedToInternet) }
        if r.url!.path == "/v1/auth/session" { return AuthResponse(data: Data("{\"user\":{\"id\":\"\(owner)\"},\"expires_at\":\"2099-12-01T00:00:00Z\"}".utf8), status: 200) }
        if failReadback && r.httpMethod == "GET" && revision > 0 { return AuthResponse(data: Data(), status: 503) }
        let old = wire
        if (holdWrite && ["PUT", "POST"].contains(r.httpMethod ?? "")) || (holdRead && r.httpMethod == "GET") { await withCheckedContinuation { releases.append($0) } }
        if unauthorized { return AuthResponse(data: Data(), status: 401) }
        if r.httpMethod == "POST", r.url!.path == "/v1/learning/vocabulary" {
            let body = try JSONSerialization.jsonObject(with: r.httpBody!) as! [String: Any]
            let saved: [String: Any] = ["id":"saved-word", "term":body["term"]!, "translation":"", "favorite":false, "status":"saved", "segment_id":body["segment_id"]!, "quote":body["quote"]!]
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: saved), status: 201)
        }
        if r.httpMethod == "PUT" {
            if failWrite { return AuthResponse(data: Data(), status: 503) }
            let body = try JSONSerialization.jsonObject(with: r.httpBody!) as! [String:Bool]
            let id = useUnits ? 0 : Int(r.url!.lastPathComponent)!
            if body["favorite"] == true { stars.insert(id) } else { stars.remove(id) }; revision += 1
            if loseACK { throw URLError(.networkConnectionLost) }
            let receipt = useUnits ? "{\"job_id\":\"\(job.id)\",\"unit_id\":\"lv1_atomic\",\"favorite\":\(body["favorite"]!),\"passage_groups\":\(wire)}" : "{\"passage_groups\":\(wire)}"
            return AuthResponse(data: Data(receipt.utf8), status: 200)
        }
        return AuthResponse(data: Data(old.utf8), status: 200)
    }
    func model(_ root: URL) async throws -> AppModel {
        let transport: AuthClient.Transport = { try await self.send($0) }
        let session = SessionController(serverURL: "https://passage.invalid", readToken: { "synthetic" }, saveToken: { _ in }, readIdentity: { self.proof }, saveIdentity: { self.proof = $0 }, transport: transport)
        await session.restore()
        let endpoint = try ServerEndpoint("https://passage.invalid")
        return AppModel(session: session, client: APIClient(endpoint: endpoint, token: "synthetic", transport: transport), podcastClient: PodcastAPI(endpoint: endpoint, token: "synthetic", transport: transport), cache: ContentCache(root: root))
    }
    func release() { releases.forEach { $0.resume() }; releases = [] }
}
@Test @MainActor func summaryLate401RevokesSameOwnerAfterReadinessLoss() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    gate.holdWrite = true
    let create = Task { await model.createEpisodeSummary(gate.job) }
    while gate.releases.isEmpty { await Task.yield() }
    model.session.recordNetworkFailure(URLError(.notConnectedToInternet))
    gate.unauthorized = true
    gate.release(); await create.value
    #expect(gate.calls.filter { $0.httpMethod == "POST" }.count == 1)
    #expect(model.episodeLearning.isEmpty)
    #expect(gate.proof == nil)
    #expect(model.session.phase != .signedIn)
}

@Test @MainActor func cancelledPassageWriteNeverReachesTransport() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    let task = Task { await model.setPassage(gate.job, index: 0, favorite: true) }
    task.cancel() // MainActor has not yielded; cancellation precedes entry.
    await task.value
    #expect(gate.calls.filter { $0.httpMethod == "PUT" }.isEmpty)
    #expect(gate.stars.isEmpty)
    #expect(model.passageWrites.isEmpty)
}
@Test @MainActor func supersededPassageReadStillRevokesSameOwnerOn401() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    gate.holdRead = true
    let read = Task { await model.loadPassageGroups(gate.job) }
    while gate.releases.isEmpty { await Task.yield() }
    await model.setPassage(gate.job, index: 0, favorite: true)
    gate.unauthorized = true
    gate.release(); await read.value
    #expect(model.episodeLearning.isEmpty)
    #expect(gate.proof == nil)
    #expect(!model.session.canWrite)
}
@Test @MainActor func passageMutationPersistsOfflineAndIsOwnerScoped() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    await model.setPassage(gate.job, index: 0, favorite: true)
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [0])
    #expect(gate.calls.filter { $0.httpMethod == "PUT" }.count == 1)
    #expect(gate.calls.last?.value(forHTTPHeaderField: "X-Passage-Owner") == gate.owner)
    gate.offline = true
    let offline = try await gate.model(root)
    await offline.loadPassageGroups(gate.job)
    #expect(offline.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [0])
    let count = gate.calls.count
    await offline.setPassage(gate.job, index: 0, favorite: false)
    #expect(gate.calls.count == count)
    gate.offline = false; gate.owner = "other-owner"
    let other = try await gate.model(root)
    gate.holdRead = true
    let task = Task { await other.loadPassageGroups(gate.job) }
    while gate.releases.isEmpty { await Task.yield() }
    #expect(other.episodeLearning[gate.job.id]?.passageGroups == nil)
    other.resetSessionContent(); gate.release(); await task.value
    #expect(other.episodeLearning.isEmpty)
}
@Test @MainActor func passageWriteCoalescesAndOlderReadCannotUndoIt() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    gate.holdRead = true
    let read = Task { await model.loadPassageGroups(gate.job) }
    while gate.releases.isEmpty { await Task.yield() }
    gate.holdRead = false; gate.holdWrite = true
    let save = Task { await model.setPassage(gate.job, index: 0, favorite: true) }
    while gate.releases.count < 2 { await Task.yield() }
    await model.setPassage(gate.job, index: 0, favorite: true)
    #expect(gate.calls.filter { $0.httpMethod == "PUT" }.count == 1)
    gate.releases.removeLast().resume(); await save.value
    gate.release(); await read.value
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [0])
    gate.holdWrite = false; gate.unauthorized = true
    await model.setPassage(gate.job, index: 0, favorite: false)
    #expect(model.episodeLearning.isEmpty)
    #expect(gate.proof == nil)
}
@Test @MainActor func passageFailureKeepsConfirmedStateAndResetRejectsLateWrite() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    gate.failWrite = true
    await model.setPassage(gate.job, index: 0, favorite: true)
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs.isEmpty == true)
    #expect(model.passageErrors[gate.job.id] != nil)
    gate.failWrite = false; gate.holdWrite = true
    let write = Task { await model.setPassage(gate.job, index: 0, favorite: true) }
    while gate.releases.isEmpty { await Task.yield() }
    model.resetSessionContent(); gate.release(); await write.value
    #expect(model.episodeLearning.isEmpty)
}

@Test @MainActor func canonicalSourceReplacementFencesLatePassageReceipt() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    model.podcasts.jobs = [gate.job]
    await model.loadPassageGroups(gate.job)
    gate.holdWrite = true
    let write = Task { await model.setPassage(gate.job, index: 0, favorite: true) }
    while gate.releases.isEmpty { await Task.yield() }
    var object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(gate.job)) as! [String: Any]
    var segments = object["segments"] as! [[String: Any]]
    segments[0]["text"] = "replacement source"
    object["segments"] = segments
    model.podcasts.jobs = [try JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: object))]
    gate.release(); await write.value
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [])
}

@Test @MainActor func atomicAcknowledgementSurvivesFailedReadbackAndLostACKReload() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); gate.useUnits = true
    let model = try await gate.model(root)
    await model.loadPassageGroups(gate.job)
    gate.failReadback = true
    await model.setPassage(gate.job, index: 0, favorite: true)
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [0])
    #expect(model.passageErrors[gate.job.id] == "episode.passage.refresh.error")
    gate.failReadback = false; gate.loseACK = true
    await model.setPassage(gate.job, index: 0, favorite: false)
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [0])
    await model.session.restore() // Reload validates readiness after a real network failure.
    await model.loadPassageGroups(gate.job)
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [])
    #expect(gate.calls.filter { $0.httpMethod == "PUT" }.count == 2)
}

@Test @MainActor func deletionWhilePassagePendingCannotPublishReceipt() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    model.podcasts.jobs = [gate.job]
    await model.loadPassageGroups(gate.job)
    gate.holdWrite = true
    let pending = Task { await model.setPassage(gate.job, index: 0, favorite: true) }
    while gate.releases.isEmpty { await Task.yield() }
    model.podcasts.jobs = []
    gate.release(); await pending.value
    #expect(model.episodeLearning[gate.job.id]?.passageGroups?.starredIDs == [])
}

@Test @MainActor func vocabularyPendingDeletionOrResetRejectsLateReceipt() async throws {
    for reset in [false, true] {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let gate = PassageGate(); let model = try await gate.model(root)
        let job = gate.job
        model.podcasts.jobs = [job]
        gate.holdWrite = true
        let pending = Task { await model.saveEpisodeVocabulary(job, unit: job.readingUnits[0], segment: 0, term: "Hallo", range: NSRange(location: 0, length: 5), translated: false) }
        while gate.releases.isEmpty { await Task.yield() }
        if reset { model.resetSessionContent() } else { model.podcasts.jobs = [] }
        gate.release()
        #expect(await pending.value == false)
        #expect(model.episodeLearning[job.id]?.vocabulary == nil)
    }
}

@Test @MainActor func vocabularyDraftRejectsReplacementDeletionResetAndOwnerChangeBeforeHTTP() async throws {
    for change in ["source", "unicode", "version", "delete", "reset", "owner"] {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let gate = PassageGate(); let model = try await gate.model(root)
        var object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(gate.job)) as! [String: Any]
        if change == "unicode" {
            var segments = object["segments"] as! [[String: Any]]
            segments[0]["text"] = "Hallo 😀 e\u{301}"
            object["segments"] = segments
        }
        if change == "version" {
            let version = "cs1_" + String(repeating: "a", count: 64)
            var segments = object["segments"] as! [[String: Any]]
            object["raw_segments"] = segments
            segments[0]["canonical_id"] = version + ".u0"
            segments[0]["provenance"] = [["raw_index":0, "from_utf16":0, "to_utf16":5, "unit_from_utf16":0, "unit_to_utf16":5]]
            object["segments"] = segments
            object["source_version"] = version
            object["segmentation_version"] = "canonical-v1"
            object["transcript_units"] = [["id":version + ".u0", "kind":"canonical-v1", "segment_ids":[0]]]
        }
        let original = try JSONDecoder().decode(PodcastJob.self, from: JSONSerialization.data(withJSONObject: object))
        model.podcasts.jobs = [original]
        let draft = model.captureEpisodeVocabulary(original, unit: original.readingUnits[0], segment: 0, term: "Hallo", range: NSRange(location: 0, length: 5))
        if change == "source" {
            // Old server: same ID, index, range and selected term; only the full source changed.
            let replaced = LearningGate.job.replacingOccurrences(of: "\"text\":\"Hallo\"", with: "\"text\":\"Hallo replaced\"")
            model.podcasts.jobs = [try JSONDecoder().decode(PodcastJob.self, from: Data(replaced.utf8))]
        } else if change == "unicode" || change == "version" {
            let originalWire = String(decoding: try JSONEncoder().encode(original), as: UTF8.self)
            let replaced = change == "unicode" ? originalWire.replacingOccurrences(of: "e\u{301}", with: "é") : originalWire.replacingOccurrences(of: "cs1_" + String(repeating: "a", count: 64), with: "cs1_" + String(repeating: "b", count: 64))
            model.podcasts.jobs = [try JSONDecoder().decode(PodcastJob.self, from: Data(replaced.utf8))]
        } else if change == "delete" {
            model.podcasts.jobs = []
        } else if change == "reset" {
            let generation = model.session.generation
            model.resetSessionContent()
            model.podcasts.jobs = [original]
            #expect(model.session.generation == generation)
        } else {
            gate.owner = "replacement-owner"
            await model.session.restore()
            model.resetSessionContent()
            model.podcasts.jobs = [original]
        }
        #expect(await model.saveEpisodeVocabulary(draft, term: "Hallo") == false)
        #expect(gate.calls.filter { $0.httpMethod == "POST" }.isEmpty)
        #expect(model.episodeLearning[original.id]?.vocabulary == nil)
    }
}

@Test @MainActor func vocabularyDraftPreservesDetachedReaderAndExactCapturedPayload() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = PassageGate(); let model = try await gate.model(root)
    let job = gate.job // Intentionally absent from the library, as with a detached reader.
    let draft = model.captureEpisodeVocabulary(job, unit: job.readingUnits[0], segment: 0, term: "Hallo", range: NSRange(location: 0, length: 5))
    #expect(await model.saveEpisodeVocabulary(draft, term: "Hallo"))
    let request = try #require(gate.calls.first { $0.httpMethod == "POST" })
    let body = try #require(JSONSerialization.jsonObject(with: request.httpBody!) as? [String: Any])
    #expect(body["source_text"] as? String == "Hallo")
    #expect(body["quote"] as? String == "Hallo")
    #expect(body["from_utf16"] as? Int == 0)
    #expect(body["to_utf16"] as? Int == 5)
    #expect(request.value(forHTTPHeaderField: "X-Passage-Owner") == gate.owner)
    #expect(model.episodeLearning[job.id]?.vocabulary?.count == 1)
}
