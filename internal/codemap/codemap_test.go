package codemap

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// project writes files given as "== path" and their text, and reads them.
func project(t *testing.T, src string) *Map {
	t.Helper()
	dir := t.TempDir()
	for _, part := range strings.Split(src, "\n== ")[1:] {
		name, text, _ := strings.Cut(part, "\n")
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// say writes a route in one line: method, path, guards, and each field with its rules.
func say(r Route) string {
	out := []string{r.Method + " " + r.Path}
	if r.Page {
		out[0] = "screen " + r.Path
	}
	if len(r.Guards) > 0 {
		out = append(out, "["+strings.Join(r.Guards, ",")+"]")
	}
	for _, f := range r.Fields {
		x := f.Name
		for _, q := range f.Rules {
			x += ":" + q.Type + q.Value
			if q.Message != "" {
				x += "(" + q.Message + ")"
			}
		}
		out = append(out, x)
	}
	return strings.Join(out, " ")
}

var projects = []struct{ name, src, want string }{
	{"flask", `
== app/__init__.py
from flask import Flask
from .auth import bp as auth_bp
app.register_blueprint(auth_bp, url_prefix='/auth')
== app/auth.py
from flask import Blueprint, render_template
bp = Blueprint('auth', __name__)
class LoginForm(FlaskForm):
    email = StringField('Email', validators=[DataRequired(message='Write it'), Length(1, 64)])
    def validate_email(self, field):
        raise ValidationError('Email already registered.')
@bp.route('/login/<int:n>', methods=['GET', 'POST'])
@login_required
def login(n):
    # LoginForm2() in a comment is not code
    form = LoginForm()
    return render_template('login.html', form=form)
`,
		`POST /auth/login/{n} [login_required] email:required(Write it):minLength1:maxLength64:` +
			`unique(Email already registered.)
screen /auth/login/{n} [login_required] email:required(Write it):minLength1:maxLength64:` +
			`unique(Email already registered.)`},
	{"django", `
== site/urls.py
from django.urls import path, include
urlpatterns = [path('shop/', include('shop.urls'))]
== shop/urls.py
from . import views
urlpatterns = [path('new/', views.ItemCreate.as_view(), name='new')]
== shop/views.py
from .models import Item
class ItemCreate(LoginRequiredMixin, CreateView):
    model = Item
    fields = ['name']
== shop/models.py
class Item(models.Model):
    name = models.CharField(max_length=30)
    secret = models.CharField(max_length=5)
`, `POST /shop/new [LoginRequiredMixin] name:required:maxLength30
screen /shop/new [LoginRequiredMixin] name:required:maxLength30`},
	{"laravel", `
== routes/web.php
<?php
Route::middleware(['auth'])->prefix('admin')->group(function () {
    Route::get('/items/{item}/edit', [ItemController::class, 'edit']);
    Route::put('/items/{item}', [ItemController::class, 'update']);
});
== app/Http/Controllers/ItemController.php
<?php
class ItemController {
    public function edit(Item $item) { return view('items.edit'); }
    public function update(Request $request) {
        $request->validate(['name' => 'required|max:20|unique:items'], ['name.required' => 'Name it']);
    }
}
== resources/views/items/edit.blade.php
<form action="/admin/items/{{ $item->id }}" method="POST">@csrf @method('PUT')<input name="name"></form>
`, `PUT /admin/items/{item} [auth] name:required(Name it):maxLength20:unique
screen /admin/items/{item}/edit [auth] name:required(Name it):maxLength20:unique`},
	{"blade components", `
== routes/web.php
<?php
Route::view('/new', 'new');
== resources/views/new.blade.php
<x-layout><form method="POST" action="/new"><x-inputs.text name="title" label="Title" :required="true" /></form>` +
		`<x-find /></x-layout>
== resources/views/components/inputs/text.blade.php
@props(['name', 'type' => 'email'])
<input type="{{$type}}" name="{{$name}}">
== resources/views/components/find.blade.php
<form action="/new"><input name="q"></form>
`, `screen /new title:email q`},
	{"thymeleaf fragments", `
== src/A.java
@Controller
public class A {
    @GetMapping("/new")
    public String form() { return helper(); }
    private String helper() { return "new-form"; }
    @PostMapping("/new")
    public String save(@Valid Owner owner) { return "x"; }
}
== src/Person.java
public class Person {
    @NotBlank
    private String first;
}
== src/Owner.java
public class Owner extends Person {
    private String city;
}
== src/templates/new-form.html
<form method="post"><input th:replace="~{parts :: input (#{l}, 'first', 'date')}"/></form>
== src/templates/parts.html
<div th:fragment="input (label, name, type)"><input type="text" th:field="*{__${name}__}"/></div>
`, `POST /new first:required city
screen /new first:required`},
	{"express", `
== app.js
const app = require('express')();
app.use('/items', isLoggedIn, require('./items'));
== items.js
const router = require('express').Router();
router.get('/new', (req, res) => res.render('new'));
router.post('/', (req, res) => {
  const { name } = req.body;
  if (!name) errors.push({ msg: 'Name is needed' });
  if (!user) throw new Error('No such user');
});
== views/new.ejs
<form method="post" action="/items"><input name="name" maxlength="9"></form>
`, `POST /items [isLoggedIn] name:required(Name is needed)
screen /items/new [isLoggedIn] name:maxLength9:required(Name is needed)`},
	{"spring", `
== src/ItemController.java
@Controller
@RequestMapping("/items")
public class ItemController {
    @GetMapping("/new")
    public String form() { return "item-form"; }
    @PostMapping
    @PreAuthorize("hasRole('ADMIN')")
    public String save(@Valid ItemForm form) { return "redirect:/items/new"; }
}
== src/ItemForm.java
public class ItemForm {
    @NotBlank(message = "Name it")
    @Size(max = 40)
    private String name;
}
== src/templates/item-form.html
<form method="post" th:action="@{/items}"><input th:field="*{name}"/></form>
`, `POST /items [hasRole('ADMIN')] name:required(Name it):maxLength40
screen /items/new name:required(Name it):maxLength40`},
	{"rails", `
== config/routes.rb
Rails.application.routes.draw do
  resources :items, only: [:new, :create]
end
== app/controllers/items_controller.rb
class ItemsController < ApplicationController
  before_action :require_login, only: [:new]
  def new
  end
  def create
    @item = Item.new(params.require(:item).permit(:name))
  end
end
== app/models/item.rb
class Item < ApplicationRecord
  validates :name, presence: true,
                   length: { maximum: 12 }
end
== app/views/items/new.html.erb
<%= form_with(model: @item) do |f| %><%= f.text_field :name %><% end %>
`, `POST /items item[name]:required:maxLength12
screen /items/new [require_login] item[name]:required:maxLength12`},
	{"go", `
== main.go
package main
import "github.com/gin-gonic/gin"
func main() {
	r := gin.Default()
	api := r.Group("/api")
	api.Use(AuthRequired())
	items(api.Group("/items"))
}
func items(g *gin.RouterGroup) { g.GET("/:id", show) }
func show(c *gin.Context) { c.JSON(200, 1) }
`, `GET /api/items/{id} [AuthRequired]`},
	{"next", `
== app/(shop)/items/[id]/page.tsx
export default function Page() { return <form><input {...register("name", { required: "Name it" })} /></form> }
`, `screen /items/{id} name:required(Name it)`},
	{"react router", `
== src/App.jsx
import { Item } from './screens';
export const App = () => <Routes><Route path="/items" element={<PrivateRoute><Item /></PrivateRoute>} /></Routes>
== src/screens/index.js
export { default as Item } from './Item';
== src/screens/Item.jsx
export default () => <input name="name" required onChange={(e) => e > 1} />
`, `screen /items [PrivateRoute] name:required`},
	{"plain php", `
== add.php
<?php if (!isset($_SESSION['u'])) { header('Location: login.php'); } $n = $_POST['name']; ?>
<html><form method="post"><input name="name" required></form></html>
`, `POST /add.php [session] name
screen /add.php [session] name:required`},
}

func TestRead(t *testing.T) {
	for _, p := range projects {
		t.Run(p.name, func(t *testing.T) {
			var got []string
			for _, r := range project(t, p.src).Routes {
				got = append(got, say(r))
			}
			slices.Sort(got)
			if s := strings.Join(got, "\n"); s != p.want {
				t.Errorf("got:\n%s\nwant:\n%s", s, p.want)
			}
		})
	}
}

func TestUnknownFrameworkIsSaid(t *testing.T) {
	m := project(t, "\n== main.java\nclass Main {}\n")
	if len(m.Routes) != 0 || len(m.Missing) != 1 {
		t.Errorf("routes = %v, missing = %v", m.Routes, m.Missing)
	}
}

func TestRefsPointToTheLine(t *testing.T) {
	for _, r := range project(t, projects[0].src).Routes {
		if r.Ref != "app/auth.py:9" || r.Fields[0].Ref != "app/auth.py:4" {
			t.Errorf("refs = %s, %s", r.Ref, r.Fields[0].Ref)
		}
	}
}

// TestBrokenFilesAreFast reads files that nobody closed: they must not cost a reading of the file for each line.
func TestBrokenFilesAreFast(t *testing.T) {
	for _, unit := range []string{"({[\n", "'\n", "<a b=\"\n", "<a {\n", "app.get('/x', (\n", "/\n", "def a(\n",
		"if (\n"} {
		for _, ext := range []string{".js", ".py", ".html", ".php"} {
			start := time.Now()
			s := blank(strings.Repeat(unit, 100_000/len(unit)), ext)
			tags(s)
			split(s)
			effects(s)
			guardClauses(s, "x")
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("%q as %s took %v", unit, ext, d)
			}
		}
	}
}

// FuzzRead looks for a source that breaks the scanners: a project of others can have anything.
func FuzzRead(f *testing.F) {
	for _, p := range projects {
		f.Add(p.src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		for _, ext := range []string{".py", ".php", ".js", ".java", ".rb", ".html"} {
			s := blank(src, ext)
			if len(s) != len(src) {
				t.Fatalf("%s: the length changed from %d to %d", ext, len(src), len(s))
			}
			tags(s)
			split(s)
			effects(s)
			guardClauses(s, "x")
		}
	})
}
