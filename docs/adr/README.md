# Architecture decisions

Each file records one decision: the context, what was chosen, and what it costs. They are history, so their bodies are never edited. A later ADR supersedes or amends an earlier one instead, and only the earlier one's status line changes.

New ADRs start from [TEMPLATE.md](TEMPLATE.md) and take the next free number. Two early files share the number 5, so this index lists files, not numbers.

```mermaid
flowchart LR
  A1[0001 stack] --> A2[0002 set identity]
  A3[0003 addressable reader] -. amended by .-> A6[0006 passage vs set]
  A6 -. amended by .-> A20[0020 prayer prepared, one rakʿah at a time]
  A20 -. amended by .-> A21[0021 margin per pair, repeats by order]
  A19[0019 APK built on a tag] -. amended by .-> A22[0022 one release button]
  A5v[0005 voice-follow on the phone] -. amended by .-> A9[0009 phoneme recogniser]
  A7[0007 model published upstream] -. superseded by .-> A8[0008 served from Wird's host]
  A8 -. amends .-> A5d[0005 deploying the API]
  A10[0010 server owns the senses]
  A11[0011 two doc families]
  A18[0018 public page in the API] -. amends .-> A5d
  A23[0023 six reciters, word-by-word voice] -. amends .-> A1
  A25[0025 whole-sūra recitation, streamed] -. amends .-> A23
  A26[0026 reports triaged, paraphrased issues] -. amends .-> A4[0004 operations view]
  A26 -. amends .-> A5d
  A27[0027 MIT licence]
  A29[0029 word audio by position] -. amends .-> A23
  A30[0030 play from what was touched last] -. extends .-> A25
  A22 -. extended by .-> A28[0028 Play and App Store beside the APK]
  A32[0032 deletion keeps the shared sign-in] -. amends .-> A28
  A34[0034 setup, then a home of few doors] -. supersedes in part .-> A33[0033 home says where the reader stands]
  A34 -. amends .-> A10
  A34 -. amends .-> A26
  A36[0036 each binary refuses a partial configuration] -. amends .-> A8
  A37[0037 each CLI refuses a partial configuration] -. amends .-> A36
  A38[0038 API errors carry a key]
  A40[0040 opt-in traces] -. amends .-> A39[0039 JSON logs, SIGTERM drains]
```

| File | Decision | Status |
|---|---|---|
| [0001-stack.md](0001-stack.md) | Flutter, Go, Postgres 18, Authentik, GitOps; offline-first with an outbox | accepted, amended by 0023 |
| [0002-set-identity.md](0002-set-identity.md) | A set's identity is derived, and one op records a prayer | accepted |
| [0003-addressable-reader.md](0003-addressable-reader.md) | Screen 1a is addressable, and it changes in place | accepted, amended by 0006 |
| [0004-the-operations-view-behind-authentiks-group.md](0004-the-operations-view-behind-authentiks-group.md) | The operations view sits behind Authentik's group and only sees totals | accepted, amended by 0026 |
| [0005-deploying-the-api.md](0005-deploying-the-api.md) | One image, the API only, database credentials from Infisical | accepted, amended by 0008, 0018, 0026 and 0041 |
| [0005-voice-follow-locates-the-reciter-with-a-quran-model-on-the-phone.md](0005-voice-follow-locates-the-reciter-with-a-quran-model-on-the-phone.md) | Voice-follow runs a Qur'an model on the phone | accepted, model choice superseded by 0009 |
| [0006-a-passage-is-read-a-set-is-answered-for.md](0006-a-passage-is-read-a-set-is-answered-for.md) | A passage is read; a set is answered for | accepted, amended by 0014 and 0020 |
| [0007-the-voice-model-is-published-where-its-weights-already-live.md](0007-the-voice-model-is-published-where-its-weights-already-live.md) | Publish the voice model where its weights live | superseded by 0008 |
| [0008-the-recogniser-is-served-from-wirds-own-host.md](0008-the-recogniser-is-served-from-wirds-own-host.md) | The recogniser is served from Wird's own host | accepted, amended by 0036 |
| [0009-the-recogniser-hears-quranic-phonemes-not-language.md](0009-the-recogniser-hears-quranic-phonemes-not-language.md) | The recogniser hears Qur'anic phonemes, not language | accepted |
| [0010-the-server-owns-the-roots-and-their-senses.md](0010-the-server-owns-the-roots-and-their-senses.md) | The server owns the roots and their senses | accepted, amended by 0034 |
| [0011-two-doc-families.md](0011-two-doc-families.md) | Agent docs and human docs are two families with two styles | accepted |
| [0012-french-word-glosses-from-the-last-dialogue.md](0012-french-word-glosses-from-the-last-dialogue.md) | The French under each word comes from The Last Dialogue, matched by its Arabic | accepted |
| [0013-the-reading-screens-root-panel-walks-word-by-word.md](0013-the-reading-screens-root-panel-walks-word-by-word.md) | The reading screen's root panel walks word by word, where the corpus attribution stood | accepted, amended by 0014 |
| [0014-the-reading-screen-reads-a-whole-sura-a-word-at-a-time.md](0014-the-reading-screen-reads-a-whole-sura-a-word-at-a-time.md) | The reading screen reads a whole sūra, a word at a time | accepted |
| [0015-the-reading-position-is-kept-per-sura-and-synced.md](0015-the-reading-position-is-kept-per-sura-and-synced.md) | The reading position is kept per sūra and synced | accepted |
| [0016-installed-corpora-upgrade-and-words-carry-their-lemma.md](0016-installed-corpora-upgrade-and-words-carry-their-lemma.md) | Installed corpora upgrade, and words carry their lemma | accepted |
| [0017-ayas-are-translated-into-english-from-pickthall.md](0017-ayas-are-translated-into-english-from-pickthall.md) | Ayas are translated into English from Pickthall | accepted |
| [0018-the-public-site-is-served-by-the-api.md](0018-the-public-site-is-served-by-the-api.md) | The public page is embedded in wird-api, and its demos run on the corpus | accepted |
| [0019-the-apk-is-built-on-a-tag-and-published-by-ci.md](0019-the-apk-is-built-on-a-tag-and-published-by-ci.md) | A version tag builds the APK and publishes it at /download/android | proposed, amended by 0022, 0041, 0042 and 0043 |
| [0020-a-prayer-is-prepared-then-recited-one-rakah-at-a-time.md](0020-a-prayer-is-prepared-then-recited-one-rakah-at-a-time.md) | A prayer is prepared, then recited one rakʿah at a time | accepted, amended by 0021 |
| [0021-the-margin-is-asked-per-pair-and-repeats-are-settled-by-order.md](0021-the-margin-is-asked-per-pair-and-repeats-are-settled-by-order.md) | The matcher's margin is asked per pair of places, and a repeated phrase is settled by order | accepted |
| [0022-a-release-is-cut-by-one-button-from-the-pubspec.md](0022-a-release-is-cut-by-one-button-from-the-pubspec.md) | A release is cut by one button, and the pubspec holds the only version | accepted, superseded in part by 0041, amended by 0042 and 0043 |
| [0023-six-reciters-and-a-word-by-word-voice.md](0023-six-reciters-and-a-word-by-word-voice.md) | The reader picks one of six reciters, and can hear each word spoken alone | accepted, amended by 0025 and 0029 |
| [0024-the-sura-picker-turns-its-order-and-searches-the-text.md](0024-the-sura-picker-turns-its-order-and-searches-the-text.md) | The sūra picker turns its own order, and searches the text of the Qur'an in memory | accepted |
| [0025-the-reader-recites-the-whole-sura-and-streams-what-is-not-on-disk.md](0025-the-reader-recites-the-whole-sura-and-streams-what-is-not-on-disk.md) | The reader recites the whole sūra, and streams what is not on disk | accepted |
| [0026-reports-are-triaged-and-turned-into-issues.md](0026-reports-are-triaged-and-turned-into-issues.md) | Reports are triaged on the operations view, exported to the agent, and turned into paraphrased issues | accepted, amended by 0034 |
| [0027-wird-is-mit-licensed.md](0027-wird-is-mit-licensed.md) | Wird's own code is MIT licensed | accepted |
| [0028-wird-ships-through-play-and-the-app-store-beside-the-apk.md](0028-wird-ships-through-play-and-the-app-store-beside-the-apk.md) | Wird ships through Google Play and the App Store, beside the APK | accepted, amended by 0032 and 0042 |
| [0029-a-words-own-audio-is-found-by-its-position.md](0029-a-words-own-audio-is-found-by-its-position.md) | A word's own audio is found by its position, not by the API's path | accepted |
| [0030-play-carries-on-from-what-the-reader-touched-last.md](0030-play-carries-on-from-what-the-reader-touched-last.md) | Play carries on from what the reader touched last | accepted |
| [0031-the-reading-list-follows-the-recitation-until-the-reader-takes-it.md](0031-the-reading-list-follows-the-recitation-until-the-reader-takes-it.md) | The reading list follows the recitation until the reader takes it | accepted |
| [0032-account-deletion-removes-wird-data-and-keeps-the-shared-sign-in.md](0032-account-deletion-removes-wird-data-and-keeps-the-shared-sign-in.md) | Account deletion removes Wird's data and keeps the shared sign-in | accepted |
| [0033-home-says-where-the-reader-stands.md](0033-home-says-where-the-reader-stands.md) | Home says where the reader stands, and the root constellation is gone | accepted, superseded in part by 0034 |
| [0034-a-reader-starts-with-a-short-setup-then-a-home-of-few-doors.md](0034-a-reader-starts-with-a-short-setup-then-a-home-of-few-doors.md) | A reader starts with a short setup, then a home of few doors | accepted |
| [0035-server-takes-jidhr-from-the-same-commit.md](0035-server-takes-jidhr-from-the-same-commit.md) | Server takes jidhr from the same commit, through a require and a local replace | accepted |
| [0036-each-binary-refuses-a-partial-configuration.md](0036-each-binary-refuses-a-partial-configuration.md) | Each binary refuses a partial configuration | accepted, amended by 0037 |
| [0037-each-cli-refuses-a-partial-configuration.md](0037-each-cli-refuses-a-partial-configuration.md) | Each CLI refuses a partial configuration | accepted |
| [0038-api-errors-carry-a-key.md](0038-api-errors-carry-a-key.md) | API errors carry a key from one registry | accepted |
| [0039-logs-are-json-on-stdout-and-sigterm-drains.md](0039-logs-are-json-on-stdout-and-sigterm-drains.md) | Logs are JSON lines on stdout, and a SIGTERM drains | accepted, amended by 0040 |
| [0040-opt-in-traces.md](0040-opt-in-traces.md) | The servers trace each route when an endpoint is set, and nothing otherwise | accepted |
| [0041-one-version-line-cut-by-git-cliff.md](0041-one-version-line-cut-by-git-cliff.md) | One version line, cut by git-cliff on every push to main, for the server and the app | accepted |
| [0042-secret-jobs-run-main-workflow-only.md](0042-secret-jobs-run-main-workflow-only.md) | The jobs that read release secrets run main's workflow file only, with the tag as an input | accepted |
| [0043-a-pull-request-on-forgejo-publishes-the-apk.md](0043-a-pull-request-on-forgejo-publishes-the-apk.md) | A pull request on Forgejo publishes the APK that GitHub built | accepted |
