# Sets and reader

> How the app picks the next set of ayas on the phone, names it, shows it as a passage on the reader screen, and prepares a prayer on it. Level L2 · Parent [App](../app.md) · Children none

## Black box

This part of the app answers one question with no network: what should the reader read next? It proposes a **set**, a few ayas that fit in the head for one prayer. The reader screen (screen 1a) shows a whole sūra, opened where the reader last stood or at any aya they ask for. From there the reader marks ayas understood one by one, walks the sūra a word at a time, or prays the ayas around them. Both writes land in the **outbox** and reach the server later.

| In | Out | Depends on |
|---|---|---|
| The ayas already understood, the reading order, how wide the reader likes a set, an aya chosen from the index or a root | The next set, a passage to read, a set id that every device agrees on, "understood" and "prayed" writes | The bundled **corpus**, the **outbox**, the app's recitation player, the prayer's preparation and screen 1b |

```mermaid
sequenceDiagram
  actor R as Reader
  participant S as Sets and reader
  participant C as Corpus on the phone
  participant O as Outbox
  participant P as Prepare, then prayer 1b
  R->>S: open the set
  S->>C: which ayas are not understood yet?
  C-->>S: next few ayas, with their words
  S-->>R: passage on screen 1a
  R->>S: tap an aya's number
  S->>O: aya understood
  R->>S: stay on a word
  S->>O: position moved
  R->>S: Pray from this set
  S->>P: the set, already read
  R->>P: prepare, begin, pray, come back
  P->>O: set prayed, with its derived id, if a reached rakʿah recited it
```

Nothing here waits on the network. The server only learns about a set when the outbox flushes. It can check the set's id on its own, because the id is computed from the set and nothing else.

```mermaid
flowchart LR
  walk(["The walk<br/>next set not yet understood"]) --> reader["Reader screen 1a"]
  index(["Sūra index"]) -->|"an aya"| reader
  root(["A root or its family"]) -->|"an aya"| reader
  home(["Home: Prepare a prayer"]) --> prepare["Prepare"]
  reader -->|"Pray from this set"| prepare
  prepare -->|"Begin"| prayer["Prayer 1b"]
  reader -->|"aya understood, position"| outbox[("Outbox")]
  prayer -->|"on the way back, via Prepare"| outbox
```

## White box

```mermaid
flowchart TB
  subgraph data["app/lib/data/sets.dart"]
    nextSet["nextSet<br/>the walk"]
    ayaSet["ayaSet<br/>a place in a sūra"]
    width["_setWidth<br/>5 ayas, 25 words"]
    span[("set_span<br/>width the reader chose")]
    id["setIdFor<br/>uuidv5 of order:start:end"]
    studySet["StudySet<br/>ayas = acted on<br/>reading = drawn"]
  end
  subgraph screen["Screen 1a, study_screen.dart"]
    load["_load"]
    list["lazy CustomScrollView"]
    mark["_markUnderstood"]
  end
  nextSet --> width
  span --> width
  nextSet --> studySet
  ayaSet --> studySet
  studySet --> id
  load --> nextSet
  load --> ayaSet
  load --> list
  mark --> db1["markSetUnderstood<br/>ayah_understood + outbox"]
  pray["prayTheSet in app.dart"] --> prep["PrepareScreen._keep"]
  prep --> db2["recordSetPrayed<br/>sets + set_prayers + outbox"]
  prep --> local[("prayer_prefs + prayer_history<br/>device only")]
  studySet --> pray
```

The screen has two modes that are really one: on the walk, or visiting. Only the load differs.

```mermaid
stateDiagram-v2
  [*] --> OnTheWalk: open 1a with no target
  OnTheWalk --> Visiting: index, kin, root family, footer step
  Visiting --> Visiting: another aya or step
  Visiting --> OnTheWalk: Back to the walk
  OnTheWalk --> OnTheWalk: mark understood, then Next set
  Visiting --> OnTheWalk: mark understood, then Next set
  OnTheWalk --> Prayer: Pray from this set, prepare, begin
  Visiting --> Prayer: Pray from this set, prepare, begin
  Prayer --> OnTheWalk: back, prayer recorded if the set was recited
  Prayer --> Visiting: back, prayer recorded if the set was recited
```

### 1. The walk finds the next set

There is no stored position. [`nextSet`](../../../app/lib/data/sets.dart#L232-L276) looks for the first aya not yet understood in the chosen order, and reads up to 20 ayas from there. The order is one SQL expression per choice, so switching between revelation order (`nuzul`, the default) and written order (`mushaf`) never corrupts progress ([sets.dart:61](../../../app/lib/data/sets.dart#L61-L64)).

The same order opens the sūra list wherever the reader picks one. The index and the prayer's passage chooser share one list, which only reorders what it draws: the sūras it is handed stay in written order, because everything else looks a sūra up by its number ([sura_picker.dart:25](../../../app/lib/features/index/sura_picker.dart#L25-L31)). A Muṣḥaf / Revelation toggle above the list turns it for as long as the picker is open, without touching the order in Settings. Written order is headed by juz, revelation order by Makkī and Madanī ([sura_picker.dart:306](../../../app/lib/features/index/sura_picker.dart#L306-L333), [ADR 0024](../../adr/0024-the-sura-picker-turns-its-order-and-searches-the-text.md)).

A set is a run of consecutive ayas that are not understood. It stops before the next understood aya, unless the reader widened the set on purpose:

```dart
  final reachable = span == null
      ? rows.takeWhile((r) => (r['understood']! as int) == 0).toList()
      : rows;
  final taken = reachable
      .take(
        _setWidth([
          for (final r in reachable) r['word_count']! as int,
        ], span: span),
      )
      .toList();

  return _setFrom(db, order, taken);
```

[sets.dart:264](../../../app/lib/data/sets.dart#L264-L275). When nothing is left, it returns null, and the reading screen opens on 1:1 ([study_screen.dart:255](../../../app/lib/features/study/study_screen.dart#L277-L278)).

### 2. How wide a set is

The proposal is at most 5 ayas and 25 words ([sets.dart:13](../../../app/lib/data/sets.dart#L13-L20)). The first aya always goes in, whatever it costs, or 2:282 (128 words) would stall the walk forever. If the reader chose a width in Settings, that width wins, up to 20 ayas.

```dart
int _setWidth(List<int> wordCounts, {int? span}) {
  if (span != null) {
    return span.clamp(1, max(1, min(setMaxDragAyas, wordCounts.length)));
  }
  var taken = 0;
  var words = 0;
  for (final count in wordCounts) {
    if (taken == setMaxAyas) break;
    if (taken > 0 && words + count > setWordBudget) break;
    words += count;
    taken++;
  }
  return taken;
}
```

[sets.dart:453](../../../app/lib/data/sets.dart#L453-L466). The chosen width is stored per starting aya in the local `set_span` table ([sets.dart:474](../../../app/lib/data/sets.dart#L474-L491)). It is a width, never a position, and it never leaves the phone. The Settings stepper writes it ([settings_screen.dart:73](../../../app/lib/features/settings/settings_screen.dart#L84-L91)).

### 3. A set's id is derived, not minted

Every device must name the same set the same way, with no server round trip. So the id is a UUID v5 over the reading order and the first and last aya ids. The namespace is itself derived, so no one copies a magic string by hand.

```dart
final _setNamespace = _uuidV5(
  '6ba7b811-9dad-11d1-80b4-00c04fd430c8', // RFC 9562 NameSpace_URL
  'https://wird.bnei.dev/set',
);

/// A set's identity, which is a pure function of the range it holds and the
/// order it was read in. Nothing is minted and nothing is counted, so a
/// reinstall and a second device arrive at the same id for the same range
/// without having to agree on one — and because it says nothing about where
/// the reader is, the reading order stays switchable.
String setIdFor(ReadingOrder order, int startAyahId, int endAyahId) =>
    _uuidV5(_setNamespace, '${order.name}:$startAyahId:$endAyahId');
```

[sets.dart:28](../../../app/lib/data/sets.dart#L28-L39). A set asks for its id through [`StudySet.id`](../../../app/lib/data/sets.dart#L196). The server recomputes the same id and refuses a mismatch ([sync.go:419](../../../server/internal/store/sync.go#L419)). Shared test vectors keep both sides honest: see [ADR 0002](../../adr/0002-set-identity.md#the-vectors).

### 4. A passage: what is read versus what is acted on

A `StudySet` holds two lists ([sets.dart:151](../../../app/lib/data/sets.dart#L151-L168)):

- `ayas` is what the reader acts on. It is marked, prayed, named in the header, pinned on disk, and it gives the set its id.
- `reading` is what the screen draws. On the walk it is the same list. Off the walk it is the whole sūra.

[`ayaSet`](../../../app/lib/data/sets.dart#L295-L337) builds the off-walk case. It reads every aya of the sūra, but only the acted ayas arrive with their words:

```dart
  final at = rows.indexWhere((r) => r['id'] == ayahId);
  if (at < 0) return null;
  final acted = rows.sublist(at, min(at + max(1, ayas), rows.length));
  final words = await wordsFor(db, [for (final r in acted) r['id']! as int]);
  return StudySet(
    order: order,
    _ayasOf(acted, words),
    reading: _ayasOf(rows, words),
  );
```

[sets.dart:314](../../../app/lib/data/sets.dart#L314-L322). Scrolling through 286 ayas of Al-Baqarah writes nothing, so the walk does not move.

### 5. Screen 1a opens a sūra where the reader stood

Since [ADR 0014](../../adr/0014-the-reading-screen-reads-a-whole-sura-a-word-at-a-time.md) the reading screen holds one whole sūra. [`_load`](../../../app/lib/features/study/study_screen.dart#L268-L313) picks the word it opens on:

```dart
    var at = word ?? (target == null ? null : firstWordOf(target));
    if (at == null) {
      final positions = await readingPositions(widget.db, limit: 1);
      if (positions.isNotEmpty) {
        at = positions.first.wordId;
      } else {
        final next = await nextSet(widget.db, order);
        at = firstWordOf(next?.ayas.first.id ?? 1001);
      }
    }
```

[study_screen.dart:249](../../../app/lib/features/study/study_screen.dart#L271-L280).

- A word, from home's "Continue reading" or the passage's "Reading" rows: that word.
- An aya, from the index, a root or the walk's set on home: its first word.
- Nothing: where the reader last stood in any sūra, else the walk's next aya, else 1:1.

The sūra comes from [`ayaSet`](../../../app/lib/data/sets.dart#L295-L337), whose `reading` is every aya of it. The screen keeps that set while the reader walks, so the list never rebuilds under them.

### 6. The sūra list is lazy both ways

A sūra can be 286 ayas and 6116 words. The top of the screen is a `CustomScrollView` hung from the aya the reader opened on. Slivers before the anchor grow upward, slivers after it grow downward ([study_screen.dart:941](../../../app/lib/features/study/study_screen.dart#L970-L1020)). An aya with no words yet draws a placeholder of about the right height and asks for the words around it: 4 ayas back, 12 ahead, in one query ([study_screen.dart:1192](../../../app/lib/features/study/study_screen.dart#L1221-L1242), [sets.dart:423](../../../app/lib/data/sets.dart#L423-L453)).

Above the first aya and below the last, a link opens the sūra before and the sūra after, in the reading order chosen in Settings ([study_screen.dart:996](../../../app/lib/features/study/study_screen.dart#L1025-L1066), [`surahBeside`](../../../app/lib/data/sets.dart#L374-L390)). By revelation, the sūra after Al-ʿAlaq is Al-Qalam. The links are worked out on every build, so switching the order moves them without reopening the sūra.

Each word arrives with its English gloss and, where The Last Dialogue's pages carry it, its French one ([ADR 0012](../../adr/0012-french-word-glosses-from-the-last-dialogue.md)). Each aya's translation, Pickthall's English or Rashid Maash's French, sits under it unless the reader turns it off in Settings ([ADR 0017](../../adr/0017-ayas-are-translated-into-english-from-pickthall.md)).

### 7. The root sheet walks the sūra a word at a time

A tap on any word, particles included, opens it in the sheet under the list. On a new install the sheet arrives folded, and the tap unfolds it: the word is how a reader asks what it means ([study_screen.dart:623](../../../app/lib/features/study/study_screen.dart#L623-L628)). The sheet leads light: the word, its first two senses with the rest one tap away in place (the reader's choice is kept in `display_prefs.senses_open`, for every word), a button under the word that sounds that word alone, then the rest below the fold, where the counts are: the dictionaries and the verdict on the senses, and the word's grammar ([root_sheet.dart:432](../../../app/lib/features/study/root_sheet.dart#L460-L472), [root_sheet.dart:905](../../../app/lib/features/study/root_sheet.dart#L933-L1001)). [`_open`](../../../app/lib/features/study/study_screen.dart#L321-L351) reads everything the sheet shows before it draws any of it:

- the root;
- its lemmas;
- how often the root is read in this sūra;
- up to 20 other ayas it is read in;
- the word's parsing.

That way the sheet never shows one word's root beside another word's counts.

```mermaid
flowchart LR
  tap(["tap a word"]) --> open["_open"]
  swipe(["drag the sheet<br/>past 60px"]) --> step["_step"]
  arrows(["hint row ends<br/>or arrow keys"]) --> step
  step --> walk["stepFrom<br/>by aya, not by index"]
  walk -->|"aya not read yet"| read["_readWordsAround"]
  read --> walk
  walk --> open
  open --> settle["after 2 s:<br/>movePosition"]
  open --> carry["_carry<br/>the sūra's recitation,<br/>files from the word on"]
```

A drag to the right moves to the next word, because Arabic runs leftward. Once a word is open, the screen reads the sheets of the words either side of it ahead of time ([study_screen.dart:334](../../../app/lib/features/study/study_screen.dart#L356-L384)). While the sheet moves, the next word is drawn beside it from its top and comes in with the finger ([word_swipe.dart:224](../../../app/lib/features/study/word_swipe.dart#L224-L242)). Past 60px, or on a flick, the sheet finishes the slide and then asks for the word, which arrives where it is already drawn ([word_swipe.dart:108](../../../app/lib/features/study/word_swipe.dart#L108-L138)). Where the neighbour has not been read yet, the content goes off that side while the word is read, then the new word comes in from the other side. The two ends of the hint row and the arrow keys slide the same way. A press during a slide is taken once it lands, so two quick presses move two words and a held key moves one word per slide ([word_swipe.dart:92](../../../app/lib/features/study/word_swipe.dart#L92-L104)). Any other change of word, such as a tap in the sūra, fades instead. A drag that starts within 24px of the edge is left to the drawer and the back gesture.

The sheet reads in one order. The first row holds the root, the word as this aya writes it, and what it means here. Then come the root's senses, with the reader's thumbs on their heading ([Senses in the app](senses.md#8-the-readers-verdict-on-a-sense)). Then comes the word's form, meaning its parsing, with the corpus's attribution. The open word glows in the accent inside its aya, in the sūra and in the open aya above the sheet; on the sheet's own row it is plain. Prayer keeps a near-white glow of its own, so the two never read alike ([glow.dart](../../../app/lib/theme/glow.dart#L13-L24)).

A step is found by aya ([`stepFrom`](../../../app/lib/features/study/reading_walk.dart#L17-L37)): past the end of an aya it goes to the next aya, read or not, and the screen reads that aya's chunk before stepping again ([study_screen.dart:553](../../../app/lib/features/study/study_screen.dart#L575-L580)). Counting along a flat list of the words read so far landed a step from 2:255 back near 2:1.

Once the reader has stayed on a word for two seconds, and again when they leave, it is written as their position in that sūra and queued for their other devices ([ADR 0015](../../adr/0015-the-reading-position-is-kept-per-sura-and-synced.md), [`movePosition`](../../../app/lib/data/db.dart#L544-L563)).

#### How the list moves

The list moves to show the reader what they asked to see, never away from what they are looking at ([ADR 0031](../../adr/0031-the-reading-list-follows-the-recitation-until-the-reader-takes-it.md)). A tapped word, and a sūra opened on an aya, are centred; a step centres the open word only once it has walked out of view ([study_screen.dart:478](../../../app/lib/features/study/study_screen.dart#L500-L508)).

The list has two owners, the reader and the recitation, and the reader's hand always wins:

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> following: play pressed
  following --> released: a scroll the screen did not start, a tap, a step, the sheet expanded, another aya opened
  released --> following: Back to recitation, or play
  following --> idle: pause, stop, end
  released --> idle: pause, stop, end
```

Following turns the page: once the recited word passes two thirds of the way down, it is scrolled to a third from the top ([study_screen.dart:492](../../../app/lib/features/study/study_screen.dart#L514-L525)). Any play the reader asks for, from the reading screen or the player bar on any screen, starts following again; the recitation carrying on by itself after a word heard over it does not ([`Recitation.asked`](../../../app/lib/app.dart#L241)). Only the sūra or an aya playing is followed, never a word heard alone, and while following the reading position moves with the recited word ([study_screen.dart:202](../../../app/lib/features/study/study_screen.dart#L224-L253)). The screen marks its own scrolls, so any other scroll start is the reader's hand, whatever moved the list ([study_screen.dart:532](../../../app/lib/features/study/study_screen.dart#L554-L565), [study_screen.dart:947](../../../app/lib/features/study/study_screen.dart#L976-L987)). A recited word whose aya is not built rebuilds the list hung from that aya ([study_screen.dart:508](../../../app/lib/features/study/study_screen.dart#L530-L534)). While the recitation plays and the list does not follow, a "Back to recitation" chip sits over the list ([study_screen.dart:909](../../../app/lib/features/study/study_screen.dart#L938-L953)).

A drag down on the sheet's top bar folds the sheet to that bar alone, and the sūra takes the screen: a reader who only wants to read has no use for a root under every word. A drag up, or a tap on the folded bar, brings it back; a drag up on an open sheet expands it, and the same long drag up from a folded sheet does both. Going down is a step at a time: a drag down on an expanded sheet stops at its usual height, and only the next one folds it. The choice is kept in `display_prefs.root_open`, so the reader finds the sheet as they left it ([root_sheet.dart:240](../../../app/lib/features/study/root_sheet.dart#L254-L293), [study_screen.dart:708](../../../app/lib/features/study/study_screen.dart#L734-L776)). Folding, opening and expanding all move the same way: the band above the sheet changes height over 350 ms, and a folding sheet keeps its root drawn until it has gone down ([study_screen.dart:661](../../../app/lib/features/study/study_screen.dart#L687-L715)). Expanded, the sūra stays under the open aya instead of being rebuilt: the two cross, each fading and drifting 24px, so the reader comes back to the sūra where they left it ([study_screen.dart:862](../../../app/lib/features/study/study_screen.dart#L891-L934)).

A tap on the sheet's top bar, or on its "Counts, forms, other ayas" row, shrinks the sūra to the open word's aya, whole and with its translation, and brings up the counts, the ring of the root's lemmas and the other ayas; scrolling the sheet never does. Each other aya is shown as a line around the root's word in it, lit, so the word it is listed for is never cut off. An other aya opens in place of the sūra, with a way back to the word the reader was on and a way to read that aya's sūra from there.

The root letters open the root's own screen. A screen that names an aya answers by popping its id back down, and the reader reloads in place rather than stacking a second reader ([study_screen.dart:609](../../../app/lib/features/study/study_screen.dart#L635-L639)):

- the sūra index, reached from the sūra's name in the bar;
- a root, its spine and the deep dive, which call one helper ([family.dart:29](../../../app/lib/features/root/family.dart#L29-L30));
- Progress (1d), whose "All 114" opens the index and passes its answer on ([progress_screen.dart:50](../../../app/lib/features/progress/progress_screen.dart#L50-L54)), and whose "Reading" rows answer the word the reader last stood on as an `AtWord`.

The drawer and home catch an aya or a word too, and push the reader with it ([wird_shell.dart:250](../../../app/lib/shell/wird_shell.dart#L250-L269)).

### Home

A new install opens on the setup screen first, once. It asks three things, each already answered: the language (the phone's, written only if the reader changes it), the order of the walk, and the reciter, with a sample of each. Start, or the system's back, records `setup_done` and pops to home underneath ([setup_screen.dart:20](../../../app/lib/features/setup/setup_screen.dart#L20-L61)). An install from before setup has the reader's tables but no `setup_done`; [`openWirdAt`](../../../app/lib/data/db.dart#L186-L187) sees that before creating anything, marks setup done and keeps its root panel open ([db.dart:354](../../../app/lib/data/db.dart#L354-L370)). ADR 0034.

Home has few doors ([dashboard_screen.dart:25](../../../app/lib/features/dashboard/dashboard_screen.dart#L25-L52)):

- **The set card.** The waiting set with its Arabic. "Read the set" is the primary button and comes first; "Pray from this set" sits under it, quieter ([dashboard_screen.dart:160](../../../app/lib/features/dashboard/dashboard_screen.dart#L160-L241)). Read opens the set's first aya, not the last place stood in.
- **Continue.** One line, "Continue Al-Baqarah · 2:255", for the sūra last read outside the walk. A sūra understood to its end is finished, not open, so it is skipped ([dashboard_screen.dart:247](../../../app/lib/features/dashboard/dashboard_screen.dart#L247-L275)).
- **Two doors.** Any sūra (the index) and a prayer of one's own. Where the walk stands, the passage and what is kept are in the drawer ([dashboard_screen.dart:293](../../../app/lib/features/dashboard/dashboard_screen.dart#L293-L336)).

```mermaid
flowchart TD
  launch(["Launch"]) --> done{"setup_done?"}
  done -->|no| setup["Setup: language, order, reciter"]
  setup -->|"Start or back"| home
  done -->|yes| home["Home"]
  home --> read["Read the set"] --> reader["Reader 1a, sheet folded"]
  home --> pray["Pray from this set"] --> prepare["Preparation"]
  home --> cont["Continue sūra · aya"] -->|AtWord| reader
  home --> index["Any sūra"]
  home --> own["Prepare a prayer"] --> prepare
```

### 8. Marking an aya understood

The circle that closes each aya marks it understood when tapped ([study_screen.dart:588](../../../app/lib/features/study/study_screen.dart#L610-L614)). Held, it recites that aya alone, understood or not; that is the only per-aya play control, so the reading is not a column of buttons. The write goes through [`markSetUnderstood`](../../../app/lib/data/db.dart#L404-L432) with a fresh op id per tap. It inserts into `ayah_understood` and queues one `ayah_understood` op in the same transaction. An aya already understood answers no tap: no op takes the mark back.

Scrolling or walking past an aya marks nothing. Understood is what the reader says, and the position is where they are; neither is read from the other.

### 9. Praying a set

The walk still proposes sets, and home still offers "Pray from this set". The reading screen's Pray action prays the ayas around the open word, the reading width wide ([study_screen.dart:407](../../../app/lib/features/study/study_screen.dart#L429-L489), [study_screen.dart:835](../../../app/lib/features/study/study_screen.dart#L864)). The recitation is not that set: it is the whole sūra (section 10). Both call one function, which stops the audio and opens the prayer's preparation on that set:

```dart
Future<void> prayTheSet(BuildContext context, StudySet set) async {
  final navigator = Navigator.of(context);
  await Wird.of(context).recitation.stop();
  await navigator.pushNamed(Routes.prepare, arguments: set);
}
```

[app.dart:453](../../../app/lib/app.dart#L549-L553). Home also has a "Prepare a prayer" door, which opens the same screen with no set ([dashboard_screen.dart:307](../../../app/lib/features/dashboard/dashboard_screen.dart#L307-L310)).

#### The preparation

```mermaid
flowchart TB
  preset["Prayer card: Fajr 2, Ẓuhr 4, ʿAṣr 4,<br/>Maghrib 3, ʿIshāʾ 4, or none,<br/>and the rakʿahs, 1 to 12"] --> passages["One line per rakʿah<br/>rakʿah 1, rakʿah 2: Al-Fātiḥa · passage<br/>later rakʿahs: Al-Fātiḥa only"]
  passages --> movement["Text moves: Voice, Steady or Tap<br/>and words a minute"]
  movement --> display["Gloss, faded neighbours, Arabic size"]
  display --> begin(["Begin"])
  passages -.-> chooser["Passage chooser<br/>opens on the current range"]
  movement -.-> setup["Allow microphone,<br/>download the model"]
  display -.-> preview(["Preview: one rakʿah, looping"])
```

The screen opens where the reader left it last time, from `prayer_prefs`, except the passages ([prepare_screen.dart:124](../../../app/lib/features/prayer/prepare_screen.dart#L124-L178)). The first is the set it was opened on, or else the walk's next set, but never a set of Al-Fātiḥa: Al-Fātiḥa is already recited in every rakʿah, and as the passage every word would stand in two places ([prepare_screen.dart:145](../../../app/lib/features/prayer/prepare_screen.dart#L145-L150)). The second is the first's continuation: as many ayas as the first holds, straight after it, going on into the next sūra when the first ends one ([prayer_plan.dart:135](../../../app/lib/features/prayer/prayer_plan.dart#L135-L154)).

If the database does not answer, the screen says so and offers "Try again" rather than staying blank. One read runs at a time, so a second tap cannot race the first ([prepare_screen.dart:109](../../../app/lib/features/prayer/prepare_screen.dart#L109-L122), [prepare_screen.dart:678](../../../app/lib/features/prayer/prepare_screen.dart#L678-L692)).

- A preset sets the rakʿah count; tapping the chosen preset again clears it, and the count stays ([prepare_screen.dart:212](../../../app/lib/features/prayer/prepare_screen.dart#L212-L219), [prayer_plan.dart:14](../../../app/lib/features/prayer/prayer_plan.dart#L14-L29)).
- Only the first two rakʿahs carry a passage after Al-Fātiḥa. The second can still be set to "same as the first". The rest are Al-Fātiḥa alone ([prayer_plan.dart:64](../../../app/lib/features/prayer/prayer_plan.dart#L64-L68)).
- How the text moves is one choice of three ([prepare_screen.dart:87](../../../app/lib/features/prayer/prepare_screen.dart#L87-L96)). Voice follows the recitation with the pace as its fallback; Steady is the pace alone; Tap moves a word per tap. A reader saved as voice alone, from before, reads as Voice and gets the pace with it ([prepare_screen.dart:172](../../../app/lib/features/prayer/prepare_screen.dart#L172)). The pace runs from 15 to 90 words a minute, in steps of 5 ([prepare_screen.dart:749](../../../app/lib/features/prayer/prepare_screen.dart#L749-L752)).
- Voice is followed only once the microphone is granted and the model is on the phone, and the reader's choice is kept for the day it is. Until then the text moves at the pace, the note says so, and what is missing sits under the choice: an "Allow microphone" button, then the model's download panel from Settings ([prepare_screen.dart:702](../../../app/lib/features/prayer/prepare_screen.dart#L702-L766)), as described in [voice-follow](voice-follow.md#1-the-microphone-is-asked-for-before-the-prayer-never-in-it).
- Only the lines of rakʿah 1 and 2 open the chooser: a plan holds no passage past the second ([prepare_screen.dart:581](../../../app/lib/features/prayer/prepare_screen.dart#L581-L586)).
- "Silence notifications" is a reminder, not a switch. Android only lets an app silence the phone after a permission granted in system settings, and iOS has no way at all, so the reader does it ([prepare_screen.dart:791](../../../app/lib/features/prayer/prepare_screen.dart#L791-L799)).
- The preview sheet runs one rakʿah from its passage, round and round, at the pace when voice or pace is chosen, and never opens the microphone ([prepare_screen.dart:335](../../../app/lib/features/prayer/prepare_screen.dart#L335-L406)).

The sūra list searches by number or by name, in English or Arabic, with the marks folded away so `kafirun` finds al-Kāfirūn, and takes a reference such as `2:255`; a half-typed `2:` already narrows to Al-Baqarah ([sura_picker.dart:36](../../../app/lib/features/index/sura_picker.dart#L36-L67)). Given the database, it also searches the text: ayas whose Arabic, English or French holds the query, and ayas carrying a root typed as letters (`كتب`, `ك ت ب`) or as its transliteration (`k-t-b`). The text is read once and kept in memory, folded so that a reader's spelling meets the muṣḥaf's: the long ā the muṣḥaf writes its own way (a dagger alif, a wāw or yāʾ carrying one) is left out on both sides with every alif, so `الرحمن` finds ٱلرَّحْمَـٰنِ and `الصلاة` finds ٱلصَّلَوٰةَ; Latin loses its marks, so `hmd` finds the root ḥ-m-d. Hits are worked out once per query, with the sūras the screen leaves out already left out, so they never take a place ([aya_search.dart:25](../../../app/lib/features/index/aya_search.dart#L25-L188), [sura_picker.dart:337](../../../app/lib/features/index/sura_picker.dart#L337-L375)). In the passage chooser, with nothing typed, it shows one suggestion as a card with its first aya: the walk's next set for the first rakʿah, the ayas after the first rakʿah's passage for the second. Then "same as rakʿah 1", Al-Fātiḥa only, and the passages recently recited with how long each takes. A dot marks what the rakʿah recites now. A suggestion inside one sūra opens the range step rather than being taken as it is ([passage_chooser.dart:268](../../../app/lib/features/prayer/passage_chooser.dart#L268-L331), [passage_chooser.dart:149](../../../app/lib/features/prayer/passage_chooser.dart#L149-L157)). Al-Fātiḥa is never offered, neither in the list, through a reference, nor among the ayas found, for the same reason it is never the default ([passage_chooser.dart:279](../../../app/lib/features/prayer/passage_chooser.dart#L279)).

Choosing a sūra opens the range step: the whole sūra when it has 20 ayas or fewer, the three ayas after the passage last recited from it, or its first three ([passage_chooser.dart:161](../../../app/lib/features/prayer/passage_chooser.dart#L161-L174)). A reference opens on exactly the aya it names. A rakʿah that already has a passage in one sūra opens the chooser straight on that range, because changing how many ayas it recites is the common change ([passage_chooser.dart:180](../../../app/lib/features/prayer/passage_chooser.dart#L180-L190)). The range step is the sūra as text, each aya with its number: tap the first aya, then the last, and the hint above says which tap is next ([passage_chooser.dart:454](../../../app/lib/features/prayer/passage_chooser.dart#L454-L463)). Over the text, a thin bar shows the range inside the whole sūra and scrolls to where it is tapped, beside how many ayas the range is, how long it takes at the chosen pace, counted in the corpus's words as Prepare counts them, and its juz. Under the text, chips set the range to three ayas, to about a minute, or to the whole of a short sūra ([passage_chooser.dart:472](../../../app/lib/features/prayer/passage_chooser.dart#L472-L618), [passage_chooser.dart:622](../../../app/lib/features/prayer/passage_chooser.dart#L622-L669)). The text scrolls to the range when the step opens.

```mermaid
flowchart LR
  open(["Chooser opens"]) --> has{"Rakʿah has a passage<br/>in one sūra?"}
  has -->|yes| range["Range step,<br/>scrolled to the range"]
  has -->|no| list["Suggestions + sūra list<br/>Al-Fātiḥa not offered"]
  list -->|choose a sūra| range
  range -->|Change| list
  range -->|tap first, then last| range
  range -->|Recite| done(["Back to the preparation"])
```

#### What is written, and when

The prayer screen writes nothing: it runs inside the prayer, where no moment is safe for a write ([prayer_screen.dart:20](../../../app/lib/features/prayer/prayer_screen.dart#L20-L33)). It reports the furthest rakʿah reached and any pinched Arabic size through a `PrayerOutcome`. The preparation writes when the reader comes back, however they left, then closes ([prepare_screen.dart:288](../../../app/lib/features/prayer/prepare_screen.dart#L288-L333)):

- `prayer_prefs`: how this prayer was prepared, so the next starts the same way. Written before the prayer too. Device-local ([db.dart:678](../../../app/lib/data/db.dart#L746-L757)).
- `prayer_history`: one row for each passage a reached rakʿah recited, for "recently recited". Device-local ([db.dart:696](../../../app/lib/data/db.dart#L764-L769)).
- [`recordSetPrayed`](../../../app/lib/data/db.dart#L445) for the credited set, only if a reached rakʿah recited it. The credited set is the one Prepare was opened on, or else the walk's next set ([prepare_screen.dart:186](../../../app/lib/features/prayer/prepare_screen.dart#L186)). It inserts the set (ignored if it exists), the prayer, and one `set_prayed` op that carries the range and the derived id.

A prayer that recites some other passage leaves only the history behind. A prayer the reader never returns from is not counted, and a preparation left before Begin is no prayer at all. The count may be short; it is never invented.

### 10. The recitation, and what stays on disk

The reading screen hands the recitation the whole sūra it shows, in the reciter the reader chose ([ADR 0025](../../adr/0025-the-reader-recites-the-whole-sura-and-streams-what-is-not-on-disk.md)). Opening another word of the same sūra keeps the player, so a recitation runs on while the reader walks. The play button in the bar recites from the open word to the end of the sūra; held, it starts again from the sūra's first aya.

What the next press does after a pause is whatever the reader touched last ([ADR 0030](../../adr/0030-play-carries-on-from-what-the-reader-touched-last.md)). A paused recitation resumes where it stopped. A word tapped after the pause becomes where it starts instead. A word long-pressed while the recitation plays is heard, and the recitation waits, paused at the word it had reached; a word long-pressed while it is paused moves nothing. `SetAudio` holds this as one value, [`Resume`](../../../app/lib/data/audio.dart#L460-L474), beside the place the recitation has reached, which follows the highlight. Two settings turn either rule back to how it was, and a build can change their defaults with `--dart-define=WIRD_OPEN_AFTER_PAUSE` and `WIRD_HEAR_WHILE_RECITING`.

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle --> Reciting: play
  Reciting --> Held: pause, or a word long-pressed
  Held --> Held: a word long-pressed
  Held --> Touched: a word tapped
  Touched --> Touched: another word tapped
  Held --> Reciting: play, from the place
  Touched --> Reciting: play, from the word
  Reciting --> Idle: the end, or stop
  Held --> Idle: stop
  Touched --> Idle: stop
```

A file on disk plays from disk. Anything else is handed to the player as its public URL and fetched as it plays, the same runtime fetch a download is, with nothing kept (`AudioCache.sourceFor` in [audio.dart](../../../app/lib/data/audio.dart)). So any aya or word of the sūra answers at once online. A reader who hears words alone hears the word voice, fetched if it is not on disk; a word whose own file will not load plays its stretch of the reciter's aya instead. An aya that cannot be reached ends the recitation and turns the bar off rather than leaving it lit over silence.

```mermaid
flowchart LR
  press(["play, hold, aya number,<br/>or a word"]) --> own["Recitation._own<br/>the bar"]
  own --> run["SetAudio._run<br/>turn, notifiers, errors"]
  run --> src{"file on disk?"}
  src -->|yes| file["AudioSource.file"]
  src -->|no| url["AudioSource.uri<br/>fetched as it plays"]
```

What stays on disk is the open aya and the [`aheadAyas`](../../../app/lib/data/audio.dart#L166) after it, pinned, plus whatever the player is holding. A reader who hears words alone gets the open aya's words first ([`windowPaths`](../../../app/lib/data/audio.dart#L171-L184)). The window moves when the reader opens a word outside it. It is never the whole sūra: Al-Baqarah alone is larger than the cache's cap. Downloads land under a `.part` name and are renamed when whole, so a half-written file is never taken for a cached one.

### 11. What progress counts

Screen 1d replays the walk to count finished sets ([sets.dart:498](../../../app/lib/data/sets.dart#L498-L533)), instead of counting rows in `sets`. A set prayed twice and never marked is not a finished set. The prayer tile counts every recorded prayer, on the walk or not, and is labelled "prayers recorded" for that reason ([passage.dart:165](../../../app/lib/features/progress/passage.dart#L165-L171), [progress_screen.dart:157](../../../app/lib/features/progress/progress_screen.dart#L157-L158)).

## Why it is this way

- [ADR 0002](../../adr/0002-set-identity.md) — a set's id is a UUID v5 of its range and order, and one `set_prayed` op records the set and the prayer together.
- [ADR 0003](../../adr/0003-addressable-reader.md) — the reader screen can open any aya, changes in place, and never stacks a second reader.
- [ADR 0006](../../adr/0006-a-passage-is-read-a-set-is-answered-for.md) — a passage is read, a set is answered for: `reading` versus `ayas`, and the lazy list.
- [ADR 0020](../../adr/0020-a-prayer-is-prepared-then-recited-one-rakah-at-a-time.md) — a prayer is prepared first; the set is credited only if a reached rakʿah recited it; the rest stays on the phone.
- [ADR 0031](../../adr/0031-the-reading-list-follows-the-recitation-until-the-reader-takes-it.md) — the list follows the recitation until the reader takes it; no settings.
- [ADR 0031](../../adr/0031-the-reading-list-follows-the-recitation-until-the-reader-takes-it.md) — the list follows the recitation until the reader takes it; no settings.
- [ADR 0001](../../adr/0001-stack.md) — the corpus lives on the phone and the app generates its own sets.

## Go deeper

- [Voice-follow](voice-follow.md) — how the prayer screen follows each rakʿah while the reader recites.
- [Sync](sync.md) — how the outbox carries "understood" and "prayed" to the server.
- [Senses in the app](senses.md) — what the root panel under the passage shows.
- [Sync endpoints](../api/sync-endpoints.md) — where the server checks the derived set id.
- Tour: [A prayer, from tap to Postgres](../../tours/prayer-to-postgres.md).
