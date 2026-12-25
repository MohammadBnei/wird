package store_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MohammadBnei/wird/server/internal/store"
	"github.com/MohammadBnei/wird/server/internal/testenv"
)

// The failure: a reader writes a bug report on a plane, the report takes a
// path of its own to the network instead of the outbox, and it is gone when
// the flush finally happens — or it arrives twice because that second path has
// no op id to be deduplicated by.
func TestAReportFlushedTwiceIsOneReportAndNotTwo(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-once")
	op := reportOp(opID(900), "bug", "the audio stops at the end of the set")

	if got := status(t, db, user, op); got != store.OpApplied {
		t.Fatalf("a report came back %q, so the reader's report never reached anyone", got)
	}
	if got := status(t, db, user, op); got != store.OpDuplicate {
		t.Fatalf("a replayed report came back %q, not duplicate", got)
	}
	sweep(t, db)
	if n := count(t, pool, `SELECT count(*) FROM reports`); n != 1 {
		t.Fatalf("one report written, %d stored: a retried flush is filing the same bug again", n)
	}
}

// The failure: reports are decided one-way, but a report row joins the change
// stream anyway. The device is handed back a row it has no table for, and the
// cursor moves past writes it has not applied while it works out what to do
// with it.
func TestAReportNeverComesBackDownTheChangeStreamOrMovesTheCursor(t *testing.T) {
	db, _ := testenv.Postgres(t)
	user := reader(t, db, "sub-report-oneway")

	land(t, db, user, understood(opID(910), 1001, time.Now()))
	before := pull(t, db, user, "")

	land(t, db, user, reportOp(opID(911), "request", "a way to hide the translation"))

	after := pull(t, db, user, before.Cursor)
	if len(after.Changes) != 0 {
		t.Fatalf("the stream carried %d rows after a report was written: %+v", len(after.Changes), after.Changes)
	}
	if after.Cursor != before.Cursor {
		t.Fatalf("the cursor moved from %q to %q over a write nothing comes back for", before.Cursor, after.Cursor)
	}
}

// The failure: a report starts carrying the reader's practice — the aya they
// were on, the note they had open — because it was convenient to attach, and
// an operator reading reports is now reading somebody's devotion. The table is
// where that is stopped: it has no column to put it in, and the decoder
// refuses a body with a key the table has no room for.
func TestAReportCannotCarryAReadersNotesProgressOrCorpus(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-clean")

	// Both tables a report passes through, because the inbox holds the same
	// text for a sweep interval and a column added there is the same column.
	for table, want := range map[string][]string{
		// category, status and issue_url are the operator's words about a
		// report, never the reader's; locale and sense_hash name a language and
		// a sentence of ours; verdict_root is a root of ours (migration 00011).
		"reports": {"app_version", "body", "category", "corpus_version", "id", "issue_url", "kind", "locale",
			"platform", "screen", "sense_hash", "sense_version", "status", "verdict_root", "written_on"},
		"report_inbox": {"app_version", "body", "corpus_version", "kind", "locale", "platform", "screen",
			"sense_hash", "sense_version", "written_on"},
	} {
		var columns []string
		rows, err := pool.Query(t.Context(),
			`SELECT column_name FROM information_schema.columns WHERE table_name = $1`, table)
		if err != nil {
			t.Fatalf("read the %s columns: %v", table, err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatalf("read the %s columns: %v", table, err)
			}
			columns = append(columns, name)
		}
		slices.Sort(columns)
		if !slices.Equal(columns, want) {
			t.Fatalf("%s carries %v where a report is only %v — a column here is a place somebody's practice can end up", table, columns, want)
		}
	}

	smuggled := store.Op{ClientOpID: opID(920), Kind: "report_written", Body: json.RawMessage(
		`{"kind":"bug","body":"it crashed","app_version":"1.0.0","platform":"ios","screen":"prayer",` +
			`"corpus_version":1,"created_at":"2026-09-23T07:20:00Z","ayah_ids":[1001],"note":"my own words"}`)}
	if got := status(t, db, user, smuggled); got != store.OpRefused {
		t.Fatalf("a report carrying the reader's ayas and note came back %q, so their practice is now in the operator's list", got)
	}

	if n := count(t, pool, `SELECT count(*) FROM report_inbox`); n != 0 {
		t.Fatalf("%d reports stored from a body that was refused", n)
	}
}

// The failure: a verdict cannot name the sense it judged. corpus_version used
// to say it, and the moment senses arrive over HTTP it cannot — two readers on
// one bundle can judge two different sentences and both report the same number
// (docs/adr/0010). So a report carries sense_version.
//
// And the failure adding that column reintroduces: the report column list is
// written out four times between applyReport and sweepReportsSQL. A
// sense_version written into the inbox and forgotten in the sweep's two SELECTs
// or its INSERT is dropped on the way to the table an operator reads, with no
// error anywhere — the same unattributable verdict, with an extra step. So this
// follows the value all the way through the sweep rather than stopping at the
// inbox.
//
// The last assertion is the other direction: a report that does not mention a
// sense is not refused. Every device shipping today sends the old body, the
// app half of this lands after the deploy, and a refusal is permanent.
func TestAVerdictLosesTheSenseItJudgedBetweenTheInboxAndTheReports(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-sense")

	const version = "1-047d1760906cf3723679bc6dd351c0a7"
	land(t, db, user, store.Op{ClientOpID: opID(925), Kind: "report_written", Body: json.RawMessage(
		`{"kind":"improvement","body":"womb is not in this root's sense",` +
			`"app_version":"1.4.0","platform":"android","screen":"root",` +
			`"corpus_version":4,"sense_version":"` + version + `",` +
			`"created_at":"2026-09-28T07:20:00Z"}`)})

	if n := count(t, pool, `SELECT count(*) FROM report_inbox WHERE sense_version = '`+version+`'`); n != 1 {
		t.Fatalf("%d inbox rows name the sense that was judged, so the flush never wrote it", n)
	}
	sweep(t, db)
	if n := count(t, pool, `SELECT count(*) FROM reports WHERE sense_version = '`+version+`'`); n != 1 {
		t.Fatalf("%d reports name the sense that was judged: the sweep moved the report and dropped "+
			"the one field that says which prose the reader was judging", n)
	}

	land(t, db, user, reportOp(opID(926), "bug", "the audio stops at the end of the set"))
	sweep(t, db)
	if n := count(t, pool, `SELECT count(*) FROM reports WHERE sense_version = ''`); n != 1 {
		t.Fatalf("%d reports carry no sense version: a device that does not send one must still "+
			"be heard, and a refusal is permanent", n)
	}
}

// The failure, measured on the first cut of this change: an 82-character
// sense_version came back "refused" with "it does not fit what is already
// recorded", and a refusal is permanent — so the report parked forever and the
// words the reader wrote were lost to say which prose they meant.
//
// sense_version is entirely the device's to set. A CHECK violation is SQLSTATE
// 23514 and classify turns every 23* into OpRefused, so a column constraint on
// this field is a way for one bad string to throw away the only part of a
// report that matters. It is capped in Go instead: a version too long to be
// one of ours is the device not having said, which is what an absent one
// already means.
func TestAVersionTooLongToBeOursThrowsAwayTheReadersWords(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-longversion")

	long := strings.Repeat("f", 200)
	land(t, db, user, store.Op{ClientOpID: opID(927), Kind: "report_written", Body: json.RawMessage(
		`{"kind":"improvement","body":"this sense reads backwards",` +
			`"app_version":"1.4.0","platform":"android","screen":"root",` +
			`"corpus_version":4,"sense_version":"` + long + `",` +
			`"created_at":"2026-09-28T07:20:00Z"}`)})

	if n := count(t, pool, `SELECT count(*) FROM report_inbox WHERE body = 'this sense reads backwards'`); n != 1 {
		t.Fatalf("%d inbox rows carry the report: an over-long version the device chose "+
			"refused the whole thing, and a refusal is permanent", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM report_inbox WHERE sense_version = ''`); n != 1 {
		t.Fatalf("%d rows read the over-long version as 'the device did not say'", n)
	}
}

// The failure: a kind nobody triages, or an empty report, fills the list an
// operator reads — and the reader believes they were heard.
func TestAReportWithNoTextOrAKindNobodyTriagesIsRefused(t *testing.T) {
	db, _ := testenv.Postgres(t)
	user := reader(t, db, "sub-report-kinds")

	for i, op := range []store.Op{
		reportOp(opID(930), "rant", "the whole thing"),
		reportOp(opID(931), "bug", ""),
	} {
		if got := status(t, db, user, op); got != store.OpRefused {
			t.Errorf("report %d came back %q, not refused", i, got)
		}
	}
}

func reportOp(id, kind, body string) store.Op {
	encoded, err := json.Marshal(map[string]any{
		"kind":           kind,
		"body":           body,
		"app_version":    "1.4.0",
		"platform":       "ios",
		"screen":         "prayer",
		"corpus_version": 1,
		"created_at":     time.Now().UTC(),
	})
	if err != nil {
		panic(err)
	}
	return store.Op{ClientOpID: id, Kind: "report_written", Body: encoded}
}

// The failure: a report row carries something that reaches the reader who sent
// it, and an operator reading a private report can name the person who wrote
// it — and from that name read their notes, their progress and when they
// prayed.
//
// Four channels were found here, one under the other, and not one of them was
// a column. The row's id was the op id, and op_log holds that against its
// author. Then the report row and that op_log row were written in one
// transaction, so both row versions carried the same xmin: a system column,
// which to_jsonb does not return, which is why the first version of this test
// passed while a join on xmin named three authors out of three. Then the day
// and time came from the device clock to the microsecond, and the op_log row
// nearest a report in time was its author's. Then the transaction the report
// was given so it would not share one became a gap in the sequence that no
// live row accounted for, sitting one id above its author's op_log row —
// TestAReportsArrivalLeavesNoGapInTheTransactionIds is that one.
//
// So four things are walked here and every one of them has to come up empty:
// the values, now with the system columns among them; the transaction ids, as
// a nearest rather than as an equality, because they are handed out in order
// and sitting beside a reader's op is as good as sharing one; the clock, the
// same way; and the order the rows sit in on disk, which a heap would
// otherwise leave as the order they arrived in. Each is then staged by hand,
// so a walk that has stopped working cannot read as a pass.
//
// WHAT THIS TEST DOES NOT PROVE, and the name used to claim it did: it does
// not prove a report cannot be attributed. A fifth channel is open and this
// test is green beside it. A report op writes op_log and report_inbox and
// nothing else, so once the sweep empties the inbox the reporter's op_log row
// is the only live row carrying its transaction id, while an ordinary write
// shares its id with the row it made. Being alone is the signature, and it is
// carried rather than missing, so none of the four walks below can see it.
// Measured at 3 of 3 reporters and 0 of 6 quiet readers.
//
// Five rounds closed five channels and each fix opened the next, because the
// op is a receipt for the reader having asked. The claim the project keeps is
// the narrow one in docs/adr/0004: the operations view cannot attribute a
// report, and somebody with a SQL prompt can. Do not widen this test's name
// back out without closing channel 5 first.
func TestTheFourClosedChannelsFromAReportToItsAuthorStayClosed(t *testing.T) {
	db, pool := testenv.Postgres(t)

	// Six readers rather than one. A nearest walk always names somebody, so
	// what separates a channel from a coincidence is whether it names the
	// right reader every time.
	type sent struct {
		user, subject, body string
		at                  time.Time
	}
	var reports []sent
	author := map[string]string{}
	readers := map[string]string{}
	for i := range 6 {
		subject := fmt.Sprintf("sub-reporter-%d", i)
		user := reader(t, db, subject)
		land(t, db, user, understood(opID(940+i*10), 1001+i, time.Now()))
		land(t, db, user, keptOp(opID(941+i*10), fmt.Sprintf("reader %d keeps failing fajr", i)))
		body := fmt.Sprintf("report %d: the audio stops at the end of the set", i)
		op := onTheServersClock(t, pool, reportOp(opID(942+i*10), "bug", body))
		land(t, db, user, op)
		reports = append(reports, sent{user, subject, body, clockOf(t, op)})
		author[body] = user
		readers[user] = "the reader's id"
		readers[subject] = "the reader's subject"
	}

	// Nothing is in reports until the sweep puts it there, which is the whole
	// of the change: the write an operator can read happened on a clock, not
	// in the moment any of these readers was talking to the database.
	if n := count(t, pool, `SELECT count(*) FROM reports`); n != 0 {
		t.Fatalf("%d reports were written while their authors were still on the wire", n)
	}
	sweep(t, db)

	for _, r := range reports {
		if trail := reaches(t, pool, reportRow(t, pool, r.body), readers); trail != "" {
			t.Fatalf("a report reaches the person who wrote it: %s", trail)
		}
	}

	// Every report is rewritten under one transaction id, so there is nothing
	// for a report's own id to be nearest to.
	if n := count(t, pool, `SELECT count(DISTINCT xmin::text)::int FROM reports`); n != 1 {
		t.Errorf("%d transaction ids over %d reports: a report that keeps its own sits beside its author's op_log row",
			n, len(reports))
	}
	txids := measured(t, pool, `SELECT body, (xmin::text::bigint)::float8 FROM reports`)
	opTxids := measured(t, pool, `SELECT user_id::text, (xmin::text::bigint)::float8 FROM op_log`)
	if named := namedBy(txids, opTxids, author); len(named) > 1 {
		t.Errorf("the nearest transaction id names the author of %v", named)
	}

	instants := measured(t, pool, `SELECT body, extract(epoch FROM written_on)::float8 FROM reports`)
	opInstants := measured(t, pool, `SELECT user_id::text, extract(epoch FROM applied_at)::float8 FROM op_log`)
	if named := namedBy(instants, opInstants, author); len(named) > 1 {
		t.Errorf("the op_log row nearest a report in time is its author's, for %v", named)
	}

	if disk, byID := order(t, pool, "ctid"), order(t, pool, "id"); !slices.Equal(disk, byID) {
		t.Errorf("the reports sit on disk in %v, which is not their id order %v, so the order they sit in is the order they arrived in",
			disk, byID)
	}

	// tableoid says which table a row is in and nothing about the row — until
	// reports are split across tables, which is the moment it starts saying
	// something about the row that landed in one of them.
	if n := count(t, pool, `SELECT count(DISTINCT tableoid::text)::int FROM reports`); n != 1 {
		t.Errorf("the reports are spread over %d tables, so which table one is in is a fact about it", n)
	}

	// From here the channels are staged by hand, so a walk that has stopped
	// working cannot read as a pass.

	arrived := make([]string, len(reports))
	for i, r := range reports {
		arrived[i] = r.body
	}
	exec(t, pool, rewrittenIn("array_position($1::text[], body)"), arrived)
	if disk := order(t, pool, "ctid"); !slices.Equal(disk, arrived) {
		t.Fatalf("the rows would not sit in the order they arrived (%v), so their order on disk is not being read", disk)
	}
	exec(t, pool, rewrittenIn("id DESC"))
	if disk, byID := order(t, pool, "ctid"), order(t, pool, "id"); slices.Equal(disk, byID) {
		t.Fatal("rows written in the reverse of their id order still read as being in it, so the walk over their order proves nothing")
	}

	// The clock, as it stood before the column became a date: fed the device
	// times the reports arrived carrying, the same walk names every author.
	real := make([]pair, 0, len(reports))
	for _, r := range reports {
		real = append(real, pair{r.body, float64(r.at.UnixNano()) / 1e9})
	}
	if named := namedBy(real, opInstants, author); len(named) != len(reports) {
		t.Fatalf("fed the device times the reports carried, the walk named %d of %d authors, so the walk over the clock proves nothing",
			len(named), len(reports))
	}

	// The value join, as it stood before 00006: the report under its op id.
	var id string
	if err := pool.QueryRow(t.Context(),
		`SELECT id FROM reports WHERE body = $1`, reports[0].body).Scan(&id); err != nil {
		t.Fatalf("read a report id: %v", err)
	}
	exec(t, pool, `INSERT INTO op_log (user_id, client_op_id) VALUES ($1, $2)`, reports[0].user, id)
	if trail := reaches(t, pool, reportRow(t, pool, reports[0].body), readers); trail == "" {
		t.Fatal("a report stored under its op id was not found to reach its author, so the walk over the values proves nothing")
	}

	// The transaction id, as it stood before 00007: a report and an op_log row
	// written together, which leaves both row versions carrying one xmin.
	shared := "a report written inside its author's own transaction"
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("stage a shared transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(),
		`INSERT INTO op_log (user_id, client_op_id) VALUES ($1, gen_random_uuid())`, reports[1].user); err != nil {
		t.Fatalf("stage a shared transaction: %v", err)
	}
	if _, err := tx.Exec(t.Context(), `
		INSERT INTO reports (id, kind, body, app_version, platform, screen, corpus_version, written_on)
		VALUES (gen_random_uuid(), 'bug', $1, '1.4.0', 'ios', 'prayer', 1, current_date)`, shared); err != nil {
		t.Fatalf("stage a shared transaction: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("stage a shared transaction: %v", err)
	}
	if trail := reaches(t, pool, reportRow(t, pool, shared), readers); trail == "" {
		t.Fatal("a report sharing a transaction with an op_log row was not found to reach its author, so the walk over the system columns proves nothing")
	}
}

// onTheServersClock puts the server's own time on a report op. That is the
// case the clock channel is about: a device whose clock is right, flushing
// within two minutes of writing, so that the time the report carries and the
// time its flush landed are the same time read off the same clock.
func onTheServersClock(t *testing.T, pool *pgxpool.Pool, op store.Op) store.Op {
	t.Helper()
	var now time.Time
	if err := pool.QueryRow(t.Context(), `SELECT now()`).Scan(&now); err != nil {
		t.Fatalf("read the server clock: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(op.Body, &fields); err != nil {
		t.Fatalf("reread a report body: %v", err)
	}
	fields["created_at"] = now.UTC()
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("rewrite a report body: %v", err)
	}
	op.Body = encoded
	return op
}

// clockOf is the device time a report op carries, which is what the column
// kept to the microsecond before it became a date.
func clockOf(t *testing.T, op store.Op) time.Time {
	t.Helper()
	var b struct {
		CreatedAt time.Time `json:"created_at"`
	}
	if err := json.Unmarshal(op.Body, &b); err != nil {
		t.Fatalf("reread a report body: %v", err)
	}
	return b.CreatedAt
}

// rewrittenIn is the rewrite the sweep does, with the order it lays the rows
// down in left to the caller, so a test can put them back the way a heap
// leaves them.
func rewrittenIn(order string) string {
	return `
WITH gone AS (DELETE FROM reports RETURNING *)
INSERT INTO reports (id, kind, body, app_version, platform, screen, corpus_version, sense_version, written_on)
SELECT id, kind, body, app_version, platform, screen, corpus_version, sense_version, written_on
  FROM gone ORDER BY ` + order
}

// order is the report bodies as one ordering puts them.
func order(t *testing.T, pool *pgxpool.Pool, by string) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT body FROM reports ORDER BY `+by)
	if err != nil {
		t.Fatalf("read the reports by %s: %v", by, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			t.Fatalf("read the reports by %s: %v", by, err)
		}
		out = append(out, body)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the reports by %s: %v", by, err)
	}
	return out
}

// A pair is one row placed on one measure: what it is, and where it sits.
type pair struct {
	key string
	at  float64
}

func measured(t *testing.T, pool *pgxpool.Pool, sql string) []pair {
	t.Helper()
	rows, err := pool.Query(t.Context(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rows.Close()
	var out []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.key, &p.at); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return out
}

// namedBy takes, for each report, the reader whose op_log row sits nearest it
// on one measure, and answers which reports that names correctly. Some reader
// is always nearest, so one right answer out of six is what a measure that
// carries nothing looks like. A measure that is right more often than that is
// carrying the author.
func namedBy(reports, log []pair, author map[string]string) []string {
	var named []string
	for _, r := range reports {
		best, nearest, tied := "", math.Inf(1), false
		for _, row := range log {
			switch d := math.Abs(row.at - r.at); {
			case d < nearest:
				best, nearest, tied = row.key, d, false
			case d == nearest && row.key != best:
				tied = true
			}
		}
		if !tied && best == author[r.key] {
			named = append(named, r.key)
		}
	}
	slices.Sort(named)
	return named
}

// reportRow is every value the report carrying this body holds.
func reportRow(t *testing.T, pool *pgxpool.Pool, body string) []string {
	t.Helper()
	for _, row := range wholeDatabase(t, pool)["reports"] {
		if row["body"] != body {
			continue
		}
		var values []string
		for _, v := range row {
			values = append(values, v)
		}
		return values
	}
	t.Fatalf("no report carrying %q to walk from", body)
	return nil
}

// reaches walks the whole database outwards from a set of values, stepping
// from any row that holds one of them to everything else that row holds, and
// answers how a target was reached — or "" when nothing connects them.
//
// ponytail: rescans every table per value, over a database holding a few dozen
// rows. Index the rows by value if a seed ever gets large.
func reaches(t *testing.T, pool *pgxpool.Pool, from []string, targets map[string]string) string {
	t.Helper()
	tables := wholeDatabase(t, pool)
	step := map[string]string{}
	prev := map[string]string{}

	var queue []string
	for _, v := range from {
		if linkable(v) && step[v] == "" {
			step[v] = "the report"
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		value := queue[0]
		queue = queue[1:]
		if name, ok := targets[value]; ok {
			return name + " by " + trail(step, prev, value)
		}
		for table, rows := range tables {
			for _, row := range rows {
				if !slices.Contains(slices.Collect(maps.Values(row)), value) {
					continue
				}
				for column, other := range row {
					if !linkable(other) || step[other] != "" {
						continue
					}
					step[other] = table + "." + column
					prev[other] = value
					queue = append(queue, other)
				}
			}
		}
	}
	return ""
}

// A value of eight characters or more is every id, subject and free-text field
// in this schema and none of its fixed words — a kind, a platform, a version.
// Following the short ones would chase coincidences: a corpus version of 1
// matches a set's ordinal, and that set has a reader on it.
//
// A transaction id is followed however short it is: it is four digits in a
// fresh database, and it is exactly the link this test exists to catch.
//
// ponytail: a link built out of a short integer key would slip past this.
// Widen it if the schema ever grows one.
func linkable(v string) bool { return len(v) >= 8 || strings.HasPrefix(v, "tx:") }

func trail(step, prev map[string]string, value string) string {
	var parts []string
	for value != "" {
		parts = append(parts, fmt.Sprintf("%s (%s)", step[value], value))
		value = prev[value]
	}
	slices.Reverse(parts)
	return strings.Join(parts, " <- ")
}

// wholeDatabase reads every row of every table as text, so a walk over values
// does not have to know what any of the columns mean.
//
// to_jsonb returns the columns and only the columns, which is what let a join
// on xmin stand while this test passed. The system columns are added by hand,
// each spelled so that it can only match the same system column: a transaction
// id is the database's own and matches across tables, which is the channel; a
// ctid is a place in one table's heap and means nothing in another's; a
// tableoid names the table. xmax is left out because it is zero on every row
// that is not being deleted, so following it would join everything to
// everything.
func wholeDatabase(t *testing.T, pool *pgxpool.Pool) map[string][]map[string]string {
	t.Helper()
	names, err := pool.Query(t.Context(),
		`SELECT table_name FROM information_schema.tables
		  WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatalf("list the tables: %v", err)
	}
	var tables []string
	for names.Next() {
		var name string
		if err := names.Scan(&name); err != nil {
			t.Fatalf("list the tables: %v", err)
		}
		tables = append(tables, name)
	}
	if err := names.Err(); err != nil {
		t.Fatalf("list the tables: %v", err)
	}

	out := map[string][]map[string]string{}
	for _, table := range tables {
		rows, err := pool.Query(t.Context(), fmt.Sprintf(`
			SELECT to_jsonb(t) || jsonb_build_object(
			         'xmin', 'tx:' || t.xmin::text,
			         'ctid', 'ctid:%[1]s:' || t.ctid::text,
			         'tableoid', 'table:' || t.tableoid::text)
			  FROM %[1]s t`, table))
		if err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		for rows.Next() {
			var row map[string]any
			if err := rows.Scan(&row); err != nil {
				t.Fatalf("read %s: %v", table, err)
			}
			cells := map[string]string{}
			for column, value := range row {
				if value != nil {
					cells[column] = fmt.Sprint(value)
				}
			}
			out[table] = append(out[table], cells)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		rows.Close()
	}
	return out
}

// The failure: a report's write spends a transaction id of its own, and the
// rewrite that follows leaves that id carried by no live row anywhere — a gap
// in the sequence, sitting immediately above the op_log row of the reader who
// caused it. Walking the gaps then names every reporter, out of a plain
// SELECT, with no statement log and no superuser. Measured at three of three
// before the inbox, and the daily rewrite that was supposed to mitigate it
// took it from two of three to three of three by turning the last report's
// transaction into a gap like the rest.
//
// Transaction ids are the whole server's, so another database on it can spend
// one right after a reporter's op and look like that gap: CI's jobs share a
// server. A leak in the write path is there on every try and a neighbour
// rarely is, so one clean try passes.
//
// ponytail: a leak that shows only sometimes can pass too. Catching it needs a
// Postgres that no other job uses.
func TestAReportsArrivalLeavesNoGapInTheTransactionIds(t *testing.T) {
	const tries = 10
	db, pool, named := reportersInGaps(t)
	for try := 1; named && try < tries; try++ {
		db, pool, named = reportersInGaps(t)
	}
	if named {
		t.Errorf("in %d tries out of %d a gap in the transaction ids names a reader who reported, so a report still says when its author flushed", tries, tries)
	}

	// Staged by hand, so a walk that has stopped working cannot read as a
	// pass: a report written the way it used to be, in a transaction of its
	// own after its author's op, with the table rewritten afterwards so that
	// transaction is left carried by nothing.
	staged := reader(t, db, "sub-gap-staged")
	land(t, db, staged, understood(opID(1030), 3001, time.Now()))
	exec(t, pool, `INSERT INTO op_log (user_id, client_op_id) VALUES ($1, gen_random_uuid())`, staged)
	exec(t, pool, `
		INSERT INTO reports (id, kind, body, app_version, platform, screen, corpus_version, written_on)
		VALUES (gen_random_uuid(), 'bug', 'a report written in a transaction of its own',
		        '1.4.0', 'ios', 'prayer', 1, current_date)`)
	exec(t, pool, rewrittenIn("id"))
	if !slices.Contains(namedByGaps(t, pool), staged) {
		t.Fatal("a report written in a transaction of its own was not found by the walk over the gaps, so the walk proves nothing")
	}
}

// reportersInGaps has readers report in a database of their own, sweeps, and
// says whether a gap names one of the reporters.
func reportersInGaps(t *testing.T) (*store.Store, *pgxpool.Pool, bool) {
	t.Helper()
	db, pool := testenv.Postgres(t)

	// Readers who never report, so that naming a reporter is a fact about
	// reporting rather than about being one of the readers here at all.
	for i := range 3 {
		user := reader(t, db, fmt.Sprintf("sub-gap-quiet-%d", i))
		land(t, db, user, understood(opID(1000+i), 1001+i, time.Now()))
	}
	reporters := map[string]bool{}
	for i := range 3 {
		user := reader(t, db, fmt.Sprintf("sub-gap-reporter-%d", i))
		land(t, db, user, understood(opID(1010+i), 2001+i, time.Now()))
		land(t, db, user, reportOp(opID(1020+i), "bug", fmt.Sprintf("report %d: the audio stops", i)))
		reporters[user] = true
	}
	sweep(t, db)

	return db, pool, slices.ContainsFunc(namedByGaps(t, pool), func(user string) bool { return reporters[user] })
}

// The failure: a report is written to the table an operator reads at the
// moment its author is on the wire, so whatever that write leaves behind — a
// transaction id, a place on disk, a gap — is adjacent to that author. Nothing
// about a report reaches reports until a sweep puts it there.
func TestNoReportReachesTheOperatorsTableUntilTheSweepRunsOnItsOwnClock(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-sweep")

	land(t, db, user, reportOp(opID(1040), "request", "a way to hide the translation"))
	if n := count(t, pool, `SELECT count(*) FROM reports`); n != 0 {
		t.Fatalf("%d reports were written while their author was still talking to the database", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM report_inbox`); n != 1 {
		t.Fatalf("the inbox holds %d reports where one was sent, so the report is nowhere", n)
	}

	sweep(t, db)
	if n := count(t, pool, `SELECT count(*) FROM reports`); n != 1 {
		t.Fatalf("the sweep left %d reports, so what somebody wrote is not in front of an operator", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM report_inbox`); n != 0 {
		t.Fatalf("%d reports are still in the inbox after a sweep, where they carry their author's transaction id", n)
	}
}

// The failure: the sweep only does work when a report is waiting, so the
// transaction id every report carries moves exactly when one arrived. That is
// the same channel as before, one sweep interval wide, and the fix for it is
// that the tick is a fact about the clock and never about reports.
func TestTheSweepRewritesTheReportsOnTicksWhenNothingArrived(t *testing.T) {
	db, pool := testenv.Postgres(t)
	user := reader(t, db, "sub-report-idle-sweep")

	land(t, db, user, reportOp(opID(1050), "bug", "the audio stops at the end of the set"))
	sweep(t, db)
	first := txid(t, pool)

	sweep(t, db)
	if second := txid(t, pool); second == first {
		t.Fatalf("a tick with nothing waiting left the reports under transaction %d, so the id on a report says which tick it came in on", first)
	}
}

// txid is the one transaction id every report row carries.
func txid(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var ids []int64
	rows, err := pool.Query(t.Context(), `SELECT DISTINCT xmin::text::bigint FROM reports`)
	if err != nil {
		t.Fatalf("read the reports transaction id: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("read the reports transaction id: %v", err)
		}
		ids = append(ids, id)
	}
	if len(ids) != 1 {
		t.Fatalf("the reports carry %d transaction ids where they all carry the sweep's one", len(ids))
	}
	return ids[0]
}

// namedByGaps takes every transaction id a live row anywhere in the schema
// carries, finds the ids in between that nothing carries, and answers which
// readers hold the op_log row immediately below one. A write that spends a
// transaction and leaves nothing behind it puts its author one row down.
func namedByGaps(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	tables := wholeDatabase(t, pool)

	live := map[int64]bool{}
	owner := map[int64]string{}
	for table, rows := range tables {
		for _, row := range rows {
			id, err := strconv.ParseInt(strings.TrimPrefix(row["xmin"], "tx:"), 10, 64)
			if err != nil {
				continue
			}
			live[id] = true
			if table == "op_log" {
				owner[id] = row["user_id"]
			}
		}
	}
	ids := slices.Sorted(maps.Keys(live))

	var named []string
	for i := 1; i < len(ids); i++ {
		// Only a short run of unaccounted ids is a gap worth walking: a long
		// one is another database on the same cluster spending its own.
		if ids[i]-ids[i-1] > 64 {
			continue
		}
		for gap := ids[i-1] + 1; gap < ids[i]; gap++ {
			if user, ok := owner[gap-1]; ok && !slices.Contains(named, user) {
				named = append(named, user)
			}
		}
	}
	return named
}
