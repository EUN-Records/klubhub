package retention_test

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// guestTables reads the tables the installer leaves empty in backups with
// PROMOTER_BACKUP_GUESTS=false.
func guestTables(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile("../../../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^GUEST_TABLES="([^"]+)"$`).FindSubmatch(src)
	if m == nil {
		t.Fatal("GUEST_TABLES not found in scripts/install.sh")
	}
	return strings.Fields(string(m[1]))
}

// TestGuestTablesCoverTheSchema fails when a migration adds a table that
// would put guest data back into guest-free backups, or that points at a
// left-out table and so would break the restore.
func TestGuestTablesCoverTheSchema(t *testing.T) {
	newStack(t)
	tables := guestTables(t)
	rows, err := testDB.Owner.Query(context.Background(), `
	  SELECT DISTINCT c.table_name::text FROM information_schema.columns c
	  WHERE c.table_schema = 'public' AND (c.column_name LIKE '%\_enc' OR c.column_name LIKE '%\_bidx')
	    AND EXISTS (SELECT 1 FROM information_schema.columns e
	      WHERE e.table_schema = 'public' AND e.table_name = c.table_name AND e.column_name = 'event_id')
	  UNION
	  SELECT conrelid::regclass::text FROM pg_constraint WHERE contype = 'f' AND confrelid::regclass::text = ANY ($1)`, tables)
	if err != nil {
		t.Fatal(err)
	}
	need, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range need {
		if !slices.Contains(tables, n) {
			t.Errorf("%s holds or points at guest data: add it to GUEST_TABLES in scripts/install.sh", n)
		}
	}
	for _, name := range tables {
		if count(t, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, name) != 1 {
			t.Errorf("GUEST_TABLES names %s, which does not exist: pg_dump would ignore it silently", name)
		}
	}
}

// TestErasedGuestsAreNotInGuestFreeBackup backs up a live event, erases it,
// restores the backup and finds no names.
func TestErasedGuestsAreNotInGuestFreeBackup(t *testing.T) {
	s := newStack(t)
	a := s.newOrg(t)
	sd := a.seed("Klubnacht")
	ctx := context.Background()

	var sealed []string // the encrypted names, as pg_dump writes them
	if err := testDB.Owner.QueryRow(ctx, `SELECT array_agg(encode(x, 'hex')) FROM (
	  SELECT name_enc AS x FROM guests WHERE event_id = $1
	  UNION ALL SELECT buyer_name_enc FROM orders WHERE event_id = $1 AND buyer_name_enc IS NOT NULL
	  UNION ALL SELECT attendee_name_enc FROM order_positions WHERE event_id = $1
	  UNION ALL SELECT submitter_contact_enc FROM guest_allocations WHERE event_id = $1 AND submitter_contact_enc IS NOT NULL) s`,
		sd.ev.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	run := func(cmd ...string) string {
		t.Helper()
		out, err := testDB.Exec(ctx, cmd...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	full := run("pg_dump", "-U", "klubhub", "promoter_test")
	dump := []string{"pg_dump", "-U", "klubhub", "-f", "/tmp/backup.sql"}
	for _, name := range guestTables(t) {
		dump = append(dump, "--exclude-table-data=public."+name)
	}
	run(append(dump, "promoter_test")...)
	backup := run("cat", "/tmp/backup.sql")
	for _, x := range sealed {
		if !strings.Contains(full, x) {
			t.Fatal("a full backup should hold the names: this test no longer looks for the right thing")
		}
		if strings.Contains(backup, x) {
			t.Error("the guest-free backup holds a guest's data")
		}
	}

	if rec := a.purge(a.owner(), sd.ev.ID, sd.ev.Title); rec.Code != 200 {
		t.Fatalf("purge: %d %s", rec.Code, rec.Body)
	}

	run("createdb", "-U", "klubhub", "restored")
	t.Cleanup(func() { _, _ = testDB.Exec(ctx, "dropdb", "-U", "klubhub", "restored") })
	run("psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-U", "klubhub", "-d", "restored", "-f", "/tmp/backup.sql")
	ask := func(sql string) string {
		return strings.TrimSpace(run("psql", "-X", "-tA", "-U", "klubhub", "-d", "restored", "-c", sql))
	}
	for _, name := range guestTables(t) {
		if n := ask("SELECT count(*) FROM " + name); n != "0" {
			t.Errorf("restored %s has %s rows, want 0", name, n)
		}
	}
	if n := ask("SELECT count(*) FROM events WHERE id = '" + sd.ev.ID.String() + "'"); n != "1" {
		t.Errorf("the event itself should be restored, got %s", n)
	}
}
