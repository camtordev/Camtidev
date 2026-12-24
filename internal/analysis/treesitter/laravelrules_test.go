package treesitter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
)

const laravelManifest = `{"require":{"laravel/framework":"^11.0"}}`

// laravelProject extracts the facts of a Laravel project with the given files.
func laravelProject(t *testing.T, files map[string]string) []analysis.Fact {
	t.Helper()
	root := t.TempDir()
	files["composer.json"] = laravelManifest
	files["artisan"] = "#!/usr/bin/env php\n<?php\n"
	writeTree(t, root, files)
	got := extract(t, root)
	assert.Empty(t, got.Unparsed)
	return got.Facts
}

// controller is a controller with one method, store, and the given body.
func controller(body string) map[string]string {
	return map[string]string{"app/Http/Controllers/ItemController.php": "<?php\nnamespace App\\Http\\Controllers;\n" +
		"class ItemController extends Controller {\n  public function store(Request $request) {\n" +
		body + "\n  }\n}\n"}
}

// claims lists the facts of a subject as "predicate=value", sorted like the extraction.
func claims(facts []analysis.Fact, subject string) []string {
	out := []string{}
	for _, f := range facts {
		if f.Subject == subject {
			out = append(out, f.Predicate+"="+f.Value)
		}
	}
	return out
}

// TestANA04_1a_RulesOfEveryValidationCall covers T-ANA-04.1a (CA-ANA-04.1) for the rules written in a controller:
// each way to call the validator gives the facts of its rules and of nothing else.
func TestANA04_1a_RulesOfEveryValidationCall(t *testing.T) {
	calls := map[string]string{
		"request":        `$request->validate(['a' => 'required'], ['x.required' => 'message']);`,
		"facade":         `Request::validate(['a' => 'required'], ['x' => 'message']);`,
		"helper":         `request()->validate(["a" => ["required"]]);`,
		"controller":     `$this->validate($request, ['a' => 'required'], ['x' => 'message']);`,
		"bag":            `$request->validateWithBag('bag', ['a' => 'required']);`,
		"validator":      `$v = Validator::make($request->all(), ['a' => 'required'], ['x' => 'message']);`,
		"validator data": `Validator::make(['x' => 'required'], ['a' => 'required'])->validate();`,
		"chained":        `Item::create($request->validate(['a' => 'required']));`,
		"nested":         `if ($x) { $request->validate(['a' => ['required', R::f(['x' => 'required'])]]); }`,
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			facts := laravelProject(t, controller(call+"\nreturn view('v', ['y' => 'required']);"))

			assert.Len(t, facts, 2)
			assert.Equal(t, []string{"required=true", "rule:required="}, claims(facts, "field:ItemController@store.a"))
		})
	}
}

// TestANA04_1a_RuleForms covers T-ANA-04.1a (CA-ANA-04.1): how each way to write a rule is translated.
func TestANA04_1a_RuleForms(t *testing.T) {
	cases := map[string][]string{
		`'nullable|string|sometimes|bail|array'`:         {},
		`['nullable', 'max:50', 'email']`:                {"rule:email=", "rule:maxLength=50"},
		`'string|between:2,8'`:                           {"rule:maxLength=8", "rule:minLength=2"},
		`'size:2'`:                                       {"rule:maxLength=2", "rule:minLength=2"},
		`['integer', 'min:1', 'max:9']`:                  {"rule:custom=integer", "rule:max=9", "rule:min=1"},
		`'max:9|numeric'`:                                {"rule:custom=numeric", "rule:max=9"},
		`'array|min:1|max:3'`:                            {},
		`'mimes:jpg,png|max:2'`:                          {"rule:custom=accept:jpg,png", "rule:custom=maxSize:2048"},
		`['image', 'max:' . $limit]`:                     {"rule:custom=image"},
		`'confirmed'`:                                    {"rule:custom=confirmed"},
		`'url'`:                                          {"rule:custom=url"},
		`'in:a,b'`:                                       {"rule:enum=a,b"},
		`['regex:/^(a|b)$/']`:                            {"rule:pattern=/^(a|b)$/"},
		`[Rule::in(['a', "b", 3])]`:                      {"rule:enum=a,b,3"},
		`Rule::in('a', 'b')`:                             {"rule:enum=a,b"},
		`[Rule::in(['a', Item::B])]`:                     {},
		`[Rule::in($all)]`:                               {},
		`'unique:users,email'`:                           {"rule:unique=users,email"},
		`'unique:users,email,' . $id . ',id'`:            {"rule:unique=users,email"},
		`[Rule::unique('users')]`:                        {"rule:unique=users"},
		`[Rule::unique('users', 'email')]`:               {"rule:unique=users,email"},
		`[Rule::unique('users')->ignore($user->id)]`:     {"rule:unique=users"},
		`[Rule::exists('orgs', 'id')->where(fn() => 1)]`: {"rule:exists=orgs,id"},
	}
	for rules, want := range cases {
		t.Run(rules, func(t *testing.T) {
			facts := laravelProject(t, controller("$request->validate(['a' => "+rules+"]);"))

			assert.Equal(t, want, claims(facts, "field:ItemController@store.a"))
			assert.Len(t, facts, len(want))
		})
	}
}

// TestANA04_1a_ClassRules covers T-ANA-04.1a (CA-ANA-04.1): only the rules of a FormRequest are read, not its
// messages, and the rules of a Livewire component are read like them.
func TestANA04_1a_ClassRules(t *testing.T) {
	facts := laravelProject(t, map[string]string{
		"app/Http/Requests/StoreItemRequest.php": `<?php
class StoreItemRequest extends FormRequest {
  public function rules(): array { return array_merge(parent::rules(), ['name' => 'required|max:20']); }
  public function messages(): array { return ['name.required' => 'Write a name']; }
}`,
		"app/Livewire/EditItem.php": `<?php
class EditItem extends Component {
  protected $rules = ['name' => 'max:20'];
  protected $messages = ['name.max' => 'Too long'];
}`,
	})

	assert.Len(t, facts, 4)
	assert.Equal(t, []string{"required=true", "rule:max=20", "rule:required="},
		claims(facts, "field:StoreItemRequest.name"))
	assert.Equal(t, []string{"rule:maxLength=20"}, claims(facts, "field:EditItem.name"))
}

// TestANA04_1a_FormRequestOfAnAction covers T-ANA-04.1a (CA-ANA-04.1): the action that receives a FormRequest is
// linked to it.
func TestANA04_1a_FormRequestOfAnAction(t *testing.T) {
	facts := laravelProject(t, map[string]string{"app/Http/Controllers/ItemController.php": `<?php
class ItemController extends Controller {
  public function index(Request $request) {}
  public function store(StoreItemRequest $request) {}
  public function update(Item $item, \App\Http\Requests\UpdateItemRequest $request) {}
}`})

	assert.Len(t, facts, 2)
	assert.Equal(t, []string{"form=StoreItemRequest"}, claims(facts, "form:ItemController@store"))
	assert.Equal(t, []string{"form=UpdateItemRequest"}, claims(facts, "form:ItemController@update"))
}
