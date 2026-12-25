package synth

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

var (
	// doneAt matches the moment when an account was confirmed, which is empty until its person does it.
	doneAt = regexp.MustCompile(`(?i)^(?:e?_?mail_?)?(?:verified|confirmed|activated|approved)_?(?:at|on)$`)
	// lockedAt matches the moment since or until when an account is closed.
	lockedAt = regexp.MustCompile(`(?i)^(?:locked|blocked|banned|suspended|disabled|deactivated)_?(?:at|until|on)$`)
)

// letIn leaves the accounts of the test users as the ones of people who already use the application: confirmed, active
// and not locked. The table is the one of the users or another with what the application keeps of each one, such as a
// profile (Django-eCommerce-Website asks there whether the address was verified); by is its column with the user. A
// change that the table does not take is left out: the user may enter anyway.
func letIn(ctx context.Context, cfg Config, t Table, by string, owners []owner) {
	d := dialect{cfg.Engine}
	var sets []string
	for _, c := range t.Columns {
		name := d.ident(c.Name)
		switch {
		case activeColumn.MatchString(c.Name) && isFlag(c):
			sets = append(sets, name+"="+d.boolean(true))
		case by == t.PK[0] && openWord(c) != "":
			sets = append(sets, name+"="+d.literal(openWord(c)))
		case doneAt.MatchString(c.Name) && momentOf(c) != "":
			sets = append(sets, name+"=COALESCE("+name+", CURRENT_TIMESTAMP)")
		case lockedAt.MatchString(c.Name) && c.Nullable:
			sets = append(sets, name+"=NULL")
		}
	}
	if len(sets) == 0 {
		return
	}
	ids := make([]string, len(owners))
	for i, o := range owners {
		ids[i] = o.id
	}
	_, _ = cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE %s IN (%s)", d.ident(t.Name),
		strings.Join(sets, ", "), d.ident(by), strings.Join(ids, ", ")))
}
