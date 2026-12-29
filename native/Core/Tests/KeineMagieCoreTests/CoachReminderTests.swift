import Foundation
import XCTest
@testable import KeineMagieCore

final class CoachReminderTests: XCTestCase {
    let berlin = TimeZone(identifier: "Europe/Berlin")!

    func testLocalTimeAndCompletionAcrossRelaunch() throws {
        let now = try Date("2026-12-25T13:00:00Z", strategy: .iso8601)
        var plan = CoachReminder()
        XCTAssertTrue(plan.dates(now: now, timeZone: berlin).isEmpty)
        plan.enabled = true
        var days = plan.dates(now: now, timeZone: berlin)
        XCTAssertEqual(days.count, 30)
        XCTAssertEqual(days.first?.day, 25)
        XCTAssertEqual(days.last?.month, 1)
        XCTAssertTrue(days.allSatisfy { $0.hour == 18 && $0.minute == 0 && $0.timeZone == nil })
        plan.lastPractice = try Date("2026-12-24T23:15:00Z", strategy: .iso8601)
        let restored = try JSONDecoder().decode(CoachReminder.self, from: JSONEncoder().encode(plan))
        XCTAssertEqual(restored.token, plan.token)
        days = restored.dates(now: now, timeZone: berlin)
        XCTAssertEqual(days.first?.day, 26)
        XCTAssertEqual(restored.dates(now: now, timeZone: .gmt).first?.day, 25)
        plan.lastPractice = nil
        plan.minuteOfDay = 14 * 60
        XCTAssertEqual(plan.dates(now: now, timeZone: berlin).first?.day, 26)
        plan.minuteOfDay += 1
        XCTAssertEqual(plan.dates(now: now, timeZone: berlin).first?.minute, 1)
    }

    func testClockChangesKeepOneReminderPerDay() throws {
        var plan = CoachReminder()
        plan.enabled = true
        plan.minuteOfDay = 150
        let spring = plan.dates(now: try Date("2026-03-28T23:15:00Z", strategy: .iso8601), timeZone: berlin)
        XCTAssertEqual(spring.first?.hour, 3)
        XCTAssertEqual(spring.dropFirst().first?.hour, 2)
        let fall = plan.dates(now: try Date("2026-10-24T22:15:00Z", strategy: .iso8601), timeZone: berlin)
        XCTAssertEqual(fall.filter { $0.day == 25 && $0.month == 10 }.count, 1)
    }

    func testPracticeRequiresAnswer() throws {
        let raw = #"{"turns":[{"id":"one","text":"","state":"completed","assisted":false,"language":"de","kind":"cloze","attempt":{"id":"a","answer":"bin","outcome":"wrong","original_outcome":"wrong","assisted":false,"at":"2026-12-24T11:00:00.123Z","excluded":false,"assessment_state":"completed"}}],"observations":[],"model":"fixture"}"#
        func latest(_ source: String) throws -> Date? {
            try JSONDecoder().decode(CoachSnapshot.self, from: Data(source.utf8)).latestPractice
        }
        XCTAssertNotNil(try latest(raw))
        for (old, new) in [("wrong", "skipped"), ("cloze", "clarification"), ("bin", ""),
                            ("completed", "failed"), ("completed", "pending"), ("completed", "canceled")] {
            XCTAssertNil(try latest(raw.replacingOccurrences(of: old, with: new)))
        }
    }
}
