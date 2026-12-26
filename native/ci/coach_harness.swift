import Foundation
import Testing
import KeineMagieCore
@testable import Lifecycle

@MainActor final class CoachGate {
    var hold = false
    var replies: [CheckedContinuation<Void, Never>] = []
    var calls: [String] = []
    var proof: SavedNativeIdentity?
    var offline = false
    var failPost = false
    var failGet = false
    var owner = "coach-fixture"
    var actions: [CoachAction] = []
    var status = 200
    var bodyOverride: String?
    var dictationBody = #"{"items":[{"id":"reference","title":"Exact saved reference","language":"de","created":"2026-12-06T00:00:00Z","text":"Wir lernen jeden Tag gemeinsam.","mode":"whole","step":0,"replays":0,"draft":"retained dictation draft","revision":1,"checked":false,"assisted":false,"plan":[],"ready":[]}],"tts_available":false,"languages":["de"]}"#
    var sourceBody: String?
    var lastSourceURL: URL?
    let body = #"{"turns":[{"id":"saved","text":"Practice","state":"completed","at":"2026-11-13T00:00:00Z","assisted":false,"language":"de","message":"Saved coach turn","kind":"cloze","prompt":"Ich warte ___ den Bus."}],"observations":[],"model":"gpt-6.1-terra"}"#
    func send(_ r: URLRequest) async throws -> AuthResponse {
        if r.url!.path == "/v1/auth/session" {
            if offline { throw URLError(.notConnectedToInternet) }
            return AuthResponse(data: Data("{\"user\":{\"id\":\"\(owner)\"},\"expires_at\":\"2099-01-01T00:00:00Z\"}".utf8), status: 200)
        }
        calls.append(r.httpMethod!)
        if failGet && r.httpMethod == "GET" { throw URLError(.timedOut) }
        if r.httpMethod == "POST" {
            actions.append(try JSONDecoder().decode(CoachAction.self, from: r.httpBody!))
            if failPost { throw URLError(.timedOut) }
        }
        if r.url?.query?.contains("source_turn_id=") == true, let sourceBody {
            lastSourceURL = r.url
            if hold { await withCheckedContinuation { replies.append($0) } }
            return AuthResponse(data: Data(sourceBody.utf8), status: status)
        }
        if r.url?.path == "/v1/learning/dictations/reference" {
            let history = try JSONSerialization.jsonObject(with: Data(dictationBody.utf8)) as! [String: Any]
            let records = history["items"] as! [[String: Any]]
            return AuthResponse(data: try JSONSerialization.data(withJSONObject: records[0]), status: status)
        }
        let capturedBody = bodyOverride ?? body, capturedStatus = status
        if hold { await withCheckedContinuation { replies.append($0) } }
        return AuthResponse(data: Data(capturedBody.utf8), status: capturedStatus)
    }
    func model(_ root: URL) async throws -> AppModel {
        let transport: AuthClient.Transport = { try await self.send($0) }
        let session = SessionController(serverURL: "https://coach.invalid", readToken: { "synthetic" }, saveToken: { _ in }, readIdentity: { self.proof }, saveIdentity: { self.proof = $0 }, transport: transport)
        await session.restore()
        let endpoint = try ServerEndpoint("https://coach.invalid")
        return AppModel(session: session, client: APIClient(endpoint: endpoint, token: "synthetic", transport: transport), podcastClient: PodcastAPI(endpoint: endpoint, token: "synthetic", transport: transport), cache: ContentCache(root: root))
    }
}
@Test @MainActor func coachReadOnlyRefreshRecoversWithGETOnlyAndKeepsDraft() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach(); gate.calls.removeAll()
    model.coachDraft = "keep literal draft"
    model.session.recordNetworkFailure(URLError(.timedOut))
    await model.loadCoach()
    #expect(model.session.canWrite)
    #expect(model.coach?.turns.first?.id == "saved")
    #expect(model.coachDraft == "keep literal draft")
    #expect(gate.calls == ["GET"])
    #expect(gate.actions.isEmpty)
    #expect(!model.consumeCoachEntryPermission(), "A readiness task restart is not an entry intent")
    #expect(model.consumeCoachEntryPermission(), "A later ordinary foreground keeps the established admission policy")
}
@Test @MainActor func coachRestartedViewReadSupersedesCanceledRead() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root); gate.hold = true
    let old = Task { await model.loadCoach() }
    while gate.replies.isEmpty { await Task.yield() }
    old.cancel()
    gate.bodyOverride = gate.body.replacingOccurrences(of: "saved", with: "fresh")
    let latest = Task { await model.loadCoach(replacingRead: true) }
    for _ in 0..<100 { if gate.replies.count == 2 { break }; await Task.yield() }
    #expect(gate.calls == ["GET", "GET"])
    if gate.replies.count == 2 { gate.replies.removeLast().resume() }
    await latest.value
    gate.replies.removeFirst().resume(); await old.value
    #expect(model.coach?.turns.first?.id == "fresh")
}
@Test @MainActor func coachStaleCompletionCannotReleaseReplacementAdmission() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root); gate.hold = true
    let old = Task { await model.loadCoach() }
    while gate.replies.isEmpty { await Task.yield() }
    gate.bodyOverride = gate.body.replacingOccurrences(of: "saved", with: "fresh")
    let latest = Task { await model.loadCoach(replacingRead: true) }
    while gate.replies.count < 2 { await Task.yield() }
    // Even a non-cooperative predecessor completing first must not write state
    // or release the newer request's admission to an ordinary duplicate read.
    gate.replies.removeFirst().resume(); await old.value
    #expect(model.coach == nil)
    #expect(!model.coachLoaded)
    model.coachDraft = "retain replacement draft"
    await model.loadCoach()
    #expect(gate.calls == ["GET", "GET"])
    gate.replies.removeFirst().resume(); await latest.value
    #expect(model.coach?.turns.first?.id == "fresh")
    #expect(model.coachDraft == "retain replacement draft")
}
@Test @MainActor func coachTransportFailureDoesNotChurnSessionReadiness() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.failGet = true
    let generation = model.session.generation
    for _ in 0..<3 {
        await model.loadCoach()
        #expect(model.coachError == "coach.error.timeout")
        #expect(model.session.canWrite)
        #expect(!model.session.isOffline && model.session.generation == generation)
    }
    #expect(gate.calls == ["GET", "GET", "GET"])
    #expect(gate.actions.isEmpty)
}
@Test @MainActor func coachRecoveryPermissionCannotCrossResetOrOwnerReplacement() async throws {
    for replaceOwner in [false, true] {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let gate = CoachGate(); let model = try await gate.model(root)
        model.session.recordNetworkFailure(URLError(.timedOut))
        await model.loadCoach()
        if replaceOwner {
            gate.owner = "replacement-owner"; await model.session.restore(); await model.loadCoach()
        } else { model.resetSessionContent() }
        #expect(model.consumeCoachEntryPermission(), "The prior owner's recovery cannot suppress new identity entry")
    }
}
@Test @MainActor func coachWriteDominatesStaleReadAndCancellation() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.hold = true
    let read = Task { await model.loadCoach() }
    while gate.replies.isEmpty { await Task.yield() }
    gate.hold = false; gate.bodyOverride = gate.body.replacingOccurrences(of: "Saved coach turn", with: "New saved turn")
    model.sendCoach("message", text: "Practice")
    while model.coachBusy { await Task.yield() }
    gate.replies.removeFirst().resume(); await read.value
    #expect(model.coach?.turns.first?.message == "New saved turn")
    gate.hold = true
    model.sendCoach("message", text: "Slow")
    while gate.replies.isEmpty { await Task.yield() }
    gate.hold = false; gate.bodyOverride = #"{"turns":[],"observations":[],"model":"gpt-6.1-terra"}"#
    model.sendCoach("cancel", turnID: model.coachPendingID!)
    while model.coachBusy { await Task.yield() }
    gate.replies.removeFirst().resume()
    for _ in 0..<100 { await Task.yield() }
    #expect(model.coach?.turns.isEmpty == true)
    #expect(gate.calls == ["GET", "POST", "POST", "POST"])
    gate.status = 401
    await model.loadCoach()
    #expect(!model.session.canWrite)
    #expect(model.coach == nil)
}
@Test @MainActor func coachAssessmentIsImmediateDurableAndFenced() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    gate.hold = true
    model.sendCoach("answer", text: "  beim  ", turnID: "saved")
    #expect(model.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(model.coach?.turns.first?.attempt?.assessmentState == "pending")
    model.sendCoach("answer", text: "duplicate", turnID: "saved")
    while gate.replies.isEmpty { await Task.yield() }
    #expect(gate.calls == ["GET", "POST"])
    let cache = ContentCache(root: root)
    let data = try await cache.load(dataset: "coach", server: model.session.serverURL, owner: "coach-fixture")
    #expect(data != nil)
    let saved = try JSONDecoder().decode(CoachSnapshot.self, from: data!)
    #expect(saved.turns.first?.attempt?.answer == "  beim  ")
    #expect(saved.turns.first?.attempt?.assessmentState == "pending")
    model.resetSessionContent()
    gate.replies.removeFirst().resume()
    for _ in 0..<100 { await Task.yield() }
    #expect(model.coach == nil)
}
@Test @MainActor func coachAssessmentStorageFailureNeverSends() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    try FileManager.default.removeItem(at: root)
    try Data("blocked".utf8).write(to: root)
    model.sendCoach("answer", text: "  beim  ", turnID: "saved")
    while model.coachBusy { await Task.yield() }
    #expect(gate.calls == ["GET"])
    #expect(model.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(model.coachError == "coach.error.storage")
}
@Test @MainActor func coachReadOnlyCacheAndLateReset() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    #expect(model.coach?.turns.first?.message == "Saved coach turn")
    #expect(gate.calls == ["GET"])
    gate.offline = true
    let offline = try await gate.model(root)
    await offline.loadCoach()
    #expect(offline.coach?.turns.count == 1)
    #expect(!offline.session.canWrite)
    offline.sendCoach("message", text: "No offline inference")
    #expect(gate.calls == ["GET"])
    gate.offline = false; gate.hold = true
    model.sendCoach("message", text: "Practice")
    model.sendCoach("message", text: "Duplicate")
    while gate.replies.isEmpty { await Task.yield() }
    #expect(gate.calls == ["GET", "POST"])
    model.resetSessionContent()
    gate.replies.forEach { $0.resume() }; gate.replies = []
    for _ in 0..<100 { await Task.yield() }
    #expect(model.coach == nil)
    #expect(!model.coachBusy)
}

@Test @MainActor func coachUnreceivedAnswerSurvivesRefreshAndRelaunchWithoutPosting() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    gate.failPost = true
    model.sendCoach("answer", text: "  beim  ", turnID: "saved")
    while model.coachBusy { await Task.yield() }
    let requestID = try #require(model.coach?.turns.first?.attempt?.id)
    await model.loadCoach()
    #expect(model.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(model.coach?.turns.first?.attempt?.id == requestID)
    let relaunched = try await gate.model(root)
    await relaunched.loadCoach()
    #expect(relaunched.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(relaunched.coach?.turns.first?.attempt?.id == requestID)
    #expect(relaunched.coach?.turns.first?.attempt?.canRecheck == true)
    #expect(gate.calls == ["GET", "POST", "GET", "GET"])
    // Explicit recovery uses the same answer request, never recheck on a missing server attempt.
    relaunched.sendCoach("recheck", turnID: "saved", expectedAttemptID: requestID)
    while relaunched.coachBusy { await Task.yield() }
    #expect(gate.actions.last?.action == "answer")
    #expect(gate.actions.last?.requestID == requestID)
    #expect(gate.actions.last?.text == "  beim  ")
}

extension CoachGate {
    func snapshot(attemptID: String, state: String = "failed", answer: String = "  beim  ") throws -> String {
        var object = try JSONSerialization.jsonObject(with: Data(body.utf8)) as! [String: Any]
        var turns = object["turns"] as! [[String: Any]]
        turns[0]["attempt"] = ["id": attemptID, "answer": answer, "outcome": "ambiguous", "original_outcome": "ambiguous", "assisted": false, "at": "now", "excluded": false, "assessment_state": state]
        object["turns"] = turns
        return String(decoding: try JSONSerialization.data(withJSONObject: object), as: UTF8.self)
    }
}

@Test @MainActor func coachRejectsUnboundRecheck() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate()
    gate.bodyOverride = try gate.snapshot(attemptID: "replacement")
    let model = try await gate.model(root)
    await model.loadCoach()
    model.sendCoach("recheck", turnID: "saved")
    #expect(model.coachError == "coach.error.conflict")
    model.sendCoach("recheck", turnID: "saved", expectedAttemptID: "prior")
    while model.coachBusy { await Task.yield() }
    #expect(model.coach?.turns.first?.attempt?.id == "replacement")
    #expect(model.coachError == "coach.error.conflict")
    #expect(gate.calls == ["GET"])
}

@Test @MainActor func coachRejectedRecheckNeverSurvivesRefresh() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate()
    gate.bodyOverride = try gate.snapshot(attemptID: "prior")
    let model = try await gate.model(root)
    await model.loadCoach()
    gate.status = 409
    model.sendCoach("recheck", turnID: "saved", expectedAttemptID: "prior")
    while model.coachBusy { await Task.yield() }
    #expect(model.coach?.turns.first?.attempt?.id == "prior")
    gate.status = 200
    gate.bodyOverride = try gate.snapshot(attemptID: "other")
    let relaunched = try await gate.model(root)
    await relaunched.loadCoach()
    #expect(relaunched.coach?.turns.count == 1)
    #expect(relaunched.coach?.turns.first?.attempt?.id == "other")
    #expect(gate.actions.count == 1)
}

@Test @MainActor func coachUnreceivedRecheckKeepsIdentityUntilMatchingAcknowledgement() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate()
    gate.bodyOverride = try gate.snapshot(attemptID: "prior")
    let model = try await gate.model(root)
    await model.loadCoach()
    gate.failPost = true
    model.sendCoach("recheck", turnID: "saved", expectedAttemptID: "prior")
    while model.coachBusy { await Task.yield() }
    let requestID = try #require(model.coach?.turns.first?.attempt?.id)
    await model.loadCoach()
    #expect(model.coach?.turns.first?.attempt?.id == requestID)
    let relaunched = try await gate.model(root)
    await relaunched.loadCoach()
    #expect(relaunched.coach?.turns.first?.attempt?.id == requestID)
    #expect(relaunched.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(gate.actions.count == 1)
    gate.failPost = false
    gate.bodyOverride = try gate.snapshot(attemptID: requestID, state: "completed")
    relaunched.sendCoach("recheck", turnID: "saved", expectedAttemptID: requestID)
    while relaunched.coachBusy { await Task.yield() }
    #expect(gate.actions.count == 2)
    for action in gate.actions {
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(action)) as? [String: String]
        #expect(body?["expected_attempt_id"] == "prior")
    }
    #expect(gate.actions.last?.action == "recheck")
    #expect(gate.actions.last?.requestID == requestID)
    #expect(relaunched.coach?.turns.first?.attempt?.assessmentState == "completed")
    #expect(relaunched.coach?.turns.first?.attempt?.localRequest == nil)
    let acknowledged = try await gate.model(root)
    await acknowledged.loadCoach()
    #expect(acknowledged.coach?.turns.first?.attempt?.assessmentState == "completed")
    #expect(acknowledged.coach?.turns.first?.attempt?.localRequest == nil)
    #expect(gate.actions.count == 2)
}

@Test @MainActor func coachMissingTurnsRetainLiteralUntilExplicitRemoval() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    gate.failPost = true
    model.sendCoach("answer", text: "  beim  ", turnID: "saved")
    while model.coachBusy { await Task.yield() }
    let requestID = try #require(model.coach?.turns.first?.attempt?.id)
    gate.bodyOverride = #"{"turns":[],"observations":[],"model":"gpt-6.1-terra","reset_at":"later"}"#
    await model.loadCoach()
    let relaunched = try await gate.model(root)
    await relaunched.loadCoach()
    #expect(relaunched.coach?.turns.first?.attempt?.answer == "  beim  ")
    #expect(relaunched.coach?.turns.first?.attempt?.canRecheck == true)
    // A missing server exercise cannot be reassessed. Explicit cancel remains reachable.
    relaunched.sendCoach("recheck", turnID: "saved", expectedAttemptID: requestID)
    #expect(relaunched.coachError == "coach.error.conflict")
    #expect(gate.actions.count == 1)
    gate.failPost = false
    relaunched.sendCoach("message", text: "Another practice")
    while relaunched.coachBusy { await Task.yield() }
    #expect(relaunched.coach?.turns.first?.attempt?.answer == "  beim  ")
    relaunched.sendCoach("cancel", turnID: requestID)
    while relaunched.coachBusy { await Task.yield() }
    #expect(relaunched.coach?.turns.isEmpty == true)
    let cleared = try await gate.model(root)
    await cleared.loadCoach()
    #expect(cleared.coach?.turns.isEmpty == true)
    #expect(gate.actions.map(\.action) == ["answer", "message", "cancel"])
}

@Test @MainActor func coachUnacknowledgedAnswerDoesNotCrossAccounts() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    gate.failPost = true
    model.sendCoach("answer", text: "private A", turnID: "saved")
    while model.coachBusy { await Task.yield() }
    gate.owner = "account-B"
    await model.session.restore()
    await model.loadCoach()
    #expect(model.coach?.turns.first?.attempt == nil)
    let relaunchedB = try await gate.model(root)
    await relaunchedB.loadCoach()
    #expect(relaunchedB.coach?.turns.first?.attempt == nil)
    #expect(gate.actions.count == 1)
    gate.owner = "coach-fixture"
    let relaunchedA = try await gate.model(root)
    await relaunchedA.loadCoach()
    #expect(relaunchedA.coach?.turns.first?.attempt?.answer == "private A")
}

@Test @MainActor func coachExplicitResetRemovesUnacknowledgedAnswer() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach()
    gate.failPost = true
    model.sendCoach("answer", text: "literal", turnID: "saved")
    while model.coachBusy { await Task.yield() }
    gate.failPost = false
    gate.bodyOverride = #"{"turns":[],"observations":[],"model":"gpt-6.1-terra"}"#
    model.sendCoach("reset")
    while model.coachBusy { await Task.yield() }
    let relaunched = try await gate.model(root)
    await relaunched.loadCoach()
    #expect(relaunched.coach?.turns.isEmpty == true)
    #expect(gate.actions.map(\.action) == ["answer", "reset"])
}

@Test @MainActor func coachQuickSendKeepsDraftAndCoalesces() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    await model.loadCoach(); model.coachDraft = "30 seconds"; gate.hold = true
    model.sendCoach("progress", text: "My progress", preserveDraft: true)
    model.sendCoach("progress", text: "My progress", preserveDraft: true)
    #expect(model.coachBusy)
    while gate.replies.isEmpty { await Task.yield() }
    #expect(gate.actions.count == 1)
    gate.hold = false; gate.replies.removeFirst().resume()
    while model.coachBusy { await Task.yield() }
    #expect(model.coachDraft == "30 seconds")
}

@Test @MainActor func coachCancelledViewportCallbackNeverPosts() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.bodyOverride = gate.body.replacingOccurrences(of: "\"language\":\"de\"", with: "\"language\":\"de\",\"message_version\":\"saved:completed\"")
    await model.loadCoach(); let turn = try #require(model.coach?.turns.first)
    let callback = Task { await model.seeCoach(turn) }; callback.cancel(); await callback.value
    #expect(gate.actions.isEmpty)
}

@Test @MainActor func coachStaleViewportTurnCannotSendAfterOwnerReplacement() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.bodyOverride = gate.body.replacingOccurrences(of: "\"language\":\"de\"", with: "\"language\":\"de\",\"message_version\":\"saved:completed\"")
    await model.loadCoach(); let old = try #require(model.coach?.turns.first)
    gate.owner = "replacement"; await model.session.restore()
    await model.seeCoach(old)
    #expect(gate.actions.isEmpty)
    #expect(model.coach == nil)
}

@Test @MainActor func coachSeenRevocationClearsOwnerAndCachedConversation() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.bodyOverride = gate.body.replacingOccurrences(of: "\"language\":\"de\"", with: "\"language\":\"de\",\"message_version\":\"saved:completed\"")
    await model.loadCoach()
    let turn = try #require(model.coach?.turns.first)
    gate.status = 401
    await model.seeCoach(turn)
    #expect(!model.session.canWrite)
    #expect(model.coach == nil)
}

@Test @MainActor func coachSeenReceiptFencesLogoutAndDoesNotReplaceConversation() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(); let model = try await gate.model(root)
    gate.bodyOverride = gate.body.replacingOccurrences(of: "\"language\":\"de\"", with: "\"language\":\"de\",\"message_version\":\"saved:completed\",\"seen_version\":\"\"")
    await model.loadCoach(); let turn = try #require(model.coach?.turns.first)
    #expect(turn.isUnread)
    gate.bodyOverride = gate.bodyOverride?.replacingOccurrences(of: "Saved coach turn", with: "Unrelated receipt response")
    await model.seeCoach(turn)
    #expect(model.coach?.turns.first?.message == "Saved coach turn", "A receipt must not replace conversation content")
    #expect(model.coach?.turns.first?.seenVersion == turn.messageVersion)
    #expect(model.coach?.turns.first?.isUnread == false)
    gate.actions.removeAll()
    await model.loadCoach() // Restore the synthetic unread snapshot through the public read path.
    gate.hold = true
    let seen = Task { await model.seeCoach(turn) }
    while gate.replies.isEmpty { await Task.yield() }
    await model.seeCoach(turn)
    #expect(gate.actions.map(\.action) == ["seen"])
    model.resetSessionContent(); gate.replies.removeFirst().resume(); await seen.value
    #expect(model.coach == nil)
}

@Test @MainActor func cameraQuestionUsesRealBytesAndStableUnknownRetry() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate(); let model = try await gate.model(root)
 await model.loadCoach()
 model.coachDraft = "  literal photo question  "
 model.attachCoachPhoto(Data([1,2,3]), ownerID: model.session.user!.id, generation: model.session.generation)
 gate.failPost = true
 model.sendCoach("message", text: model.coachDraft)
 while model.coachBusy { await Task.yield() }
 #expect(model.coachPhoto != nil)
 model.sendCoach("message", text: model.coachDraft)
 while model.coachBusy { await Task.yield() }
 #expect(gate.actions.count == 2)
 #expect(gate.actions.first?.image == "AQID")
 #expect(gate.actions.first?.text == "  literal photo question  ")
 #expect(gate.actions.first?.requestID == gate.actions.last?.requestID)
 model.attachCoachPhoto(Data([9]), ownerID: "other", generation: model.session.generation)
 #expect(model.coachPhoto?.data == Data([1,2,3]))
 model.resetSessionContent()
 #expect(model.coachPhoto == nil)
}

@Test @MainActor func cameraDraftBeforeHistoryHydrationSurvivesSend() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate(); let model = try await gate.model(root)
 model.attachCoachPhoto(Data([4,5,6]), ownerID: model.session.user!.id, generation: model.session.generation)
 model.sendCoach("message", text: "fresh question")
 while model.coachBusy { await Task.yield() }
 #expect(gate.actions.first?.image == "BAUG")
}

@Test @MainActor func expiredPhotoHistoryIsPurgedFromModelWithoutMountedView() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate()
 gate.bodyOverride = gate.body.replacingOccurrences(of: #""id":"saved""#, with: #""image":{"data":"AQID","expires":"2000-01-01T00:00:00Z"},"id":"saved""#)
 let model = try await gate.model(root)
 await model.loadCoach()
 for _ in 0..<100 { await Task.yield() }
 #expect(model.coach?.turns.first?.image == nil)
}

@Test @MainActor func cameraDraftReloadRestoresLiteralPairAndUnknownRequestIdentity() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate(); let first = try await gate.model(root);await first.loadCoach()
 first.coachDraft = "  literal reload draft  "
 first.attachCoachPhoto(Data([4,5,6]),ownerID:first.session.user!.id,generation:first.session.generation)
 gate.failPost = true;first.sendCoach("message",text:first.coachDraft)
 while first.coachBusy { await Task.yield() }
 let id = first.coachPhoto?.requestID
 let second = try await gate.model(root);await second.loadCoach()
 #expect(second.coachDraft == "  literal reload draft  ")
 #expect(second.coachPhoto?.data == Data([4,5,6]))
 #expect(second.coachPhoto?.requestID == id)
 second.sendCoach("message",text:second.coachDraft)
 while second.coachBusy { await Task.yield() }
 #expect(gate.actions.first?.requestID == gate.actions.last?.requestID)
}

@Test @MainActor func oldPhotoAcknowledgementCannotClearReplacementPair() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate(); let model = try await gate.model(root);await model.loadCoach()
 model.coachDraft = " same literal question "
 model.attachCoachPhoto(Data([1]),ownerID:model.session.user!.id,generation:model.session.generation)
 gate.hold = true;model.sendCoach("message",text:model.coachDraft)
 while gate.replies.isEmpty { await Task.yield() }
 model.attachCoachPhoto(Data([2]),ownerID:model.session.user!.id,generation:model.session.generation)
 gate.replies.removeFirst().resume()
 while model.coachBusy { await Task.yield() }
 #expect(model.coachPhoto?.data == Data([2]))
 #expect(model.coachDraft == " same literal question ")
}

@Test @MainActor func cameraInvalidatedBeforeDispatchNeverPosts() async throws {
 for change in ["remove", "replace", "expire"] {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: root) }
  let gate = CoachGate(); let model = try await gate.model(root); await model.loadCoach()
  let owner = model.session.user!.id
  model.coachPhoto = CoachPhotoDraft(ownerID: owner, data: Data([1]), now: change == "expire" ? Date().addingTimeInterval(-86400 + 0.05) : Date())
  model.sendCoach("message", text: "literal")
  // sendCoach queues its task on the main actor. Invalidate the captured photo
  // before that task can persist and dispatch, without running a UI host.
  if change == "remove" { model.coachPhoto = nil }
  if change == "replace" { model.coachPhoto = CoachPhotoDraft(ownerID: owner, data: Data([2])) }
  if change == "expire" { usleep(100_000) }
  while model.coachBusy { await Task.yield() }
  #expect(gate.actions.isEmpty, "Invalidated photo dispatched: \(change)")
 }
}

@Test @MainActor func cameraReloadReplaysFrozenLocaleAndCompleteRequest() async throws {
 let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
 defer { try? FileManager.default.removeItem(at: root) }
 let gate = CoachGate(); let first = try await gate.model(root); await first.loadCoach()
 let owner = first.session.user!.id
 var draft = CoachPhotoDraft(ownerID: owner, data: Data([4,5,6]))
 let original = try draft.submission(text: "  literal  ", ownerID: owner, locale: "fr-CA")
 first.coachDraft = "  literal  "; first.coachPhoto = draft
 let restored = try await gate.model(root); await restored.loadCoach()
 restored.sendCoach("message", text: restored.coachDraft)
 while restored.coachBusy { await Task.yield() }
 let encoder = JSONEncoder(); encoder.outputFormatting = .sortedKeys
 #expect(gate.actions.count == 1)
 #expect(try encoder.encode(gate.actions[0]) == encoder.encode(original))
}

@Test @MainActor func photoAcknowledgementCannotCrossOwnerOrSessionEpoch() async throws {
 for changedOwner in [false, true] {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: root) }
  let gate = CoachGate(); let model = try await gate.model(root); await model.loadCoach()
  model.coachDraft = "departed question"
  model.attachCoachPhoto(Data([1]), ownerID: model.session.user!.id, generation: model.session.generation)
  gate.hold = true; model.sendCoach("message", text: model.coachDraft)
  while gate.replies.isEmpty { await Task.yield() }
  if changedOwner { gate.owner = "replacement-owner"; await model.session.restore() }
  model.resetSessionContent()
  model.attachCoachPhoto(Data([2]), ownerID: model.session.user!.id, generation: model.session.generation)
  model.coachDraft = "replacement question"
  gate.replies.removeFirst().resume()
  for _ in 0..<100 { await Task.yield() }
  #expect(model.coachDraft == "replacement question")
  #expect(model.coachPhoto?.data == Data([2]))
  #expect(model.coach == nil)
 }
}

@Test @MainActor func coachOriginalNavigationUsesValidatedReferenceGETOnly() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(), model = try await gate.model(root)
    await model.loadCoach()
    let turn = model.coach!.turns[0]
    for family in ["dictation", "vocabulary"] {
        gate.sourceBody = "{\"id\":\"\(family):reference\",\"origin_id\":\"\(family):reference\",\"family\":\"\(family)\",\"job_id\":\"episode\",\"segment_id\":0,\"version\":\"synthetic\"}"
        gate.calls.removeAll()
        await model.openCoachOriginal(turn)
        #expect(gate.calls == (family == "dictation" ? ["GET", "GET"] : ["GET"]))
        if family == "dictation" { #expect(model.dictationDrafts.record("reference")?.draft == "retained dictation draft") }
        #expect(gate.lastSourceURL?.query == "source_turn_id=saved")
        #expect(model.coachSourceNavigation?.sourceFamily == family)
        #expect(model.coachSourceNavigation?.recordID == "reference")
        #expect(model.coachSourceNavigation?.segmentID == 0)
    }
    let revision = model.coachSourceNavigationRevision
    gate.status = 409
    await model.openCoachOriginal(turn)
    #expect(model.coachSourceNavigationRevision == revision)
    #expect(model.coachError != nil)
}
@Test @MainActor func coachOriginalLateReferenceCannotNavigateAfterLogout() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let gate = CoachGate(), model = try await gate.model(root)
    await model.loadCoach()
    let turn = model.coach!.turns[0]
    gate.sourceBody = #"{"id":"dictation:reference","family":"dictation"}"#
    gate.hold = true
    let pending = Task { await model.openCoachOriginal(turn) }
    while gate.replies.isEmpty { await Task.yield() }
    model.session.rejectUnauthorized()
    model.resetSessionContent()
    gate.replies.removeFirst().resume()
    await pending.value
    #expect(model.coachSourceNavigation == nil)
    #expect(model.coachSourceNavigationRevision == 0)
}
