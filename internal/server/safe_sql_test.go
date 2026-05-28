package server

import "testing"

func TestIsReadOnly_Allowed(t *testing.T) {
	cases := []string{
		"SELECT COUNT(*) FROM part",
		"select id, num from part where dateLastModified > ? limit ?",
		"  SELECT 1  ",
		"/* leading block comment */ SELECT 1",
		"-- leading line comment\nSELECT id FROM customer",
		"# leading hash comment\nSELECT 1",
		"WITH cte AS (SELECT id FROM so) SELECT * FROM cte",
		"SELECT id, num, description, typeId, uomId, upc, activeFlag, stdCost,\n weight, height, width, len, details, dateCreated, dateLastModified, customFields\n FROM part WHERE dateLastModified > ? ORDER BY dateLastModified ASC LIMIT ?",
	}
	for _, sql := range cases {
		if err := IsReadOnly(sql); err != nil {
			t.Errorf("expected allowed, got error %q for: %s", err, sql)
		}
	}
}

func TestIsReadOnly_Rejected(t *testing.T) {
	cases := []struct {
		name string
		sql  string
	}{
		{"empty", "   "},
		{"semicolon injection", "SELECT 1; DROP TABLE part"},
		{"trailing semicolon", "SELECT 1;"},
		{"update", "UPDATE part SET description='x' WHERE id=1"},
		{"delete", "DELETE FROM part"},
		{"insert", "INSERT INTO part (num) VALUES ('x')"},
		{"drop", "DROP TABLE part"},
		{"truncate", "TRUNCATE part"},
		{"call proc", "CALL some_proc()"},
		{"grant", "GRANT SELECT ON sandbox.* TO 'x'"},
		{"select into outfile", "SELECT * FROM part INTO OUTFILE '/tmp/x'"},
		{"inline line comment", "SELECT * FROM part -- sneaky"},
		{"inline block comment", "SELECT * /* x */ FROM part"},
		{"not select", "SHOW TABLES"},
		{"set", "SET @x = 1"},
		{"update inside (whole word)", "select * from part where 1=1 UPDATE"},
	}
	for _, c := range cases {
		if err := IsReadOnly(c.sql); err == nil {
			t.Errorf("[%s] expected rejection, got nil for: %s", c.name, c.sql)
		}
	}
}

// Column/table names that merely contain a forbidden substring must NOT trip
// the whole-word matcher (e.g. "load_date", "update_time", "offset").
func TestIsReadOnly_NoFalsePositiveOnSubstrings(t *testing.T) {
	cases := []string{
		"SELECT load_date FROM part",
		"SELECT update_time, created FROM customer",
		"SELECT id FROM so ORDER BY id LIMIT 100 OFFSET 50",
		"SELECT setting_value FROM config_view",
	}
	for _, sql := range cases {
		if err := IsReadOnly(sql); err != nil {
			t.Errorf("false positive: %q for: %s", err, sql)
		}
	}
}
