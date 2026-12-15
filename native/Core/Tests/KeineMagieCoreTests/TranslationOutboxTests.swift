import Foundation
import Testing
@testable import KeineMagieCore

@Test func onlyTheLinkedCompletedReceiptSuppressesRestoration() throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let store = TranslationOutboxStore(root: root)
    var box = TranslationOutbox(); box.draft = "Synthetic repeat"
    let id = try box.enqueue(direction: box.direction, instructions: nil)
    box.items[0].state = .completed
    try store.save(box, origin: "https://example.invalid", owner: "owner")
    let file = try #require(FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: nil).first)
    var journal = try #require(JSONSerialization.jsonObject(with: Data(contentsOf: file)) as? [String: Any])
    // Legacy journals cannot distinguish retyped drafts from completed sources.
    for receipt in [nil, UUID(), id] {
        journal["draftOrigin"] = receipt.map { ["submission": ["id": $0.uuidString]] }
        try JSONSerialization.data(withJSONObject: journal).write(to: file)
        let restored = try store.load(origin: "https://example.invalid", owner: "owner")
        #expect(restored.draft == (receipt == id ? "" : "Synthetic repeat"))
        #expect(restored.items.first?.id == id)
    }
}

@Test func outboxLeaseRejectsInvalidatedAndOlderSnapshots() throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let store = TranslationOutboxStore(root:root), lease = TranslationOutboxLease()
    var newest = TranslationOutbox(); newest.draft = "newest"
    try store.save(newest,origin:"https://lease.invalid",owner:"owner",lease:lease,revision:2)
    var older = TranslationOutbox(); older.draft = "old"
    try store.save(older,origin:"https://lease.invalid",owner:"owner",lease:lease,revision:1)
    #expect(try store.load(origin:"https://lease.invalid",owner:"owner").draft == "newest")
    lease.invalidate()
    try store.remove(origin:"https://lease.invalid",owner:"owner")
    #expect(throws:CancellationError.self) { try store.save(older,origin:"https://lease.invalid",owner:"owner",lease:lease,revision:3) }
    #expect(try store.load(origin:"https://lease.invalid",owner:"owner").draft.isEmpty)
}

@Test func outboxCoalescesNonAdjacentAndUncertainSnapshots() throws {
    var value = TranslationOutbox(); value.draft = "one"
    let first = try value.enqueue(direction: .russianToGerman, instructions: nil)
    value.draft = "two"; try value.enqueue(direction: .russianToGerman, instructions: nil)
    value.draft = "one"
    #expect(try value.enqueue(direction: .russianToGerman, instructions: nil) == first)
    value.items[0].state = .needsDecision
    #expect(try value.enqueue(direction: .russianToGerman, instructions: nil) == first)
    #expect(value.items.count == 2)
}

@Test func outboxLogoutDeniesRestoreOfResidualFile() throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let store = TranslationOutboxStore(root: root)
    var value = TranslationOutbox(); value.draft = "private"; try value.enqueue(direction: .russianToGerman, instructions: nil)
    try store.save(value, origin: "https://logout.invalid", owner: "alice")
    let file = try #require(FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: nil).first)
    let residual = try Data(contentsOf: file)
    try store.remove(origin: "https://logout.invalid", owner: "alice")
    try residual.write(to: file) // simulate a surviving old file after purge failure
    #expect(try store.load(origin: "https://logout.invalid", owner: "alice").items.isEmpty)
}

@Test func outboxPersistsExactImmutableSnapshotAndRecoversSending() throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let store = TranslationOutboxStore(root: root)
    var value = TranslationOutbox()
    value.draft = "  Привет 👩🏽‍💻 e\u{301}\n"
    let id = try value.enqueue(direction: .russianToGerman, instructions: "exact style")
    value.items[0].state = .sending
    try store.save(value, origin: "https://a.invalid", owner: "alice")
    value.draft = "new draft"
    let restored = try store.load(origin: "https://a.invalid", owner: "alice")
    #expect(restored.items.first?.id == id)
    #expect(restored.items.first?.text == "  Привет 👩🏽‍💻 e\u{301}\n")
    #expect(restored.items.first?.state == .needsDecision)
    #expect(try store.load(origin: "https://a.invalid", owner: "bob").items.isEmpty)
    #expect(try store.load(origin: "https://b.invalid", owner: "alice").items.isEmpty)
    #expect(try store.load(origin: "https://a.invalid", owner: nil).items.isEmpty)
}
