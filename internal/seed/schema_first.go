package seed

import (
	"context"
	"path/filepath"
)

// inVenv puts first the programs of the virtual environment that Railpack creates.
const inVenv = `PATH="/app/.venv/bin:$PATH"; `

// inManageDir goes to the folder of manage.py, which is not always the root of the project.
const inManageDir = inVenv + `m=$(find . -maxdepth 3 -name manage.py -not -path "*/.venv/*" | sort | head -n 1); ` +
	`cd "$(dirname "${m:-./manage.py}")"; `

// djangoUser creates the test user with the user model of the project and its own password hash; one that the commands
// of the project created stays as it is. A role named like an administrator can enter the panel, and one
// named like a group of the project is in it: the code often takes the first group of the user.
const djangoUser = inManageDir + `python manage.py shell -c "
import os, re
from django.contrib.auth import get_user_model
U = get_user_model()
login, name = os.environ['BUNJI_LOGIN'], os.environ['BUNJI_NAME']
key = U.USERNAME_FIELD
if not U.objects.filter(**{key: login}).exists():
    names = {f.name for f in U._meta.get_fields()}
    u = U(**{key: login})
    if 'email' in names and key != 'email':
        u.email = login if '@' in login else login + '@example.test'
    if 'username' in names and key != 'username':
        u.username = name
    if 'first_name' in names:
        u.first_name = name
    if re.search('admin|staff|super', os.environ['BUNJI_ROLE'], re.I):
        for flag in {'is_staff', 'is_superuser'} & names:
            setattr(u, flag, True)
    u.set_password(os.environ['BUNJI_PASSWORD'])
    u.save()
    if 'groups' in names:
        from django.contrib.auth.models import Group
        for group in Group.objects.all():
            if group.name.lower() in {os.environ['BUNJI_ROLE'].lower(), login.lower().split('@')[0]}:
                u.groups.add(group)
print('bunji-user-ok')
"`

// schemaCommand returns the command that creates the tables of a framework, or "". Unlike the seeders, the commands of
// config.yml do not replace it: they need the tables too, and applying the migrations twice does nothing.
func schemaCommand(framework, src string) string {
	switch framework {
	case "django":
		return inManageDir + "python manage.py migrate --noinput --run-syncdb"
	case "flask":
		if exists(filepath.Join(src, "migrations", "env.py")) {
			return inVenv + "flask db upgrade"
		}
	case "rails":
		return railsSchema
	}
	return ""
}

// createSchema applies the migrations of the frameworks that do not do it when they start. A failure is a warning: the
// project may create its tables in another way, and the commands that need them say so when they fail.
func (p *Preparer) createSchema(ctx context.Context, in Input, rep *Report) {
	if in.System.WebFramework() == "flask" {
		p.createFlaskTables(ctx, in, rep)
	}
	command := schemaCommand(in.System.WebFramework(), webDir(in))
	if command == "" {
		return
	}
	p.deps.Logger.InfoContext(ctx, "migrations", "framework", in.System.WebFramework())
	out, err := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", command)
	run := CommandRun{Command: command, OK: err == nil}
	if err != nil {
		run.Error = lastLine(out, err)
		rep.Warnings = append(rep.Warnings, "migrations not applied: "+run.Error)
		p.deps.Logger.WarnContext(ctx, "migrations not applied", "error", run.Error)
	}
	rep.Commands = append(rep.Commands, run)
}

// railsSchema creates the tables of Rails. The task that also loads the seeds is of version 6: before it they go apart.
const railsSchema = "bundle exec rake db:prepare || { bundle exec rake db:migrate && " +
	"{ bundle exec rake db:seed || echo 'seeds not loaded'; }; }"
