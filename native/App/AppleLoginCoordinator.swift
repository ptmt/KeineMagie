import Foundation
import Observation
import AuthenticationServices
import KeineMagieCore

/// Owns one bounded challenge + native authorization operation. Apple holds its delegates weakly.
@MainActor @Observable
final class AppleLoginCoordinator: NSObject, ASAuthorizationControllerDelegate, ASAuthorizationControllerPresentationContextProviding {
    private var controller: ASAuthorizationController?
    private var attempt: SessionController.LoginAttempt?
    private var session: SessionController?
    private var anchor: ASPresentationAnchor?
    private var operation: UUID?
    private var generation: Int?
    private var deadline: Task<Void, Never>?
    private let anchorProvider: () -> ASPresentationAnchor?
    private let anchorIsEligible: (ASPresentationAnchor) -> Bool
    private let perform: (ASAuthorizationController) -> Void
    private let wait: () async throws -> Void

    init(anchorProvider: @escaping () -> ASPresentationAnchor?,
         anchorIsEligible: @escaping (ASPresentationAnchor) -> Bool = { _ in true },
         perform: @escaping (ASAuthorizationController) -> Void = { $0.performRequests() },
         wait: @escaping () async throws -> Void = { try await Task.sleep(for: .seconds(120)) }) {
        self.anchorProvider = anchorProvider; self.anchorIsEligible = anchorIsEligible
        self.perform = perform; self.wait = wait
        super.init()
    }

    func signIn(session: SessionController, anchor: ASPresentationAnchor? = nil) async {
        guard operation == nil, session.phase == .signedOut else { return }
        let id = UUID()
        operation = id
        self.session = session
        generation = session.generation + 1 // prepareLogin increments synchronously before its first suspension.
        // Strong capture intentionally keeps Apple's weak delegates alive even if the initiating view disappears.
        // Every terminal path cancels/releases this bounded lifetime.
        deadline = Task { [self] in
            do { try await wait() } catch { return }
            guard operation == id, !Task.isCancelled else { return }
            cancel()
        }
        guard let attempt = await session.prepareLogin() else {
            if operation == id { clear() }
            return
        }
        guard operation == id, generation == session.generation, !Task.isCancelled else {
            if operation == id { cancel() }
            return
        }
        guard let window = anchor ?? anchorProvider(), anchorIsEligible(window) else {
            session.failLogin(attempt: attempt, cancelled: false)
            clear()
            return
        }
        self.attempt = attempt
        self.anchor = window
        let request = ASAuthorizationAppleIDProvider().createRequest()
        request.nonce = attempt.challenge.nonce // Server-supplied nonce exactly; no additional hashing.
        request.state = attempt.challenge.state
        request.requestedScopes = []
        let controller = ASAuthorizationController(authorizationRequests: [request])
        controller.delegate = self
        controller.presentationContextProvider = self
        self.controller = controller
        perform(controller)
    }

    /// Local escape works even when no Apple sheet appeared. Invalidate before cancel can call back.
    func cancel() {
        if let session, generation == session.generation,
           [.preparing, .authorizing, .exchanging].contains(session.phase) {
            session.cancelLogin()
        }
        let controller = self.controller
        clear()
        controller?.cancel()
    }

    /// Session/server changes retire old native work without changing the new identity.
    func sessionChanged() {
        if let session, generation != session.generation { cancel() }
    }

    func presentationAnchor(for controller: ASAuthorizationController) -> ASPresentationAnchor {
        // Active requests always have the initiating window, retained before performRequests.
        anchor ?? ASPresentationAnchor()
    }

    func authorizationController(controller: ASAuthorizationController, didCompleteWithAuthorization authorization: ASAuthorization) {
        guard controller === self.controller else { return }
        guard let credential = authorization.credential as? ASAuthorizationAppleIDCredential,
              let data = credential.identityToken, let token = String(data: data, encoding: .utf8), !token.isEmpty else {
            if let session, let attempt { session.failLogin(attempt: attempt, cancelled: false) }
            clear(); return
        }
        receivedCredential(controller: controller, identityToken: token, state: credential.state)
    }

    // Shared admission path for the native callback and deterministic synthetic credential tests.
    func receivedCredential(controller: ASAuthorizationController, identityToken: String, state: String?) {
        guard controller === self.controller else { return }
        guard let session, let attempt, generation == session.generation, session.phase == .authorizing else {
            clear(); return
        }
        let id = operation
        controller.delegate = nil
        controller.presentationContextProvider = nil
        self.controller = nil; self.attempt = nil; anchor = nil
        // Keep cancellation/deadline ownership through the asynchronous exchange handoff.
        Task { [weak self] in
            await session.completeLogin(attempt: attempt, identityToken: identityToken, state: state)
            if self?.operation == id { self?.clear() }
        }
    }

    func authorizationController(controller: ASAuthorizationController, didCompleteWithError error: Error) {
        guard controller === self.controller else { return }
        if let session, let attempt {
            session.failLogin(attempt: attempt, cancelled: (error as? ASAuthorizationError)?.code == .canceled)
        }
        clear()
    }
    private func clear() {
        controller?.delegate = nil
        controller?.presentationContextProvider = nil
        controller = nil; attempt = nil; session = nil; anchor = nil
        operation = nil; generation = nil
        deadline?.cancel(); deadline = nil
    }
}
