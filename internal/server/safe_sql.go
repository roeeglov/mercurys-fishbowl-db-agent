package server

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// IsReadOnly enforces that a SQL string is a single, read-only statement.
//
// Defense in depth (the MySQL user is also SELECT-only granted): the agent
// rejects anything that is not a lone SELECT/WITH…SELECT. Rules:
//   - leading comments (-- … , # … , /* … */) are stripped, then
//   - the effective statement must begin with SELECT or WITH,
//   - no semicolons (single statement only — blocks `SELECT 1; DROP …`),
//   - no inline comments (-- , # , /*) after the start (injection vectors),
//   - no write/DDL/file keywords anywhere (INSERT/UPDATE/DELETE/DROP/…/INTO OUTFILE).
//
// Returns nil if the statement is allowed, or an error describing the violation.
func IsReadOnly(raw string) error {
	s := stripLeadingComments(strings.TrimSpace(raw))
	if s == "" {
		return errors.New("empty query")
	}
	if strings.Contains(s, ";") {
		return errors.New("semicolons are not allowed (single statement only)")
	}
	if strings.Contains(s, "--") || strings.Contains(s, "/*") || strings.Contains(s, "#") {
		return errors.New("inline comments are not allowed")
	}
	if !startRe.MatchString(s) {
		return errors.New("only read-only SELECT/WITH queries are allowed")
	}
	if m := forbiddenRe.FindString(s); m != "" {
		return fmt.Errorf("forbidden keyword in query: %s", strings.ToUpper(m))
	}
	return nil
}

var (
	// statement must start with SELECT or WITH, as a whole word.
	startRe = regexp.MustCompile(`(?i)^(SELECT|WITH)\b`)

	// any write/DDL/control/file keyword as a whole word → reject.
	forbiddenRe = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|DROP|ALTER|TRUNCATE|CALL|GRANT|REVOKE|CREATE|REPLACE|RENAME|MERGE|LOAD|INTO|OUTFILE|DUMPFILE|LOCK|UNLOCK|HANDLER|SET|EXECUTE|PREPARE|DEALLOCATE|FLUSH|SHUTDOWN|KILL|INSTALL|UNINSTALL)\b`)
)

// stripLeadingComments removes any run of leading whitespace + comments so a
// statement prefixed by a comment is still recognized as starting with SELECT.
func stripLeadingComments(s string) string {
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "--"), strings.HasPrefix(s, "#"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return ""
			}
			s = s[i+1:]
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return ""
			}
			s = s[i+2:]
		default:
			return s
		}
	}
}
