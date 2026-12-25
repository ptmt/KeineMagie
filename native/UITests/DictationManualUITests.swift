import XCTest
import UIKit

/// Actual loopback Go handler and cached generated PCM. Provider transport alone
/// is synthetic; this is not a live-account or speech-quality acceptance test.
final class DictationManualUITests:XCTestCase {
    @MainActor private func launch(locale:String="en", large:Bool=false, titlePrefix:String="Manual", theme:String?=nil, source:String="Die kleine Katze schläft, weil sie sehr müde ist. Der Hund wartet.") throws -> XCUIApplication {
        let path=ProcessInfo.processInfo.environment["KM_DICTATION_NATIVE_FIXTURE_PATH"] ?? "/Users/tinyserve/.hermes/cache/scratch/dictation-acceptance-resume/fixture.json"
        let config=try JSONDecoder().decode([String:String].self,from:Data(contentsOf:URL(fileURLWithPath:path)))
        let app=XCUIApplication()
        app.launchEnvironment["KM_SIMULATOR_SESSION_FIXTURE"]="dictation-local"
        app.launchEnvironment["KM_DICTATION_FIXTURE_TOKEN"]=config["native"]
        app.launchEnvironment["KM_SIMULATOR_CACHE_NAMESPACE"]=UUID().uuidString
        app.launchEnvironment["KM_DICTATION_CLOCK_PROBE"]="1"
        if let theme {app.launchEnvironment["KM_DICTATION_UI_APPEARANCE"]=theme}
        app.launchArguments=["-AppleLanguages","(\(locale))","-AppleLocale",locale]
        if large {app.launchArguments += ["-UIPreferredContentSizeCategoryName","UICTContentSizeCategoryAccessibilityXXXL"]}
        app.launch()
        XCTAssertTrue(app.wait(for:.runningForeground,timeout:10))
        // Finish the system launch zoom before converting AX coordinates to taps.
        // Failure recordings showed scaled touch coordinates outside the tab.
        sleep(2)
        let tab=["en":"Dictation","de":"Diktat","ru":"Диктант","es":"Dictado","fr":"Dictée"][locale]!
        XCTAssertTrue(app.textViews["translator-input"].waitForExistence(timeout:10))
        XCTAssertTrue(app.tabBars.buttons[tab].waitForExistence(timeout:10))
        // XCTest's default large-text hit point was y=792, above the actual
        // tab button's y=795 boundary. Use the observed button's center.
        app.tabBars.buttons[tab].coordinate(withNormalizedOffset:CGVector(dx:0.5,dy:0.5)).tap()
        XCTAssertTrue(app.buttons["dictation-add"].waitForExistence(timeout:10))
        app.buttons["dictation-add"].tap()
        let title=app.textFields["dictation-title"];XCTAssertTrue(title.waitForExistence(timeout:5));title.tap();title.typeText(titlePrefix+" "+UUID().uuidString.prefix(5))
        let original=app.textViews["dictation-original"];original.tap();original.typeText(source)
        app.buttons["dictation-create"].tap()
        app.startWritingDictation()
        XCTAssertTrue(app.descendants(matching:.any).matching(identifier:"dictation-pacing-timeline").firstMatch.waitForExistence(timeout:10))
        return app
    }
    @MainActor private func wait(_ element:XCUIElement,_ predicate:String,timeout:Double=15) {
        XCTAssertEqual(XCTWaiter.wait(for:[XCTNSPredicateExpectation(predicate:NSPredicate(format:predicate),object:element)],timeout:timeout),.completed)
    }
    @MainActor private func visible(_ app:XCUIApplication,_ element:XCUIElement) {
        // AX hittability includes thin/offscreen portions behind the glass player.
        // Require the complete target inside content before synthesizing a tap.
        func bounds() -> (CGFloat,CGFloat) {
            let top=app.navigationBars.firstMatch.frame.maxY+2
            var bottom=app.tabBars.firstMatch.exists ? app.tabBars.firstMatch.frame.minY-8 : app.frame.maxY-8
            let player=app.otherElements["dictation-player"]
            if player.exists {bottom=min(bottom,player.frame.minY-8)}
            if app.keyboards.firstMatch.exists {bottom=min(bottom,app.keyboards.firstMatch.frame.minY-2)}
            return (top,bottom)
        }
        for _ in 0..<12 {
            let (top,bottom)=bounds()
            if element.exists && element.isHittable && element.frame.minY >= top && element.frame.maxY <= bottom {return}
            let downward=element.exists && element.frame.minY < top
            if downward {app.scrollViews.firstMatch.swipeDown()}
            else {app.scrollViews.firstMatch.swipeUp()}
        }
        let (top,bottom)=bounds()
        XCTAssertTrue(element.isHittable)
        XCTAssertGreaterThanOrEqual(element.frame.minY,top)
        XCTAssertLessThanOrEqual(element.frame.maxY,bottom)
    }
    @MainActor private func shot(_ app:XCUIApplication,_ name:String) {
        XCTAssertFalse(app.buttons["Show timeline"].exists)
        XCTAssertFalse(app.buttons["dictation-extra-replay"].exists)
        let buttons=app.buttons.allElementsBoundByIndex.filter { $0.isHittable }.map { "\($0.identifier)|\($0.label)|\($0.frame)" }
        let inventory=XCTAttachment(string:buttons.joined(separator:"\n"));inventory.name=name+"-buttons-\(buttons.count)";inventory.lifetime = .keepAlways;add(inventory)
        let a=XCTAttachment(screenshot:app.screenshot());a.name=name;a.lifetime = .keepAlways;add(a)
    }
    @MainActor private func readableTransport(_ app:XCUIApplication,_ button:XCUIElement) throws {
        let image=try XCTUnwrap(app.screenshot().image.cgImage)
        let scale=CGFloat(image.width)/app.frame.width
        let inner=button.frame.insetBy(dx:button.frame.width*0.35,dy:button.frame.height*0.25)
        let pixels=CGRect(x:inner.minX*scale,y:inner.minY*scale,width:inner.width*scale,height:inner.height*scale)
        let crop=try XCTUnwrap(image.cropping(to:pixels))
        let context=try XCTUnwrap(CGContext(data:nil,width:crop.width,height:crop.height,bitsPerComponent:8,bytesPerRow:crop.width*4,space:CGColorSpaceCreateDeviceRGB(),bitmapInfo:CGImageAlphaInfo.premultipliedLast.rawValue))
        context.draw(crop,in:CGRect(x:0,y:0,width:crop.width,height:crop.height))
        let data=try XCTUnwrap(context.data).assumingMemoryBound(to:UInt8.self)
        var darkest=255,lightest=0
        for offset in stride(from:0,to:crop.width*crop.height*4,by:4) {
            let light=(Int(data[offset])+Int(data[offset+1])+Int(data[offset+2]))/3
            darkest=min(darkest,light);lightest=max(lightest,light)
        }
        XCTAssertGreaterThan(lightest-darkest,100,"Next label must contrast with its real rendered button, not only exist in AX")
    }
    @MainActor func testOptionsRemainLargeAcrossSelectionAndPlayback() throws {
        continueAfterFailure = false
        let app = try launch(titlePrefix:"GlobalOptions", theme:ProcessInfo.processInfo.environment["KM_COMPACT_THEME"] ?? "Light")
        defer { app.terminate() }
        app.buttons["dictation-menu"].tap()
        let before = XCTAttachment(screenshot:app.screenshot());before.name="options-before-or-after";before.lifetime = .keepAlways;add(before)
        let close=app.buttons["dictation-options-close"]
        XCTAssertTrue(close.waitForExistence(timeout:3),"Options must be a persistent native sheet with explicit Close, not a transient menu")
        XCTAssertLessThan(app.navigationBars["More options"].frame.minY,app.frame.height * 0.2,"Options must open at the large detent")
        XCTAssertFalse(app.tabBars.firstMatch.isHittable)
        let repeats=app.segmentedControls["dictation-pacing-repeats"]
        XCTAssertTrue(repeats.buttons["3×"].isSelected,"New unset attempts default to three readings")
        repeats.buttons["2×"].tap()
        wait(repeats.buttons["2×"],"selected == true")
        XCTAssertTrue(close.exists,"Pacing response must not dismiss options")
        close.tap()
        app.buttons["dictation-menu"].tap()
        XCTAssertTrue(repeats.buttons["2×"].isSelected,"Explicit two survives close/reopen")
        close.tap()
        let transport=app.buttons["dictation-manual-transport"]
        wait(transport,"label == 'Prepare audio' AND enabled == true")
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        transport.tap();wait(transport,"label == 'Stop' AND enabled == true")
        app.buttons["dictation-menu"].tap()
        XCTAssertTrue(close.waitForExistence(timeout:3))
        let speed=app.segmentedControls["dictation-options-speed"]
        speed.buttons["1.25×"].tap()
        XCTAssertTrue(close.exists)
        sleep(18)
        XCTAssertTrue(close.exists,"Options must survive actual audio ending and transition to writing wait")
        XCTAssertFalse(app.staticTexts["dictation-revealed"].exists)
        let after=XCTAttachment(screenshot:app.screenshot());after.name="options-after-media-ended";after.lifetime = .keepAlways;add(after)
        close.tap();wait(transport,"label == 'Next' AND enabled == true")
        XCTAssertFalse(app.otherElements["dictation-player"].exists,"No duplicate root player host on detail")
        transport.tap();wait(transport,"label == 'Stop' AND enabled == true")
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 1 of 4"].exists,"Opening options and changing speed do not spend a start")
        app.buttons["dictation-menu"].tap()
        let newAttempt=app.buttons["New attempt"]
        for _ in 0..<8 {
            if newAttempt.exists && newAttempt.isHittable && newAttempt.frame.maxY < app.frame.maxY-20 {break}
            app.collectionViews.firstMatch.swipeUp()
        }
        XCTAssertTrue(newAttempt.isHittable);newAttempt.tap()
        // A new attempt reuses the source's cached audio. Wait for its fresh
        // allowance first: the old stopped attempt also has a Play button.
        wait(app.staticTexts["Whole-text starts: 0 of 4"],"exists == true")
        wait(transport,"label == 'Play' AND enabled == true")
        XCTAssertFalse(close.exists)
        app.buttons["dictation-menu"].tap()
        XCTAssertTrue(repeats.buttons["3×"].isSelected,"New attempt uses three without rewriting the source attempt's explicit two")
        close.tap()
    }
    @MainActor func testOptionsDraftDismissalConfirmationsAndRestoration() throws {
        continueAfterFailure = false
        let theme=ProcessInfo.processInfo.environment["KM_COMPACT_THEME"] ?? "Light"
        let app=try launch(large:true,titlePrefix:"OptionsDraft",theme:theme,source:"Die Katze schläft.")
        defer {app.terminate()}
        let title=app.navigationBars.firstMatch.identifier
        let draft=app.textFields["dictation-draft"]
        visible(app,draft);draft.tap();draft.typeText("Mein Entwurf.")
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout:5))
        XCTAssertLessThanOrEqual(draft.frame.maxY,app.keyboards.firstMatch.frame.minY)
        app.buttons["dictation-menu"].tap()
        let close=app.buttons["dictation-options-close"]
        XCTAssertTrue(close.waitForExistence(timeout:5))
        XCTAssertGreaterThanOrEqual(close.frame.height,44)
        func capture(_ name:String) {
            let a=XCTAttachment(screenshot:app.screenshot());a.name=name+"-"+theme;a.lifetime = .keepAlways;add(a)
        }
        func sheetVisible(_ element:XCUIElement) {
            for _ in 0..<12 {
                if element.exists && element.isHittable && element.frame.minY >= close.frame.maxY && element.frame.maxY <= app.frame.maxY-20 {break}
                app.collectionViews.firstMatch.swipeUp()
            }
            XCTAssertTrue(element.isHittable)
            XCTAssertGreaterThanOrEqual(element.frame.minX,0)
            XCTAssertLessThanOrEqual(element.frame.maxX,app.frame.maxX)
            XCTAssertGreaterThanOrEqual(element.frame.minY,close.frame.maxY)
            XCTAssertLessThanOrEqual(element.frame.maxY,app.frame.maxY-20)
        }
        func cancelConfirmation() {
            let dialog=app.sheets.firstMatch
            XCTAssertTrue(dialog.waitForExistence(timeout:5))
            let cancel=app.buttons["Cancel"]
            if cancel.exists { cancel.tap() }
            else {
                // Native popover adaptations omit the Cancel row; outside tap is cancellation.
                XCTAssertGreaterThan(dialog.frame.minX,8)
                app.coordinate(withNormalizedOffset:.zero).withOffset(CGVector(dx:8,dy:dialog.frame.midY)).tap()
            }
            wait(dialog,"exists == false")
        }
        capture("options-large-top")
        let repeats=app.segmentedControls["dictation-pacing-repeats"]
        sheetVisible(repeats)
        XCTAssertTrue(repeats.buttons["3×"].isSelected)
        repeats.buttons["2×"].tap();wait(repeats.buttons["2×"],"selected == true")
        capture("options-large-repeats")
        close.tap()
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.buttons["dictation-menu"].tap()
        XCTAssertTrue(close.waitForExistence(timeout:5))
        sleep(1) // Complete native sheet presentation before a drag gesture.
        // Native drag-to-dismiss keeps edits; it is not an implicit cancel/reset.
        // Pull the native Form from its top content. On SE the near-status-bar
        // grabber starts Notification Center; the title label does not pan.
        let form=app.collectionViews.firstMatch
        XCTAssertTrue(form.exists)
        let handle=form.coordinate(withNormalizedOffset:CGVector(dx:0.5,dy:0.15))
        handle.press(forDuration:0.1,thenDragTo:app.coordinate(withNormalizedOffset:CGVector(dx:0.5,dy:0.95)))
        capture("options-after-drag")
        wait(close,"exists == false")
        app.buttons["dictation-menu"].tap()
        let reveal=app.buttons["dictation-reveal"];sheetVisible(reveal);capture("options-large-assistance")
        reveal.tap()
        cancelConfirmation()
        XCTAssertFalse(app.staticTexts["dictation-revealed"].exists)
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.buttons["dictation-menu"].tap()
        let deletion=app.buttons["Delete attempt"];sheetVisible(deletion);capture("options-large-actions")
        deletion.tap();cancelConfirmation()
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.navigationBars.buttons.firstMatch.tap()
        let row=app.buttons.matching(identifier:"dictation-row").matching(NSPredicate(format:"label CONTAINS %@",title)).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout:5));row.tap()
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.buttons["dictation-menu"].tap();sheetVisible(repeats)
        XCTAssertTrue(repeats.buttons["2×"].isSelected)
        close.tap();app.terminate();app.launch();XCTAssertTrue(app.wait(for:.runningForeground,timeout:10));sleep(2);app.tabBars.buttons["Dictation"].coordinate(withNormalizedOffset:CGVector(dx:0.5,dy:0.5)).tap()
        XCTAssertTrue(row.waitForExistence(timeout:10));row.tap()
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.buttons["dictation-menu"].tap();sheetVisible(repeats)
        XCTAssertTrue(repeats.buttons["2×"].isSelected,"Saved two survives cold launch")
        sheetVisible(reveal);reveal.tap()
        let confirm=app.buttons["Show original"];XCTAssertTrue(confirm.waitForExistence(timeout:5));confirm.tap()
        XCTAssertTrue(app.staticTexts["dictation-revealed"].waitForExistence(timeout:10))
        XCTAssertEqual(draft.value as? String,"Mein Entwurf.")
        app.buttons["dictation-menu"].tap();sheetVisible(deletion);deletion.tap()
        XCTAssertTrue(deletion.waitForExistence(timeout:5));deletion.tap()
        wait(app.buttons["dictation-add"],"exists == true")
        XCTAssertFalse(row.exists)
    }
    @MainActor func testDeleteActivelyPlayingAttemptFromLibrary() throws {
        continueAfterFailure = false
        let app = try launch(titlePrefix:"GlobalDelete")
        defer { app.terminate() }
        let transport = app.buttons["dictation-manual-transport"]
        transport.tap(); wait(transport,"label == 'Play' AND enabled == true")
        transport.tap()
        wait(transport,"label == 'Stop' AND enabled == true")
        let player = app.buttons["dictation-player-open"]
        let title = app.navigationBars.firstMatch.identifier
        app.navigationBars.buttons.element(boundBy:0).tap()
        wait(player,"value == 'Playing'")
        let row = app.buttons.matching(identifier:"dictation-row").matching(NSPredicate(format:"label CONTAINS %@", "GlobalDelete")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout:5))
        XCTAssertEqual(player.value as? String,"Playing")
        row.swipeLeft();app.buttons["dictation-swipe-delete"].firstMatch.tap()
        app.buttons["Delete attempt"].tap()
        wait(row,"exists == false",timeout:10)
        XCTAssertFalse(player.exists,"Deleted attempt must not retain the global audio player")
        sleep(3)
        XCTAssertFalse(player.exists,"Late playback/release callbacks cannot resurrect deleted work")
        shot(app,"active-audio-deleted-"+title)
        app.terminate();app.launch();app.tabBars.buttons["Dictation"].tap()
        XCTAssertTrue(app.buttons["dictation-add"].waitForExistence(timeout:10))
        XCTAssertFalse(row.exists)
        XCTAssertFalse(player.exists)
    }
    @MainActor func testCompactFragmentsGeometry() throws {
        continueAfterFailure = false
        let app = try launch(titlePrefix:"Compact", theme:ProcessInfo.processInfo.environment["KM_COMPACT_THEME"], source:"Die kleine Katze schläft, weil sie sehr müde ist. Der Hund wartet. Heute lesen wir. Morgen gehen wir. Danach essen wir. Später ruhen wir. Dann kommt Anna. Jetzt trinken wir. Am Abend schlafen wir.")
        app.expandListeningPlan()
        app.buttons["dictation-sentence-1"].tap()
        defer { app.terminate() }
        shot(app,"compact-fragments-preview")
        XCTAssertFalse(app.staticTexts["Fragment 2.1"].exists,"A singleton must merge into its sentence, not add a child row")
        for n in 1...9 { XCTAssertTrue(app.staticTexts["Sentence \(n)"].exists) }
        let first=app.staticTexts["1.1"], second=app.staticTexts["1.2"]
        XCTAssertTrue(first.exists); XCTAssertTrue(second.exists)
        XCTAssertEqual(first.frame.midY,second.frame.midY,accuracy:2,"Two fragments share a line")
        XCTAssertGreaterThan(second.frame.minX,first.frame.maxX)
        XCTAssertTrue(app.staticTexts["Whole text first"].exists)
        XCTAssertTrue(app.staticTexts["Optional final reading"].exists)
    }
    @MainActor func testCompactManyFragmentsWrap() throws {
        continueAfterFailure = false
        let env=ProcessInfo.processInfo.environment
        let locale=env["KM_COMPACT_LOCALE"] ?? "en"
        let large=env["KM_COMPACT_LARGE"] == "1"
        let app=try launch(locale:locale,large:large,titlePrefix:"CompactMany",theme:env["KM_COMPACT_THEME"],source:"Heute lesen wir; morgen gehen wir; danach essen wir; später ruhen wir; dann kommt Anna; jetzt trinken wir; am Abend schlafen wir; am Morgen laufen wir. Der Hund wartet. Heute lesen wir. Morgen gehen wir. Danach essen wir. Später ruhen wir. Dann kommt Anna. Jetzt trinken wir. Am Abend schlafen wir.")
        app.expandListeningPlan()
        app.buttons["dictation-sentence-1"].tap()
        defer {app.terminate()}
        let first=app.staticTexts["1.1"]
        for n in 1...8 {
            let marker=app.staticTexts["1.\(n)"]
            XCTAssertTrue(marker.exists,"Actual fragment \(n) retained, not repetition count")
            XCTAssertGreaterThan(marker.frame.width,0)
            XCTAssertGreaterThanOrEqual(marker.frame.minX,0)
            XCTAssertLessThanOrEqual(marker.frame.maxX,app.frame.maxX)
        }
        XCTAssertGreaterThan(app.staticTexts["1.8"].frame.minY,first.frame.minY,"Eight fragments wrap instead of clipping")
        XCTAssertFalse(app.staticTexts["Fragment 2.1"].exists)
        XCTAssertFalse(app.staticTexts["Heute lesen wir;"].exists,"No original before reveal")
        let sentence=["en":"Sentence","ru":"Предложение","de":"Satz"][locale]!
        for n in 1...9 {XCTAssertTrue(app.staticTexts["\(sentence) \(n)"].exists)}
        shot(app,"compact-many-\(locale)-\(large ? "AX" : "normal")-\(env["KM_COMPACT_THEME"] ?? "system")")
        visible(app,app.staticTexts["\(sentence) 9"])
        shot(app,"compact-many-final-sentence")
    }
    @MainActor func testCompactSingletonPartialStopKeepsProgress() throws {
        continueAfterFailure = false
        let app=try launch(titlePrefix:"TimelinePartial",source:"Der Hund wartet. Die Katze schläft.")
        app.expandListeningPlan()
        defer {app.terminate()}
        let transport=app.buttons["dictation-manual-transport"]
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        transport.tap();wait(transport,"label == 'Next' AND enabled == true")
        transport.tap()
        let gap=app.staticTexts.containing(NSPredicate(format:"label CONTAINS %@","Gap before repeat")).firstMatch
        XCTAssertTrue(gap.waitForExistence(timeout:15))
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        let row=app.descendants(matching:.any).matching(identifier:"dictation-timeline-step-1").firstMatch
        let value=row.value as? String ?? ""
        XCTAssertTrue(value.contains("Fragment 1.1"),value)
        XCTAssertTrue(value.contains("Upcoming"),value)
        XCTAssertTrue(value.contains("Played through: 1 of 3"),value)
        XCTAssertTrue(app.staticTexts["Sentence 1"].exists)
        XCTAssertFalse(app.staticTexts["Fragment 1.1"].exists)
        shot(app,"compact-singleton-partial-stopped")
    }
    @MainActor func testEntirePlanBeforeAndAfterMiddlePlayback() throws {
        continueAfterFailure = false
        let app=try launch(titlePrefix:"FullTimeline",source:"Heute bleiben wir zu Hause. Morgen gehen wir spazieren. Danach besuchen wir Freunde. Am Abend lesen wir. Später trinken wir Tee. Zum Schluss schlafen wir.")
        app.expandListeningPlan()
        defer { app.terminate() }
        func fullPlan() {
            for n in 1...6 { XCTAssertTrue(app.staticTexts["Sentence \(n)"].exists,"Full plan must retain fragment \(n) before and after current") }
            XCTAssertTrue(app.staticTexts["Whole text first"].exists)
            XCTAssertTrue(app.staticTexts["Optional final reading"].exists)
        }
        fullPlan()
        let transport=app.buttons["dictation-manual-transport"]
        visible(app,transport);transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        transport.tap();wait(transport,"label == 'Next' AND enabled == true")
        for _ in 0..<2 { transport.tap();wait(transport,"label == 'Next' AND enabled == true",timeout:25);fullPlan() }
        transport.tap();wait(transport,"label == 'Stop' AND enabled == true");fullPlan()
        visible(app,app.staticTexts["Sentence 3"]);shot(app,"native-full-timeline-middle")
        wait(transport,"label == 'Next' AND enabled == true",timeout:25);fullPlan()
        visible(app,app.staticTexts["Sentence 6"]);shot(app,"native-full-timeline-future")
    }
    @MainActor func testManualNextExtraReplayAndProgressiveHybrid() throws {
        let app=try launch(titlePrefix:"Timeline")
        app.expandListeningPlan()
        app.buttons["dictation-sentence-1"].tap()
        let transport=app.buttons["dictation-manual-transport"]
        XCTAssertTrue(transport.waitForExistence(timeout:5))
        XCTAssertEqual(transport.label,"Prepare audio")
        XCTAssertFalse(app.descendants(matching:.any).matching(identifier:"dictation-rules").firstMatch.exists)
        XCTAssertFalse(app.buttons["Show timeline"].exists)
        XCTAssertTrue(app.staticTexts["Sentence 1"].exists)
        XCTAssertTrue(app.staticTexts["1.1"].exists)
        XCTAssertTrue(app.staticTexts["1.2"].exists)
        XCTAssertTrue(app.staticTexts["Sentence 2"].exists)
        XCTAssertFalse(app.staticTexts["Fragment 2.1"].exists)
        XCTAssertFalse(app.segmentedControls["dictation-pacing-repeats"].exists)
        app.buttons["dictation-menu"].tap()
        let repeats=app.segmentedControls["dictation-pacing-repeats"]
        repeats.buttons["2×"].tap();wait(repeats,"enabled == true")
        repeats.buttons["3×"].tap();wait(repeats,"enabled == true")
        app.switches["dictation-pacing-long"].tap()
        app.buttons["dictation-options-close"].tap()
        wait(transport,"enabled == true")
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        transport.tap();wait(transport,"label == 'Stop' AND enabled == true")
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        shot(app,"native-compact-playing")
        wait(transport,"label == 'Next' AND enabled == true")
        sleep(2);XCTAssertEqual(transport.label,"Next","Introduction must not auto-next")
        XCTAssertTrue(app.staticTexts["Whole text first"].exists,"Writing wait belongs to the stage actually heard")
        XCTAssertTrue(app.staticTexts["1.1"].exists)
        try readableTransport(app,transport)
        shot(app,"native-manual-introduction-next")
        transport.tap()
        let gap=app.staticTexts.containing(NSPredicate(format:"label CONTAINS %@","Gap before repeat")).firstMatch
        XCTAssertTrue(gap.waitForExistence(timeout:15))
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        shot(app,"native-compact-gap")
        wait(transport,"label == 'Next' AND enabled == true",timeout:35)
        sleep(2);XCTAssertEqual(transport.label,"Next","Fragment completion must not auto-next")
        XCTAssertTrue(app.staticTexts["1.1"].exists)
        XCTAssertTrue(app.staticTexts["Sentence 2"].exists)
        try readableTransport(app,transport)
        XCTAssertLessThanOrEqual(app.buttons["dictation-check"].frame.maxY, app.tabBars.firstMatch.frame.minY, "Compact first viewport must keep Check above native tabs without hiding the timeline")
        shot(app,"native-manual-fragment-next")
        app.buttons["dictation-menu"].tap()
        let replay=app.buttons["dictation-extra-replay"];XCTAssertTrue(replay.waitForExistence(timeout:5));replay.tap()
        wait(transport,"label == 'Next' AND enabled == true")
        let draft=app.textFields["dictation-draft"];visible(app,draft);draft.tap();draft.typeText("Die Katze schläft.")
        let check=app.buttons["dictation-check"];visible(app,check);wait(check,"enabled == true");check.tap()
        let state=app.staticTexts["dictation-assessment-state"]
        XCTAssertTrue(state.waitForExistence(timeout:10));visible(app,state)
        XCTAssertTrue(state.label.contains("Preparing explanation"),state.label)
        shot(app,"native-manual-hybrid-pending")
        wait(state,"label == 'AI explanation of the saved comparison'",timeout:15)
        let explanation=app.staticTexts["Synthetic explanation for native testing. The source remains unchanged."]
        XCTAssertTrue(explanation.exists)
        visible(app,explanation)
        shot(app,"native-manual-hybrid-completed")
        app.terminate()
    }
    @MainActor func testOptionalFinalWholeReadingEndToEnd() throws {
        continueAfterFailure = false
        let app = try launch(titlePrefix:"FinalWhole")
        defer { app.terminate() }
        let transport = app.buttons["dictation-manual-transport"]
        wait(transport,"label == 'Prepare audio' AND enabled == true")
        transport.tap(); wait(transport,"label == 'Play' AND enabled == true")
        transport.tap(); wait(transport,"label == 'Next' AND enabled == true")
        // Three actual fragments, two planned readings each, default 3-second gaps.
        for fragment in 0..<3 {
            transport.tap()
            wait(transport,"label == 'Stop' AND enabled == true")
            wait(transport,fragment == 2 ? "label == 'Optional final reading' AND enabled == true" : "label == 'Next' AND enabled == true",timeout:25)
        }
        XCTAssertTrue(app.staticTexts["Optional final reading"].exists)
        XCTAssertTrue(app.staticTexts["Whole-text starts: 1 of 4"].exists)
        sleep(2)
        XCTAssertEqual(transport.label,"Optional final reading","Final whole reading must await explicit activation")
        transport.tap()
        wait(transport,"label == 'Optional final reading' AND enabled == false",timeout:25)
        XCTAssertTrue(app.staticTexts["Whole-text starts: 2 of 4"].exists)
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        shot(app,"native-optional-final-whole-ended")
        let draft = app.textFields["dictation-draft"]
        visible(app,draft); draft.tap(); draft.typeText("Die kleine Katze schläft, weil sie sehr müde ist. Der Hund wartet.")
        app.buttons["dictation-menu"].tap()
        app.switches["dictation-complete"].tap()
        app.buttons["dictation-options-close"].tap()
        let check = app.buttons["dictation-check"]
        visible(app,check); wait(check,"enabled == true"); check.tap()
        let state = app.staticTexts["dictation-assessment-state"]
        XCTAssertTrue(state.waitForExistence(timeout:10))
        wait(state,"label == 'AI explanation of the saved comparison'",timeout:20)
        shot(app,"native-optional-final-whole-checked")
    }
    @MainActor func testTransportContrastInLightAndDark() throws {
        for theme in ["Light","Dark"] {
            let app=try launch(titlePrefix:"Contrast",theme:theme)
            let transport=app.buttons["dictation-manual-transport"]
            wait(transport,"label == 'Prepare audio' AND enabled == true")
            try readableTransport(app,transport)
            transport.tap();wait(transport,"label == 'Play' AND enabled == true")
            try readableTransport(app,transport)
            transport.tap();wait(transport,"label == 'Next' AND enabled == true")
            try readableTransport(app,transport)
            shot(app,"native-transport-contrast-"+theme.lowercased())
            app.buttons["dictation-menu"].tap()
            app.buttons["Whole text"].tap()
            app.buttons["dictation-options-close"].tap()
            wait(transport,"label == 'Play' AND enabled == true")
            for count in 2...4 {
                transport.tap()
                wait(app.staticTexts["Whole-text starts: \(count) of 4"],"exists == true")
                wait(transport,"label == 'Play'")
            }
            wait(transport,"enabled == false")
            transport.coordinate(withNormalizedOffset:CGVector(dx:0.5,dy:0.5)).tap()
            XCTAssertFalse(transport.isEnabled,"Exhausted transport must remain disabled")
            XCTAssertTrue(app.staticTexts["Whole-text starts: 4 of 4"].exists)
            shot(app,"native-transport-disabled-"+theme.lowercased())
            app.terminate()
        }
    }
    @MainActor func testFiveLocaleManualSurfaceAndUnknownSpend() throws {
        for locale in ["en","de","ru","es","fr"] {
            let app=try launch(locale:locale)
            XCTAssertTrue(app.buttons["dictation-manual-transport"].isEnabled)
            XCTAssertFalse(app.staticTexts["pacing.hint"].exists)
            XCTAssertFalse(app.staticTexts["assessment.finished"].exists)
            shot(app,"native-manual-"+locale)
            app.navigationBars.buttons.firstMatch.tap()
            let footer=app.descendants(matching:.any).matching(identifier:"dictation-speech-spend").firstMatch
            for _ in 0..<8 {if footer.exists && footer.isHittable {break};app.swipeUp()}
            XCTAssertTrue(footer.exists)
            let unknown=["en":"No data","de":"Keine Daten","ru":"Нет данных","es":"Sin datos","fr":"Pas de données"][locale]!
            XCTAssertTrue(app.staticTexts.containing(NSPredicate(format:"label CONTAINS %@",unknown)).firstMatch.exists)
            shot(app,"native-spend-"+locale)
            app.terminate()
        }
    }
    @MainActor func testHybridFailurePreservesComparisonAndGetRecovery() throws {
        let app=try launch()
        let draft=app.textFields["dictation-draft"];visible(app,draft);draft.tap();draft.typeText("Fehler Katze.")
        let check=app.buttons["dictation-check"];visible(app,check);wait(check,"enabled == true");check.tap()
        let state=app.staticTexts["dictation-assessment-state"];XCTAssertTrue(state.waitForExistence(timeout:10));visible(app,state)
        wait(state,"label == 'Explanation unavailable.'")
        XCTAssertTrue(app.staticTexts["Your answer and comparison are saved. This is not a language error. No automatic new AI request."].exists)
        let recover=app.buttons["Get saved result"];visible(app,recover);recover.tap()
        wait(state,"label == 'Explanation unavailable.'")
        shot(app,"native-manual-hybrid-failed-recovered");app.terminate()
    }

    @MainActor func testPendingCancellationRetainsComparisonAfterLateProvider() throws {
        let app=try launch()
        let draft=app.textFields["dictation-draft"];visible(app,draft);draft.tap();draft.typeText("Cancel Katze.")
        let check=app.buttons["dictation-check"];visible(app,check);wait(check,"enabled == true");check.tap()
        let state=app.staticTexts["dictation-assessment-state"]
        XCTAssertTrue(state.waitForExistence(timeout:10));visible(app,state)
        XCTAssertTrue(state.label.contains("Preparing explanation"))
        let cancel=app.buttons["Cancel"];visible(app,cancel);cancel.tap()
        wait(state,"label == 'Explanation canceled. Comparison remains saved.'")
        sleep(9);XCTAssertEqual(state.label,"Explanation canceled. Comparison remains saved.")
        XCTAssertTrue(app.staticTexts["Cancel Katze."].exists)
        shot(app,"native-hybrid-canceled");app.terminate()
    }

    @MainActor func testLargestFiveLocaleKeyboardAndDraftReturn() throws {
        continueAfterFailure = false
        for locale in ["en","de","ru","es","fr"] {
            let app=try launch(locale:locale,large:true)
            let title=app.navigationBars.firstMatch.identifier
            let draft=app.textFields["dictation-draft"];visible(app,draft);draft.tap();draft.typeText("Mein Entwurf.")
            XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout:5))
            XCTAssertLessThanOrEqual(draft.frame.maxY,app.keyboards.firstMatch.frame.minY)
            XCTAssertGreaterThanOrEqual(draft.frame.minY,app.navigationBars.firstMatch.frame.maxY,"The typed first line must not scroll behind navigation")
            XCTAssertLessThanOrEqual(app.buttons["dictation-check"].frame.maxY,app.keyboards.firstMatch.frame.minY)
            shot(app,"native-manual-largest-keyboard-"+locale)
            app.navigationBars.buttons.firstMatch.tap()
            let row=app.buttons.matching(identifier:"dictation-row").matching(NSPredicate(format:"label CONTAINS %@",title)).firstMatch
            XCTAssertTrue(row.waitForExistence(timeout:5));row.tap()
            XCTAssertEqual(app.textFields["dictation-draft"].value as? String,"Mein Entwurf.")
            XCTAssertTrue(app.buttons["dictation-check"].exists)
            app.terminate()
        }
    }

    @MainActor func testGlobalPolicyTwoStopAndDraftAcrossAllTabs() throws {
        let app=try launch(titlePrefix:"Global")
        let title=app.navigationBars.firstMatch.identifier
        let draft=app.textFields["dictation-draft"];visible(app,draft);draft.tap();draft.typeText("Mein Entwurf.")
        app.navigationBars.buttons.firstMatch.tap()
        app.buttons.matching(identifier:"dictation-row").matching(NSPredicate(format:"label CONTAINS %@",title)).firstMatch.tap()
        let transport=app.buttons["dictation-manual-transport"];visible(app,transport);wait(transport,"enabled == true");transport.tap()
        wait(transport,"label == 'Play' AND enabled == true")
        app.navigationBars.buttons.firstMatch.tap()
        XCTAssertTrue(app.buttons["dictation-player-open"].waitForExistence(timeout:5))
        shot(app,"native-compact-back-player")
        XCTAssertGreaterThanOrEqual(app.buttons["dictation-play"].frame.height,44)
        XCTAssertGreaterThanOrEqual(app.buttons["dictation-player-open"].frame.height,44)
        app.buttons["dictation-player-open"].tap()
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        transport.tap()
        sleep(2)
        XCTAssertFalse(app.otherElements["dictation-player"].exists,"Detail must remove the actual accessory")
        XCTAssertFalse(app.buttons["dictation-player-open"].exists)
        for tab in ["Translator","Podcasts","Coach"] {
            app.tabBars.buttons[tab].tap()
            XCTAssertEqual(app.buttons["dictation-player-open"].value as? String,"Playing")
        }
        let before=app.otherElements["dictation-player"].value as? String
        sleep(2)
        XCTAssertNotEqual(app.otherElements["dictation-player"].value as? String,before)
        shot(app,"native-policy-two-global-coach")
        let beforeDetail=app.otherElements["dictation-player"].value as? String
        app.buttons["dictation-player-open"].tap()
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        XCTAssertEqual(transport.label,"Stop")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 1 of 4"].exists)
        XCTAssertEqual(app.textFields["dictation-draft"].value as? String,"Mein Entwurf.")
        sleep(2)
        app.tabBars.buttons["Coach"].tap()
        XCTAssertEqual(app.buttons["dictation-player-open"].value as? String,"Playing")
        XCTAssertNotEqual(app.otherElements["dictation-player"].value as? String,beforeDetail)
        app.buttons["dictation-play"].tap()
        wait(app.buttons["dictation-player-open"],"value == 'Stopped'")
        XCTAssertTrue((app.otherElements["dictation-player"].value as? String ?? "").hasPrefix("0:00|"))
        app.buttons["dictation-player-open"].tap()
        XCTAssertEqual(app.navigationBars.firstMatch.identifier,title)
        XCTAssertFalse(app.otherElements["dictation-player"].exists)
        XCTAssertFalse(app.buttons["dictation-player-open"].exists)
        XCTAssertEqual(app.textFields["dictation-draft"].value as? String,"Mein Entwurf.")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 1 of 4"].exists)
        visible(app,transport);transport.tap();wait(transport,"label == 'Stop' AND enabled == true")
        XCTAssertTrue(app.staticTexts["Whole-text starts: 2 of 4"].exists)
        transport.tap();wait(transport,"label == 'Play' AND enabled == true")
        shot(app,"native-policy-two-stopped-draft");app.terminate()
    }
}
