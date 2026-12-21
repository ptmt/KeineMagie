# Coach balanced saved sources (candidate)

Policy identifier: `balanced-source-v1`. This is a bounded selection rule for written exercises, not a scheduler, proficiency estimate, inferred source-skill classifier, or spaced-repetition model. Canonical-source consumers remain **default off**. Nothing in this change enables them.

## Inclusion and direction

| Family | Included material | Direction | Human label / destination |
| --- | --- | --- | --- |
| Podcast | Owner's currently starred, exact transcript passage groups; pending canonical replacements excluded | Explicit job source → target pair | “Starred podcast passage” / transcript at the saved segment |
| Translation | Retained owner translation **result**, not a generated reconstruction of the input | Result's target language → original input's explicit source language | “Saved translation” / saved translation history row |
| Dictation | Retained owner's reference `text`, including an unchecked saved reference; never `draft`, differences, or guessed corrections | Reference language; no invented answer language | “Dictation reference” / that saved dictation attempt |
| Vocabulary | Retained owner vocabulary entry whose term and quote still occur in its owned source segment and source version; a real complete sentence containing the term must exist | Explicit source job language → job target, when different | “Saved vocabulary context” / vocabulary section of its original episode |

For manual entries, a bare word, gloss, notes, self-reported vocabulary status, or nonexistent/stale source does not establish a vocabulary family. No sentence is fabricated. A vocabulary entry need not also have a starred passage. Its source episode must remain owned and available. A source may legitimately occur in more than one family; those are separate user-saved relationships.

Empty or `auto` source languages are ineligible. A missing, `auto`, or same-language answer direction is omitted; context translation cannot use such a source. Interface locale never establishes a native/answer language. Optional POST `language` filters source language by exact code; absence keeps all explicit saved languages eligible. Existing clients need not send this additive field. This change adds no language-picker UI.

## Automatic vocabulary practice

Practice, more and daily practice can fill the vocabulary slot from retained evidence even when the manual list is empty. Manual and automatic reservations alternate when both are available. Within automatic practice, the least recently reserved signal goes first. A fixed gap matching the last exercise is ineligible. With several originals available within a signal, prefer a different one from the preceding reservation.

* Selection requires a saved, answered translation follow-up with an explicit translation request in a supported language, valid UTF-16 offsets and an unchanged saved pair. Ordinary clarification, local selection and edits are insufficient. No historical selection is reconstructed.
* Translation uses the saved result, including exact idioms and vocabulary when present, with a bounded fallback of words and adjacent expressions from the text. An explicit language request can also select the matching input side of a bilingual pair.
* Checked dictation uses reference words from prefix alignment, excluding additions, punctuation and the unattempted suffix.
* Coach mistakes require an eligible completed assessment and an identifiable target in the original quote. A correction must agree with the original gap. For contextual translation, the source expression anchors the exercise. Questions and ambiguous corrections are skipped.

The private focus records the signal, field, exact UTF-8 byte position, term, context and evidence digest. Coach mistakes also retain the originating turn ID. The public source keeps the original routing family and ID. Admission, publication, assessment and disclosure revalidate the evidence. Focused generation requires a verbatim single-gap cloze, the exact answer and an interface-language meaning clue. Invalid output fails without a repair request. No manual vocabulary or translation history is rewritten.

## Reservation and fair rotation

Explicit practice, more, daily entry, and ordinary text messages without an active exercise reserve one source. A question about an active exercise or an explanation pins that exercise's validated source (`context-v1`) and does not advance balanced rotation. Progress and photo clarification retain their existing separate contracts.

1. Enumerate eligible owner sources from existing bounded stores; inference receives **one chunk**, at most 1,800 Unicode characters. Existing translation history retains its latest-100 limit; learning/dictation/podcast storage limits remain authoritative. There is no new background worker or selection database.
2. Select the least recently **reserved** available family. Initial ties are podcast, translation, dictation, vocabulary. Item or chunk counts cannot increase a family's share. With a fixed set of F available families and a fixed language filter, each family appears once per F new balanced reservations (F = 1–4). Missing families have no slots; a newly available family joins the same rule.
3. Within the chosen family, prefer unseen original records first. Then treat overdue original records, unseen chunks, and overdue chunks as due. “Overdue” means at least `max(8, 2 × eligible original-record count)` balanced reservations since last use, **not calendar days**. Among equal priorities choose the oldest-used original, then oldest-used chunk, then stable ID. Finite, unchanged candidate sets therefore cannot be monopolized by one weak record/chunk.
4. After coverage/due work, prefer a recently missed target on that **exact chunk and version**, then ordinary review. The last two reserved exact texts and a record used within the previous two reservations are deprioritized when that family has another original. Due work overrides cooldown to prevent starvation. Repetition is possible when alternatives do not exist, or different families contain the same text. Family fairness takes precedence over cross-family text deduplication.
5. A pending turn, selected text/provenance, policy, and existing request receipt commit in one Coach transaction **before credential/catalog preflight**. Daily entry commits selection together with its owner-day claim and entry receipt, including quota-blocked entries. A request replay never selects again. Failed/canceled/unknown reservations remain part of rotation; another explicit request may select the next family, but the original request never advances or dispatches again. Process death leaves a durable pending reservation. Existing receipt and conversation capacity limits remain unchanged.

A non-daily quota/active-request rejection can happen before admission and creates no reservation or provider call. No model invocation is made merely by source saving, listing, opening, disclosure, or exact-source retrieval. Existing explicit daily-entry semantics, pinned owner time zone, daily claim boundaries, physical-attempt accounting, repair cap, revocation fences, and default-off canonical activation remain in place.

## Conservative evidence

A missed-target preference requires a completed Coach turn and a completed AI assessment of an unassisted, nonexcluded answer on the same currently available chunk/version. Incorrect or partially correct establishes a preference; a later eligible correct answer clears it. Uncertain assessments establish none. Legacy list grading, self-review overrides, pending/failed assessments, assistance, canceled turns, and turns with recheck history do not create selection evidence. Reset excludes earlier evidence while retaining reservation/cooldown history. A source/version change discards its missed-target preference.

This does **not** infer what skills an unseen sentence teaches, infer listening ability from dictation text, treat vocabulary status as mastery, or alter CEFR. Preferred targets are advisory provider input only; the exercise must still be supported by its exact supplied text and existing validators. Existing observation/history presentation is preserved separately from this more conservative selection signal.

## Chunks, provenance and stale-source fencing

Short records retain their legacy `source_id`. Every new reserved source additionally has a full content/direction/provenance digest `version`, an `origin_id`, family, and exact UTF-8 `start_byte`/`end_byte`. Identity is owner + origin + version + range. Long records use `origin:chunk:start:version-prefix` IDs. The full digest remains persisted and validated; offsets are bytes, not Swift character or UTF-16 indices.

Long text is split using the repository's conservative sentence boundaries, preserving exact contiguous text and intervening whitespace, with chunks no longer than 1,800 Unicode characters. An individual oversized sentence or unfinished trailing fragment is skipped; other full sentences, including complete short sentences such as “Guten Morgen.”, remain usable in podcast, translation and dictation chunks. Vocabulary separately requires at least three whitespace-separated words and terminal sentence punctuation (allowing closing quotation marks). This is a conservative heuristic for the current text languages, not a universal linguistic sentence parser. No truncation or synthesized context is substituted for a complete sentence.

Versions cover source text and explicit direction; translation versions also cover original input text. Podcast versions include the source version. Vocabulary versions additionally bind job, segment, term, quote, occurrence range, source version and full original segment. Vocabulary occurrence ranges follow the actual vocabulary writer: `from_utf16`/`to_utf16` index UTF-16 code units in the full exact segment `quote`. These are converted at rune boundaries before choosing the containing complete sentence; they are not Coach UTF-8 chunk offsets. A valid range must match the exact term, quote, source version and language. Letter, number, combining-mark and underscore boundaries prevent substring contexts such as Bankerin for Bank. Repeated terms use the saved occurrence. Missing legacy ranges require a single whole-word occurrence contained within an exact saved-quote span; partial, malformed, ambiguous or stale ranges abstain, with no first-match fallback. Selection, disclosure, generation publication and assessment use the same validator. Draft edits and vocabulary notes/status edits do not change reference text.

Source locks are never held across inference. Exact owner source/text/version/direction is checked at paid dispatch and repair admission, and again while publishing generation or assessment. Lock order matches each existing writer: auth → translation history/dictation → Coach, or podcast → learning → auth → Coach. Deletion, unstar, changed text/direction/version, or stale vocabulary occurrence rejects the result; no fallback source or additional paid repair is dispatched for a stale source. Legacy unversioned turns remain readable and assessable against their exact current source/quote/language, but cannot retroactively prove the old entire record's version.

## Wire and clients

Coach turn `source` is additive metadata, with `text` redacted; the existing `source_id`, quoted text disclosure, attempts and legacy grading fields remain intact. Segment zero is explicitly serialized. Labels are localized in web and native clients; source IDs are not presented as human labels.

`POST reveal` with `text: "source"` validates the current exact source before durably recording assistance. `GET /v1/learning/coach?source_turn_id=<turn>` returns the exact bounded source only after disclosure or a submitted attempt, under the authenticated owner's turn/source stores. GET creates no evidence or paid work. Changed/deleted/foreign references fail closed. Historical chat text/quotes remain retained; the endpoint does not claim a deleted original still exists.

Web links open actual translation history, dictation attempts, or episode transcript/vocabulary routes. A dictation URL performs read-only loading and uses the existing draft-save guard when moving between attempts. Native source opening first validates via the exact-source GET, then routes to the saved dictation, episode section/segment, or translation discussion. Session-generation checks discard late navigation responses after logout. Unknown additive fields are ignored by old clients. Old clients can still practice/check/disclose through the existing fields; they may lack original navigation for newly introduced source-ID families/chunks. New clients derive legacy source references when metadata is absent.

## Validation limits and publication gate

All evidence is synthetic; it establishes contracts, fairness, transport, ownership and UI navigation, not live model exercise quality. Native SDK 27.2/iOS 17 typechecking and model/package tests are distinct from simulator UI execution. See [the evidence report](coach-balanced-sources-evidence.md) for exact executed commands, failed/baseline checks, and native UI limitations.

Only the candidate branch may be pushed. Main publication requires a distinct independent **post-push review of the exact remote-verified candidate SHA**. No migration, canonical activation, deployment, TestFlight upload, signed build, or main push is part of this candidate.

## Older writers and forward-only rollback

Keep canonical consumers default off. Additive decoding by an installed older client does not make its annotation writer safe for new canonical identities. Inventory every API, native, web, background and administrative writer before any separately authorized activation. Existing legacy annotation rejection/version checks remain authoritative; this fix changes no canonical admissions or stored anchors.

Do not roll back to an older server that deserializes and rewrites stores without the additive selection/provenance, passage-group or daily-receipt fields: that can discard durable identities, fairness reservations or uncertain-cost receipts. Recovery is forward-only on a compatible writer that preserves these fields; do not reconstruct lost offsets from first-string matches, reset receipts, replay unknown requests, or rewrite learner history. If a necessary compatible writer is unavailable, retain the stores and leave the feature off. No store migration or rollback was performed here.
