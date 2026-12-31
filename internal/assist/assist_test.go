package assist

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
)

type fake struct {
	answer string
	err    error
	got    []string
}

func (*fake) Name() string { return "fake" }

func (f *fake) Ask(_ context.Context, _, user string) (string, error) {
	f.got = append(f.got, user)
	return f.answer, f.err
}

func brain() *bto.Brain {
	return &bto.Brain{Records: []bto.Record{
		{ID: "screen:/a", Kind: "screen", Title: "Clients", Route: "/a"},
		{ID: "action:POST /a", Kind: "action", Method: "POST", Route: "/a"},
	}}
}

var functions = map[string]string{"action:POST /a": "SECRET_LOGIC()"}

func TestCodeIsSentOnlyWithPermission(t *testing.T) {
	for level, want := range map[string]bool{None: false, Map: false, Code: true} {
		sent := strings.Join(Requests(brain(), level, functions), "")
		if strings.Contains(sent, "SECRET_LOGIC") != want {
			t.Errorf("level %s sent: %s", level, sent)
		}
	}
	if len(Requests(brain(), None, functions)) != 0 {
		t.Error("the level none sent something")
	}
}

func TestImproveRejectsInventions(t *testing.T) {
	b := brain()
	m := &fake{answer: "Sure!\n{\"texts\": {\"screen:/a\": \"Lists the clients.\", " +
		"\"screen:/no\": \"x\", \"action:POST /a\": \"y\"}}"}
	if err := Improve(t.Context(), b, m, Map, nil); err != nil {
		t.Fatal(err)
	}
	if p := b.Records[0].Purpose; p == nil || p.Text != "Lists the clients." || p.Status != bto.AI {
		t.Errorf("purpose = %+v", p)
	}
	if b.Records[1].Purpose != nil || len(b.Manifest.LLM.Rejected) != 2 {
		t.Errorf("rejected = %v", b.Manifest.LLM.Rejected)
	}
	if b.Records[0].Title != "Clients" {
		t.Error("the LLM changed a fact")
	}
}

func TestAnswersWithNumbers(t *testing.T) {
	var a codemap.Answer
	if err := json.Unmarshal([]byte(`{"field":"x","type":"max","value":6}`), &a); err != nil || a.Value != "6" {
		t.Errorf("value = %q, err = %v", a.Value, err)
	}
}

func TestImproveSurvivesAFailure(t *testing.T) {
	for _, m := range []*fake{{err: errors.New("down")}, {answer: "no"},
		{answer: `{"texts":{"screen:/a":"<script>"}}`}} {
		b := brain()
		_ = Improve(t.Context(), b, m, Map, nil)
		if b.Records[0].Purpose != nil {
			t.Errorf("%+v left a text", m)
		}
	}
}
