package mount_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const djangoRoot = `from django.contrib import admin
from django.urls import path, include, re_path

urlpatterns = [
    path('admin/', admin.site.urls),
    path('', include('main.urls')),
    path('accounts/', include('accounts.urls')),
    re_path(r'^(?P<slug>[\w-]+)/', include('blog.urls')),
    # path('old/', include('legacy.urls')),
]
`

const djangoAccounts = `from django.urls import path, include
from . import views

app_name = 'accounts'
urlpatterns = [
    path('log-in/', views.LogInView.as_view(), name='log_in'),
    path('api/', include(('accounts.api.urls', 'api'), namespace='api')),
]
`

// TestDjango_NestedIncludes mounts every URLconf under the route that includes it, nested includes under the
// prefix of their parent, as in simple-django-login-and-register (HU-ANA-04, CA-ANA-04.1).
func TestDjango_NestedIncludes(t *testing.T) {
	table := scan(t, map[string]string{
		"manage.py":                       "import os\n",
		"source/app/urls.py":              djangoRoot,
		"source/main/urls.py":             "urlpatterns = [path('', views.index)]\n",
		"source/accounts/urls.py":         djangoAccounts,
		"source/accounts/api/urls.py":     "urlpatterns = [re_path(r'^v1/$', include('accounts.api.v1.urls'))]\n",
		"source/accounts/api/v1/urls.py":  "urlpatterns = [path('me/', views.me)]\n",
		"source/blog/urls.py":             "urlpatterns = [path('', views.post)]\n",
		"source/legacy/urls.py":           "urlpatterns = [path('x/', views.x)]\n",
		"source/accounts/views.py":        "class LogInView: pass\n",
		"other/accounts/urls.py":          "urlpatterns = [path('far/', views.far)]\n",
		"source/accounts/api/__init__.py": "",
	})

	assert.Equal(t, []string{"/accounts"},
		table.Prefixes("source/accounts/urls.py", lineOf(t, djangoAccounts, "log-in/")))
	assert.Equal(t, []string{"/accounts/api"}, table.Prefixes("source/accounts/api/urls.py", 1))
	assert.Equal(t, []string{"/accounts/api/v1"}, table.Prefixes("source/accounts/api/v1/urls.py", 1))
	assert.Nil(t, table.Prefixes("source/main/urls.py", 1), "mounted at the root")
	assert.Nil(t, table.Prefixes("source/app/urls.py", 5), "the root URLconf")
	assert.Nil(t, table.Prefixes("source/blog/urls.py", 1), "a regular expression prefix is not a path")
	assert.Nil(t, table.Prefixes("source/legacy/urls.py", 1), "an include in a comment")
	assert.Nil(t, table.Prefixes("other/accounts/urls.py", 1), "the module nearest to the include wins")
}

// TestDjango_URLWithIncludeTwice gives a URLconf included under two routes both prefixes.
func TestDjango_URLWithIncludeTwice(t *testing.T) {
	table := scan(t, map[string]string{
		"proj/urls.py": "urlpatterns = [\n    url(r'^shop/', include('shop.urls')),\n" +
			"    path('tienda/', include('shop.urls', namespace='tienda')),\n]\n",
		"shop/urls.py": "urlpatterns = [path('cart/', views.cart)]\n",
	})

	assert.Equal(t, []string{"/shop", "/tienda"}, table.Prefixes("shop/urls.py", 1))
}
