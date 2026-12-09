import Foundation
import AppKit
import AuthenticationServices
import Testing
import KeineMagieCore
@testable import Lifecycle

private actor ManualDeadline {
    var pending: [UUID: CheckedContinuation<Void, Error>] = [:]
    func wait() async throws {
        let id = UUID()
        try await withTaskCancellationHandler {
            try Task.checkCancellation()
            try await withCheckedThrowingContinuation { pending[id] = $0 }
        } onCancel: { Task { await self.cancel(id) } }
    }
    func cancel(_ id: UUID) { pending.removeValue(forKey: id)?.resume(throwing: CancellationError()) }
    func expire() { let all = pending.values; pending = [:]; for continuation in all { continuation.resume() } }
    func awaitReady() async throws {
        for _ in 0..<2000 {
            if !pending.isEmpty { return }
            try await Task.sleep(for: .milliseconds(1))
        }
        try #require(!pending.isEmpty, "Manual deadline never registered")
    }
}

@MainActor private final class Fixture {
    var exchanges = 0
    var tokenWrites = 0
    var identityWrites = 0
    var controllers: [ASAuthorizationController] = []
    let clock = ManualDeadline()
    var challenge: CheckedContinuation<AuthResponse, Never>?
    var holdChallenge = false
    var exchange: CheckedContinuation<AuthResponse, Never>?
    var holdExchange = false
    let window = NSWindow()
    lazy var session = SessionController(serverURL: "https://synthetic.invalid", readToken: { "" }, saveToken: { _ in self.tokenWrites += 1 }, readIdentity: { nil }, saveIdentity: { _ in self.identityWrites += 1 }, transport: { request in
        await self.send(request)
    })
    var challengeResponse: AuthResponse {
        AuthResponse(data: Data(#"{"challenge_id":"synthetic","nonce":"raw-nonce","state":"synthetic-state"}"#.utf8), status: 200)
    }
    var exchangeResponse: AuthResponse {
        AuthResponse(data: Data(#"{"session_token":"synthetic-session","user":{"id":"synthetic-owner"},"expires_at":"2099-12-01T12:00:00Z"}"#.utf8), status: 200)
    }
    func send(_ request: URLRequest) async -> AuthResponse {
        if request.url?.path.hasSuffix("challenge") == true {
            if holdChallenge { return await withCheckedContinuation { challenge = $0 } }
            return challengeResponse
        }
        exchanges += 1
        if holdExchange { return await withCheckedContinuation { exchange = $0 } }
        return exchangeResponse
    }
    func coordinator(hasAnchor: Bool = true) -> AppleLoginCoordinator {
        AppleLoginCoordinator(anchorProvider: { hasAnchor ? self.window : nil }, perform: { self.controllers.append($0) }, wait: { try await self.clock.wait() })
    }
    func settle() async { for _ in 0..<50 { await Task.yield() } }
    func until(_ condition: () -> Bool) async throws {
        for _ in 0..<2000 {
            if condition() { return }
            try await Task.sleep(for: .milliseconds(1))
        }
        try #require(condition(), "Synthetic operation did not reach expected state")
    }
    func start(_ apple: AppleLoginCoordinator) async throws -> ASAuthorizationController {
        await apple.signIn(session: session)
        try await clock.awaitReady()
        return try #require(controllers.last)
    }
    func expectNoIdentity() {
        #expect(exchanges == 0 && tokenWrites == 0 && identityWrites == 0)
        #expect(session.user == nil && !session.canWrite && !session.translationOwnerValidated)
    }
}

@Test @MainActor func oldControllerErrorCannotCancelReplacementAttempt() async throws {
    let f = Fixture(); let apple = f.coordinator()
    let old = try await f.start(apple)
    apple.authorizationController(controller: old, didCompleteWithError: ASAuthorizationError(.canceled))
    let new = try await f.start(apple)
    let generation = f.session.generation
    apple.authorizationController(controller: old, didCompleteWithError: ASAuthorizationError(.canceled))
    apple.receivedCredential(controller: old, identityToken: "synthetic", state: "synthetic-state")
    #expect(f.session.phase == .authorizing)
    #expect(f.session.generation == generation)
    #expect(new.delegate === apple && new.presentationContextProvider === apple)
    f.expectNoIdentity()
    apple.cancel(); await f.settle()
}

@Test @MainActor func weakAppleDelegatesSurviveViewOwnerReleaseUntilTerminalEvent() async throws {
    let f = Fixture()
    var viewOwner: AppleLoginCoordinator? = f.coordinator()
    weak var delegate = viewOwner
    var controller: ASAuthorizationController? = try await f.start(viewOwner!)
    weak var weakController = controller
    // Release the initiating view and external controller references.
    f.controllers = []; controller = nil; viewOwner = nil
    #expect(delegate != nil)
    #expect(weakController?.delegate === delegate)
    #expect(weakController?.presentationContextProvider === delegate)
    await f.clock.expire()
    try await f.until { f.session.phase == .signedOut }
    await f.settle()
    #expect(f.session.phase == .signedOut)
    try await f.until { delegate == nil && weakController == nil }
    #expect(delegate == nil && weakController == nil)
    f.expectNoIdentity()
}

@Test @MainActor func localCancelWithoutPresentedSheetRejectsLateCredentialsAndAllowsRetry() async throws {
    let f = Fixture(); let apple = f.coordinator()
    let controller = try await f.start(apple) // perform records only; no sheet exists.
    apple.cancel(); apple.cancel()
    #expect(f.session.phase == .signedOut)
    #expect(controller.delegate == nil && controller.presentationContextProvider == nil)
    apple.receivedCredential(controller: controller, identityToken: "synthetic", state: "synthetic-state")
    apple.authorizationController(controller: controller, didCompleteWithError: ASAuthorizationError(.failed))
    await f.settle(); f.expectNoIdentity()
    let new = try await f.start(apple)
    #expect(new !== controller && f.session.phase == .authorizing)
    apple.cancel(); await f.settle()
}

@Test @MainActor func timeoutRejectsLateCredentialsAndCannotPoisonReplacement() async throws {
    let f = Fixture(); let apple = f.coordinator()
    let old = try await f.start(apple)
    await f.clock.expire()
    try await f.until { f.session.phase == .signedOut }
    await f.settle()
    #expect(f.session.phase == .signedOut)
    apple.receivedCredential(controller: old, identityToken: "synthetic", state: "synthetic-state")
    let new = try await f.start(apple)
    apple.receivedCredential(controller: old, identityToken: "synthetic", state: "synthetic-state")
    apple.authorizationController(controller: old, didCompleteWithError: ASAuthorizationError(.canceled))
    await f.settle(); f.expectNoIdentity()
    #expect(f.session.phase == .authorizing && new.delegate === apple)
    apple.cancel(); await f.settle()
}

@Test @MainActor func cancelledOrTimedOutChallengeCannotPresentLateOrClearReplacement() async throws {
    for timeout in [false, true] {
        let f = Fixture(); f.holdChallenge = true; let apple = f.coordinator()
        let oldTask = Task { await apple.signIn(session: f.session) }
        try await f.until { f.challenge != nil }
        try await f.clock.awaitReady()
        let oldChallenge = f.challenge; f.challenge = nil
        if timeout {
            await f.clock.expire()
            try await f.until { f.session.phase == .signedOut }
        } else { apple.cancel() }
        #expect(f.session.phase == .signedOut)
        f.holdChallenge = false
        let new = try await f.start(apple)
        oldChallenge?.resume(returning: f.challengeResponse); await oldTask.value
        #expect(f.controllers.count == 1 && new.delegate === apple)
        #expect(f.session.phase == .authorizing)
        f.expectNoIdentity(); apple.cancel(); await f.settle()
    }
}

@Test @MainActor func originatingAnchorNonceAndStateArePreservedAndMissingAnchorFailsClosed() async throws {
    let f = Fixture(); let apple = f.coordinator()
    let controller = try await f.start(apple)
    #expect(apple.presentationAnchor(for: controller) === f.window)
    let request = try #require(controller.authorizationRequests.first as? ASAuthorizationAppleIDRequest)
    #expect(request.nonce == "raw-nonce" && request.state == "synthetic-state")
    #expect(request.requestedScopes?.isEmpty == true)
    apple.cancel(); await f.settle()
    let missing = f.coordinator(hasAnchor: false)
    await missing.signIn(session: f.session)
    #expect(f.controllers.count == 1 && f.session.phase == .signedOut)
    f.expectNoIdentity(); await f.settle()
}

@Test @MainActor func serverChangeAndLocalCancellationBeforeExchangeCannotOverwriteOwner() async throws {
    let f = Fixture(); let apple = f.coordinator()
    let old = try await f.start(apple)
    try f.session.switchServer("https://replacement.invalid")
    let writes = (f.tokenWrites, f.identityWrites)
    apple.sessionChanged()
    apple.receivedCredential(controller: old, identityToken: "synthetic", state: "synthetic-state")
    await f.settle()
    #expect(f.exchanges == 0 && f.tokenWrites == writes.0 && f.identityWrites == writes.1)
    #expect(f.session.serverURL == "https://replacement.invalid" && f.session.user == nil)
    let next = try await f.start(apple)
    apple.receivedCredential(controller: next, identityToken: "synthetic", state: "synthetic-state")
    // Callback schedules exchange; cancellation before that task runs must fence the POST.
    apple.cancel()
    await f.settle()
    #expect(f.exchanges == 0 && f.session.user == nil)
}

@Test @MainActor func acceptedCredentialExchangesOnceAndCancellationFencesHeldExchange() async throws {
    for cancelled in [false, true] {
        let f = Fixture(); f.holdExchange = true; let apple = f.coordinator()
        let controller = try await f.start(apple)
        apple.receivedCredential(controller: controller, identityToken: "synthetic", state: "synthetic-state")
        apple.receivedCredential(controller: controller, identityToken: "synthetic", state: "synthetic-state")
        try await f.until { f.exchange != nil }
        #expect(f.exchanges == 1)
        if cancelled { apple.cancel() }
        f.exchange?.resume(returning: f.exchangeResponse); f.exchange = nil
        if !cancelled { try await f.until { f.session.phase != .exchanging } }
        await f.settle()
        #expect(f.tokenWrites == (cancelled ? 0 : 1))
        #expect(f.identityWrites == (cancelled ? 0 : 1))
        #expect(f.session.user?.id == (cancelled ? nil : "synthetic-owner"))
        #expect(f.session.phase == (cancelled ? .signedOut : .signedIn))
        #expect(controller.delegate == nil && controller.presentationContextProvider == nil)
    }
}

@Test @MainActor func deadlineDuringExchangeReleasesLifetimeAndFencesLateResponse() async throws {
    let f = Fixture(); f.holdExchange = true
    var apple: AppleLoginCoordinator? = f.coordinator()
    weak var lifetime = apple
    let controller = try await f.start(apple!)
    apple?.receivedCredential(controller: controller, identityToken: "synthetic", state: "synthetic-state")
    try await f.until { f.exchange != nil }
    apple = nil
    #expect(lifetime != nil && f.session.phase == .exchanging)
    await f.clock.expire()
    try await f.until { lifetime == nil && f.session.phase == .signedOut }
    f.exchange?.resume(returning: f.exchangeResponse); f.exchange = nil
    await f.settle()
    #expect(f.exchanges == 1 && f.tokenWrites == 0 && f.identityWrites == 0)
    #expect(f.session.user == nil && !f.session.translationOwnerValidated)
}

@Test @MainActor func anchorEligibilityIsCheckedAfterChallengeSuspension() async throws {
    let f = Fixture(); f.holdChallenge = true
    var eligible = true
    let apple = AppleLoginCoordinator(anchorProvider: { f.window }, anchorIsEligible: { _ in eligible }, perform: { f.controllers.append($0) })
    let start = Task { await apple.signIn(session: f.session, anchor: f.window) }
    try await f.until { f.challenge != nil }
    eligible = false
    f.challenge?.resume(returning: f.challengeResponse); f.challenge = nil
    await start.value
    #expect(f.controllers.isEmpty && f.session.phase == .signedOut)
    f.expectNoIdentity()
    eligible = true; f.holdChallenge = false
    await apple.signIn(session: f.session, anchor: f.window)
    #expect(f.controllers.count == 1 && f.session.phase == .authorizing)
    apple.cancel()
}
