package migrate

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// These are the catalog additions for each released, pre-checksum migration.
// Keep them independent of executable SQL. Never replay a file to infer history.
//
//go:embed legacy.txt
var legacyCatalog string

const inspectSQL = `WITH relations AS (
 SELECT oid, relname, relkind, relrowsecurity FROM pg_class
 WHERE relnamespace=current_schema()::regnamespace
 AND relname IN ('users','servers','subscriptions','payments','payment_applications','node_clients')
)
SELECT relname || ' table ' || relkind::text || ' rls=' || relrowsecurity FROM relations
UNION ALL
SELECT relname || '.' || a.attname || ' ' || format_type(a.atttypid,a.atttypmod)
 || CASE WHEN a.attnotnull THEN ' NOT NULL' ELSE '' END
 || COALESCE(' DEFAULT ' || pg_get_expr(d.adbin,d.adrelid),'')
FROM relations r JOIN pg_attribute a ON r.oid=a.attrelid
LEFT JOIN pg_attrdef d ON d.adrelid=r.oid AND d.adnum=a.attnum
WHERE a.attnum>0 AND NOT a.attisdropped
UNION ALL
SELECT relname || ' ' || pg_get_constraintdef(c.oid) FROM relations r
JOIN pg_constraint c ON c.conrelid=r.oid WHERE c.contype <> 'n'
UNION ALL
SELECT relname || ' ' || replace(pg_get_indexdef(i.indexrelid),' ON ' || quote_ident(current_schema()) || '.', ' ON ')
 || CASE WHEN i.indisvalid AND i.indisready THEN '' ELSE ' INVALID' END
FROM relations r JOIN pg_index i ON i.indrelid=r.oid
UNION ALL
SELECT relname || ' trigger ' || tgname FROM relations r JOIN pg_trigger t ON t.tgrelid=r.oid WHERE NOT t.tgisinternal
ORDER BY 1`

func verifySchema(ctx context.Context, tx pgx.Tx, files []migration, recorded, baseline int) error {
	rows, err := tx.Query(ctx, inspectSQL)
	if err != nil {
		return err
	}
	actual, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if len(actual) == 0 {
		if recorded != 0 || baseline != 0 {
			return errors.New("no application tables found for the requested history; check the database and schema")
		}
		return nil
	}
	requested := max(baseline, recorded)
	expected := map[string]bool{}
	var version, nearest int
	var differences []string
	catalog := strings.ReplaceAll(legacyCatalog, "\r\n", "\n")
	for _, block := range strings.Split("\n"+strings.TrimSpace(catalog), "\n[") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		header, body, _ := strings.Cut(block, "]\n")
		version++
		if version > len(files) {
			break
		}
		f := files[version-1]
		if f.version != version || header != fmt.Sprintf("%d %s", version, f.checksum) {
			return fmt.Errorf("cannot verify legacy schema with %s; restore the published migrations", f.name)
		}
		if version == 2 {
			delete(expected, "subscriptions.vless_uuid uuid NOT NULL DEFAULT gen_random_uuid()")
		}
		for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
			expected[line] = true
		}
		diff := compare(expected, actual)
		if requested != 0 && requested != version {
			continue
		}
		if len(diff) != 0 {
			if nearest == 0 || len(diff) < len(differences) {
				nearest = version
				differences = diff
			}
			continue
		}
		if requested == 0 {
			return fmt.Errorf("existing schema matches version %d but history is empty; verify the backup and data migrations, then run with -baseline %d", version, version)
		}
		return nil
	}
	if nearest == 0 {
		return fmt.Errorf("unsupported baseline %d; only verified legacy versions 1 through 5 can be adopted", requested)
	}
	return fmt.Errorf("incompatible or incomplete schema at version %d (%s); compare with %s and repair the schema before retrying", nearest, strings.Join(differences[:min(4, len(differences))], ", "), files[nearest-1].name)
}

func compare(expected map[string]bool, actual []string) []string {
	missing := make(map[string]bool, len(expected))
	for line := range expected {
		missing[line] = true
	}
	var diff []string
	for _, line := range actual {
		if !missing[line] {
			// Avoid reporting defaults or expressions supplied by an unknown database.
			diff = append(diff, "unexpected definition on "+strings.Fields(line)[0])
		}
		delete(missing, line)
	}
	for line := range missing {
		diff = append(diff, "missing "+line)
	}
	sort.Strings(diff)
	return diff
}
