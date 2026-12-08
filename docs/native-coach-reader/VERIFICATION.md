# Native Coach and transcript viewport candidate

The ordinary portrait reader pinned its title, section selector and all transcript tools above the native List. On the baseline Release build the List began at y=465.33 on iPhone 17 and y=424 on SE, leaving the upper controls outside the scrolling area. The existing accessibility/landscape path already scrolled those controls. There was no half-height constraint or outer nested ScrollView: the GeometryReader observes width, the mounted hosting controller fills its container, and the inactive root media accessory was absent.

The candidate puts transcript tools in the existing List at every text size. It retains the compact title/section header outside at ordinary sizes and the existing unified header flow at accessibility/compact height. Mounted panels, windowed rows, row markers, navigation revisions and owner-scoped reading state remain intact.

Coach learner answer input and submitted answers now use the conversation's system body font. Exercise prompts and corrections retain serif. Leading rules decorate exercise/Hint quotations without modifying their strings or accessible text. Open original is an explicit action inside a localized, 44pt native ellipsis menu; the existing eligibility checks and GET-only source navigation remain unchanged. Hint/reveal remains a separate assisted action.

## Verification

Detailed, separately maintained receipt and ignored raw evidence: `evidence/native-coach-reader/receipt.md` in the candidate scratch checkout. Original failing xcresults, source checks and archived pre-change assertions are retained there. Screenshots are actual Release simulator attachments, inspected directly; all accounts and handlers are synthetic. No provider, production data, canonical activation configuration, deployment or Apple upload was used.

The regression `CoachReaderParityUITests.testTranscriptFillsRemainingViewport` fails on both baseline devices and passes after the layout change. It measures the native List against header and tab chrome and performs an actual scrolling gesture. Additional tests cover largest Dynamic Type, rotation, actual Go legacy/canonical long transcripts and final sentences. Canonical fixtures must contain a published source version before their coverage counts as canonical.

Reproduce one final cell using the approved existing device pool:

```sh
mkdir -p evidence/native-coach-reader/tmp
xcodegen generate --spec native/project.yml
python3 native/ci/run_coach_reader_ui.py --device se --theme light --label se-light
```

The runner retains commands, source hashes, fixture ledgers, disk checks and xcresults; it starts isolated Go fixtures, rejects a competing booted device, disables parallel simulator cloning, restores appearance and shuts down the borrowed simulator. Existing source-navigation tests verify all four families, retained drafts and late-owner/logout fencing. Menu opening is checked against GET and reveal ledgers with zero provider calls.

The unchanged geometry regression fails on each baseline. Normal portrait List height increases from 160 to 399.5pt on SE and from 325.7 to 564.7pt on iPhone 17; its bottom remains at the tab boundary.

| Actual Release screenshots | SE | iPhone 17 |
| --- | --- | --- |
| Reader before | [PNG](reader-before-se.png) | [PNG](reader-before-iphone.png) |
| Reader after | [PNG](reader-after-se.png) | [PNG](reader-after-iphone.png) |
| Coach before | [PNG](coach-before-se.png) | [PNG](coach-before-iphone.png) |
| Coach after | [PNG](coach-after-se.png) | [PNG](coach-after-iphone.png) |

Attachment provenance and SHA-256 hashes are in [screenshots.json](screenshots.json). These are unmodified synthetic-fixture captures.

| Final source-bound Release cell | Pass | Fail | Skip |
| --- | ---: | ---: | ---: |
| accept3-iphone-light | 25 | 0 | 0 |
| accept3-se-dark | 25 | 0 | 0 |
| accept3-iphone-dark | 7 | 0 | 0 |
| accept3-se-light | 7 | 0 | 0 |

Final UI total: 64 passes. Native CI discovery: 106 passes, including the actual 153-case AppModel harness. Core: all 259 unique cases pass across the general run and actual-Go fixture-enabled runs (ten initially optional cases were subsequently executed). Detailed commands, raw results, initial failures and source binding are recorded in the separate receipt. Main integration, post-push review and release belong to the parent task. Physical-device spoken VoiceOver, an active Dictation accessory over the reader, and an iOS 17 runtime were not exercised; native accessibility assertions ran on the provided iOS 27.2 devices. Two audio-session performance warnings point to unchanged DictationPlayer code.
