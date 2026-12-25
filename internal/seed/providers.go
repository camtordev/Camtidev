package seed

import (
	"context"
	"regexp"
)

// The authors that use django-allauth write the credentials of Google or Facebook in the database, by hand, after the
// installation. Without them the page of the login itself fails as soon as it draws their buttons, so nobody can sign
// in, not even with a password (Django-eCommerce-Website).

// allauthProvider matches a provider of django-allauth among the applications of a project.
var allauthProvider = regexp.MustCompile(`['"]allauth\.socialaccount\.providers\.\w+['"]`)

// allauthApps creates the application of each provider that has none, in the settings or in the database. The
// credentials are of nobody: the sandbox does not reach the provider.
const allauthApps = `
from django.apps import apps
from django.conf import settings
from allauth.socialaccount.models import SocialApp
known = getattr(settings, 'SOCIALACCOUNT_PROVIDERS', {})
for name in settings.INSTALLED_APPS:
    if name.startswith('allauth.socialaccount.providers.'):
        provider = name.split('.')[3]
        own = known.get(provider, {})
        if own.get('APP') or own.get('APPS') or SocialApp.objects.filter(provider=provider).exists():
            continue
        app = SocialApp.objects.create(provider=provider, name=provider, client_id='sandbox', secret='sandbox')
        if apps.is_installed('django.contrib.sites') and hasattr(app, 'sites'):
            from django.contrib.sites.models import Site
            app.sites.set(Site.objects.all())
`

// loginProviders completes the login of a Django project that uses django-allauth. A failure only leaves it as it was.
func (p *Preparer) loginProviders(ctx context.Context, in Input) {
	if in.System.WebFramework() != "django" || !usesAllauth(in.SrcDir) {
		return
	}
	out, err := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c",
		inManageDir+`python manage.py shell -c "$0"`, allauthApps)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "the providers of django-allauth were not completed", "error", err,
			"output", out)
	}
}

func usesAllauth(dir string) bool {
	found := false
	eachSource(dir, func(ext string, read func() []byte) {
		found = found || ext == ".py" && allauthProvider.Match(read())
	})
	return found
}
