import Foundation

public struct APIClient: Sendable {
    public let endpoint: ServerEndpoint
    private let token: String
    private let transport: AuthClient.Transport
    public init(endpoint: ServerEndpoint, token: String, transport: @escaping AuthClient.Transport = AuthClient.network) {
        self.endpoint = endpoint
        self.token = token
        self.transport = transport
    }
    private func request(path: String, method: String) throws -> URLRequest {
        guard !token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !token.contains(where: { $0.isNewline || $0.asciiValue.map { $0 < 32 || $0 == 127 } == true }) else {
            throw APIError.missingToken
        }
        var request = URLRequest(url: endpoint.url(path: path))
        request.httpMethod = method
        request.timeoutInterval = 90
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        return request
    }
    public func browserPairingRequest(code: String) throws -> URLRequest {
        guard code.range(of: "^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$", options: .regularExpression) != nil else { throw APIError.invalidResponse }
        var result = try request(path: "v1/auth/browser/inspect", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.httpBody = try JSONEncoder().encode(["user_code": code])
        return result
    }
    public func browserApprovalRequest(approval: String, approve: Bool) throws -> URLRequest {
        var result = try request(path: "v1/auth/browser/approve", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.httpBody = try JSONSerialization.data(withJSONObject: ["approval_token": approval, "approve": approve])
        return result
    }
    public func inspectBrowser(code: String) async throws -> BrowserApproval {
        try JSONDecoder().decode(BrowserApproval.self, from: await send(browserPairingRequest(code: code)))
    }
    public func approveBrowser(approval: String, approve: Bool) async throws {
        _ = try await send(browserApprovalRequest(approval: approval, approve: approve))
    }
    public func providerRequest(action: String? = nil) throws -> URLRequest {
        guard action == nil || action == "connect" || action == "disconnect" else { throw APIError.invalidResponse }
        var result = try request(path: "v1/provider" + (action.map { "/" + $0 } ?? ""), method: action == nil ? "GET" : "POST")
        if action != nil { result.httpBody = Data("{}".utf8); result.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        return result
    }
    public func provider() async throws -> ProviderStatus { try JSONDecoder().decode(ProviderStatus.self, from: await send(providerRequest())) }
    public func connectProvider() async throws -> ProviderBootstrap { try JSONDecoder().decode(ProviderBootstrap.self, from: await send(providerRequest(action: "connect"))) }
    public func bootstrapRequest(token bootstrapToken: String, redirect: URL? = nil, callback: URL? = nil) throws -> URLRequest {
        guard !bootstrapToken.isEmpty, (redirect != nil) != (callback != nil) else { throw APIError.invalidResponse }
        var result = try request(path: "v1/provider/bootstrap/" + (redirect == nil ? "complete" : "start"), method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        var body = ["bootstrap_token": bootstrapToken]
        if let redirect { body["redirect_uri"] = redirect.absoluteString }
        if let callback { body["callback_url"] = callback.absoluteString }
        result.httpBody = try JSONEncoder().encode(body)
        return result
    }
    public func bootstrapStart(token: String, redirect: URL) async throws -> String {
        let data = try await send(bootstrapRequest(token: token, redirect: redirect))
        return try JSONDecoder().decode(ProviderAuthorize.self, from: data).authorizeURL
    }
    public func bootstrapComplete(token: String, callback: URL) async throws {
        _ = try await send(bootstrapRequest(token: token, callback: callback))
    }
    public func disconnectProvider() async throws { _ = try await send(providerRequest(action: "disconnect")) }
    public func translationRequest(text: String, direction: TranslationDirection, instructions: String? = nil) throws -> URLRequest {
        try translationRequest(text: text, source: direction.source, target: direction.target, instructions: instructions)
    }
    public func translate(text: String, direction: TranslationDirection, instructions: String? = nil, requestID: UUID? = nil, owner: String? = nil) async throws -> TranslationRecord {
        var request = try translationRequest(text: text, direction: direction, instructions: instructions)
        if let requestID { request.setValue(requestID.uuidString, forHTTPHeaderField: "Idempotency-Key") }
        if let owner { request.setValue(owner, forHTTPHeaderField: "X-Translation-Owner") }
        return try APIJSON.decoder().decode(TranslationRecord.self, from: await send(request))
    }
    public func translationRequest(text: String, source: Language, target: Language? = nil, instructions: String? = nil) throws -> URLRequest {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { throw APIError.emptyText }
        var result = try request(path: "v1/translations", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.httpBody = try JSONEncoder().encode(TranslationRequest(text: text, sourceLanguage: source, targetLanguage: target, instructions: instructions))
        return result
    }
    public func historyRequest() throws -> URLRequest { try request(path: "v1/translations", method: "GET") }
    public func translationProfilesRequest(owner: String, operation: TranslationProfilePending? = nil) throws -> URLRequest {
        guard !owner.isEmpty, operation == nil || ["PUT", "PATCH", "DELETE"].contains(operation!.method) else { throw APIError.invalidResponse }
        var result = try request(path: "v1/translation-profiles", method: operation?.method ?? "GET")
        result.setValue(owner, forHTTPHeaderField: "X-Translation-Owner")
        if let operation { result.httpBody = try JSONEncoder().encode(operation.body); result.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        return result
    }
    public func translationProfiles(owner: String, operation: TranslationProfilePending? = nil) async throws -> TranslationProfileSnapshot {
        try Task.checkCancellation()
        return try JSONDecoder().decode(TranslationProfileSnapshot.self, from: await send(translationProfilesRequest(owner: owner, operation: operation))).validated()
    }
    public func translationFollowupRequest(_ input: TranslationFollowupInput, owner: String) throws -> URLRequest {
        guard input.isValid, !owner.isEmpty else { throw APIError.invalidResponse }
        var result = try request(path: "v1/translation-followups", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.setValue(owner, forHTTPHeaderField: "X-Translation-Owner")
        let encoder = JSONEncoder(); encoder.outputFormatting = [.sortedKeys]
        result.httpBody = try encoder.encode(input)
        return result
    }
    public func translationFollowup(_ input: TranslationFollowupInput, original: TranslationRecord, owner: String) async throws -> TranslationRecord {
        let record = try APIJSON.decoder().decode(TranslationRecord.self, from: await send(translationFollowupRequest(input, owner: owner)))
        guard input.validates(record, original: original) else { throw APIError.invalidResponse }
        return record
    }
    private func historyMutationRequest(id: String, method: String) throws -> URLRequest {
        guard !id.isEmpty, id != ".", id != "..",
              let encoded = id.addingPercentEncoding(withAllowedCharacters: CharacterSet.alphanumerics.union(CharacterSet(charactersIn: "-_~"))) else { throw APIError.invalidResponse }
        var result = try request(path: "v1/history", method: method)
        guard var components = URLComponents(url: result.url!, resolvingAgainstBaseURL: false) else { throw APIError.invalidResponse }
        components.percentEncodedPath += "/" + encoded
        guard let url = components.url else { throw APIError.invalidResponse }
        result.url = url
        return result
    }
    public func deleteHistoryRequest(id: String) throws -> URLRequest {
        try historyMutationRequest(id: id, method: "DELETE")
    }
    public func favoriteHistoryRequest(id: String, favorite: Bool) throws -> URLRequest {
        var result = try historyMutationRequest(id: id, method: "PATCH")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.httpBody = try JSONEncoder().encode(["favorite": favorite])
        return result
    }
    public func deleteHistory(id: String) async throws {
        _ = try await send(deleteHistoryRequest(id: id))
    }
    public func setHistoryFavorite(id: String, favorite: Bool) async throws -> TranslationRecord {
        let record = try APIJSON.decoder().decode(TranslationRecord.self, from: await send(favoriteHistoryRequest(id: id, favorite: favorite)))
        guard record.id == id, record.favorite == favorite else { throw APIError.invalidResponse }
        return record
    }
    public func ttsRequest(text: String) throws -> URLRequest {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { throw APIError.emptyText }
        var result = try request(path: "tts", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.setValue("audio/mpeg", forHTTPHeaderField: "Accept")
        result.httpBody = try JSONEncoder().encode(TTSBody(text: text))
        return result
    }
    public func translate(text: String, source: Language, instructions: String? = nil) async throws -> TranslationRecord {
        try APIJSON.decoder().decode(TranslationRecord.self, from: await send(translationRequest(text: text, source: source, instructions: instructions)))
    }
    public func history() async throws -> [TranslationRecord] {
        try APIJSON.decoder().decode(TranslationHistory.self, from: await send(historyRequest())).items.sorted { $0.createdAt > $1.createdAt }
    }
    public func audio(text: String) async throws -> Data {
        try await send(ttsRequest(text: text))
    }
    private func send(_ request: URLRequest) async throws -> Data {
        // The default transport refuses redirects and cancels its URLSession.
        let response = try await transport(request)
        let data = response.data
        guard (200..<300).contains(response.status) else { throw APIError.http(response.status) }
        if response.status == 204 { return data }
        guard !data.isEmpty else { throw APIError.invalidResponse }
        return data
    }
}
private struct ProviderAuthorize: Decodable {
    let authorizeURL: String
    enum CodingKeys: String, CodingKey { case authorizeURL = "authorize_url" }
}
private struct TTSBody: Encodable {
    let text: String
    let language = "de-DE"
    let voice = "alloy"
    let model = "gpt-4o-mini-tts"
    let format = "mp3"
    let speed = 1.0
}
public enum APIError: LocalizedError {
    case missingToken, emptyText, invalidResponse, http(Int)
    public var errorDescription: String? {
        switch self {
        case .missingToken: CoreL10n.text("api.token")
        case .emptyText: CoreL10n.text("api.empty")
        case .invalidResponse: CoreL10n.text("api.response")
        case .http(401), .http(403): CoreL10n.text("api.denied")
        case .http(let status): CoreL10n.text("api.http", status)
        }
    }
}

extension APIClient {
    private func sendSpoken(_ request: URLRequest) async throws -> Data {
        let response = try await transport(request)
        guard (200..<300).contains(response.status) else {
            if let value = try? JSONSerialization.jsonObject(with: response.data) as? [String: Any],
               let code = value["code"] as? String, code.hasPrefix("coach_spoken_") {
                throw SpokenAnswerServiceError(status: response.status, code: code)
            }
            throw APIError.http(response.status)
        }
        guard !response.data.isEmpty else { throw APIError.invalidResponse }
        return response.data
    }
    public func spokenConfiguration() async throws -> SpokenAnswerConfiguration {
        try JSONDecoder().decode(SpokenAnswerConfiguration.self, from: await sendSpoken(request(path: "v1/learning/coach/spoken", method: "GET")))
    }
    public func spokenRecord(id: String) async throws -> SpokenAnswerRecord {
        guard id.range(of: "^[A-Za-z0-9_-]{1,128}$", options: .regularExpression) != nil else { throw APIError.invalidResponse }
        var result = try request(path: "v1/learning/coach/spoken", method: "GET")
        var parts = URLComponents(url: result.url!, resolvingAgainstBaseURL: false)!
        parts.queryItems = [URLQueryItem(name: "id", value: id)]; result.url = parts.url
        return try JSONDecoder().decode(SpokenAnswerRecord.self, from: await sendSpoken(result))
    }
    public func spokenAction(_ action: String, id: String, owner: String, turnID: String = "", preview: String = "", revision: Int = 0) async throws -> SpokenAnswerRecord {
        var result = try request(path: "v1/learning/coach/spoken", method: "POST")
        result.setValue("application/json", forHTTPHeaderField: "Content-Type")
        result.httpBody = try JSONSerialization.data(withJSONObject: ["action": action, "request_id": id, "owner_id": owner, "turn_id": turnID, "preview": preview, "revision": revision])
        return try JSONDecoder().decode(SpokenAnswerRecord.self, from: await sendSpoken(result))
    }
    public func transcribeSpoken(id: String, owner: String, audio: Data) async throws -> SpokenAnswerRecord {
        guard !audio.isEmpty, audio.count <= 2 << 20,
              id.range(of: "^[A-Za-z0-9_-]{1,128}$", options: .regularExpression) != nil,
              !owner.contains(where: { $0.isNewline }) else { throw APIError.invalidResponse }
        var result = try request(path: "v1/learning/coach/spoken", method: "POST")
        result.timeoutInterval = 45
        let boundary = "KM003-" + UUID().uuidString
        result.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        var body = Data()
        func append(_ value: String) { body.append(Data(value.utf8)) }
        for (name, value) in [("request_id", id), ("owner_id", owner)] {
            append("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(name)\"\r\n\r\n\(value)\r\n")
        }
        append("--\(boundary)\r\nContent-Disposition: form-data; name=\"audio\"; filename=\"recording.wav\"\r\nContent-Type: audio/wav\r\n\r\n")
        body.append(audio)
        append("\r\n--\(boundary)--\r\n")
        result.httpBody = body
        return try JSONDecoder().decode(SpokenAnswerRecord.self, from: await sendSpoken(result))
    }
}
