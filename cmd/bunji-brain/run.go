package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/camtordev/bunji/internal/assist"
	"github.com/camtordev/bunji/internal/brainmap"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/guide"
	"github.com/camtordev/bunji/internal/live"
)

type options struct {
	code, name, lang, out, users string
	html, dry                    bool
	level, files                 string
	llm                          assist.HTTP
	live                         live.Options
}

func parse(args []string) (options, error) {
	var o options
	if err := o.flags().Parse(args); err != nil {
		return o, err
	}
	if err := o.check(); err != nil {
		return o, err
	}
	err := o.complete()
	return o, err
}

// flags binds the command line flags to the options.
func (o *options) flags() *flag.FlagSet {
	fs := flag.NewFlagSet("bunji-brain", flag.ContinueOnError)
	fs.StringVar(&o.code, "code", "", "folder of the source code")
	fs.StringVar(&o.live.URL, "url", "", "address of the running system, such as http://localhost:3000")
	fs.StringVar(&o.users, "users", "",
		`JSON file with the test users: [{"role":"admin","user":"a@b.c","password":"..."}]`)
	fs.StringVar(&o.live.Login, "login", "", "path of the login, when it is not found by itself")
	fs.StringVar(&o.live.Chrome, "chrome", "", "path of Chrome, when it is not found by itself")
	fs.BoolVar(&o.live.Full, "full-captures", false, "do not blur the data of the captures")
	fs.BoolVar(&o.live.Copy, "copy", false, "the running system is a copy whose data may change: visit everything")
	fs.IntVar(&o.live.Max, "max", 200, "screens to visit for each role")
	fs.BoolVar(&o.html, "html", false, "also write the guide, an HTML page that answers questions from the brain")
	fs.StringVar(&o.level, "llm", assist.None,
		"what the LLM can see: none, map (only names) or code (also the functions that change something)")
	fs.StringVar(&o.llm.URL, "llm-url", "http://localhost:11434/v1", "address of the LLM; by default, a local Ollama")
	fs.StringVar(&o.llm.Model, "llm-model", "", "name of the model")
	fs.BoolVar(&o.dry, "llm-dry-run", false, "write what the LLM would receive to a file, and send nothing")
	fs.StringVar(&o.files, "llm-files", "", "folder to ask by files, so that another agent answers in place of an API")
	fs.StringVar(&o.lang, "lang", "es", "language of the texts of the LLM")
	fs.StringVar(&o.name, "name", "", "name of the system")
	fs.StringVar(&o.out, "o", "", "file of the brain; by default, the name of the system")
	return fs
}

// check refuses the combinations of flags that cannot work.
func (o *options) check() error {
	if o.code == "" && o.live.URL == "" {
		return errors.New("give the code with --code, the running system with --url, or better the two")
	}
	if o.live.URL != "" && o.code == "" && !o.live.Copy {
		return errors.New("without its code, nothing says which links of the system change its data: " +
			"give --code too, " +
			"or --copy when it is a copy that may change")
	}
	if o.level != assist.None && o.level != assist.Map && o.level != assist.Code {
		return fmt.Errorf("--llm %q is not none, map or code", o.level)
	}
	if o.level != assist.None && o.llm.Model == "" && !o.dry && o.files == "" {
		return errors.New("give the name of the model with --llm-model")
	}
	return nil
}

// complete fills the defaults and reads the key and the file of users.
func (o *options) complete() error {
	o.llm.Key = os.Getenv("BUNJI_LLM_KEY")
	if o.name == "" {
		o.name = filepath.Base(filepath.Clean(o.code))
		if o.code == "" {
			o.name = "system"
		}
	}
	if o.out == "" {
		o.out = o.name + ".bto"
	}
	if o.users != "" {
		data, err := os.ReadFile(o.users)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &o.live.Users); err != nil {
			return fmt.Errorf("the file of users is not valid JSON: %w", err)
		}
	}
	return nil
}

func (o options) model(part string) assist.Model {
	if o.files != "" {
		return assist.NewFiles(filepath.Join(o.files, part))
	}
	return o.llm
}

func run(args []string, out io.Writer) error {
	o, err := parse(args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	in := brainmap.Input{Name: o.name, Lang: o.lang}
	if o.code != "" {
		if in.Code, err = codemap.Read(o.code); err != nil {
			return err
		}
		o.live.Routes, o.live.Fixed, o.live.Reads = in.Code.Paths(), in.Code.Has, in.Code.Reads()
	}
	if in.Code != nil && o.level == assist.Code && !o.dry {
		fill(ctx, o, in.Code, out)
	}
	if o.live.URL != "" {
		if in.App, err = live.Explore(ctx, o.live); err != nil {
			return err
		}
	}
	b := brainmap.Build(in)
	if in.App != nil && len(in.App.Avoided) > 0 {
		b.Manifest.Missing = append(b.Manifest.Missing, fmt.Sprintf(
			"%d paths were not opened, because the code does not prove that they only show a screen: %s",
			len(in.App.Avoided), strings.Join(in.App.Avoided[:min(5, len(in.App.Avoided))], ", ")))
	}
	if err := improve(ctx, o, in, b, out); err != nil {
		return err
	}
	if p := bto.Validate(b); len(p) > 0 {
		return fmt.Errorf("the brain is not valid: %v", p[:min(5, len(p))])
	}
	if err := save(o, b); err != nil {
		return err
	}
	report(out, o.out, b)
	return nil
}

// fill asks the LLM for the gaps of the code and tells what it did. The gaps that stay open are not an error.
func fill(ctx context.Context, o options, m *codemap.Map, out io.Writer) {
	use, err := assist.Fill(ctx, m, o.model("gaps"))
	_, _ = fmt.Fprintf(out, "gaps: asked %d, sent %d bytes, accepted %d, rejected %d\n", use.Asked, use.Sent,
		use.Accepted, len(use.Rejected))
	for _, x := range use.Rejected {
		_, _ = fmt.Fprintln(out, "  rejected:", x)
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, "  some gaps stay open:", strings.SplitN(err.Error(), "\n", 2)[0])
	}
}

// save writes the brain and, when asked, its guide.
func save(o options, b *bto.Brain) error {
	data, err := bto.Encode(b)
	if err != nil {
		return err
	}
	if err := os.WriteFile(o.out, data, 0o600); err != nil {
		return err
	}
	if !o.html {
		return nil
	}
	page, err := guide.HTML(b)
	if err != nil {
		return err
	}
	return os.WriteFile(o.out+".html", page, 0o600)
}

// improve asks the LLM for its texts. When it fails the brain is still good, so it only tells it.
func improve(ctx context.Context, o options, in brainmap.Input, b *bto.Brain, out io.Writer) error {
	if o.level == assist.None {
		return nil
	}
	code := map[string]string{}
	if o.level == assist.Code && in.Code != nil {
		code = brainmap.Functions(in.Code)
	}
	if o.dry {
		data, err := json.MarshalIndent(assist.Requests(b, o.level, code), "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(o.out+".llm.json", data, 0o600)
	}
	if err := assist.Improve(ctx, b, o.model("texts"), o.level, code); err != nil {
		_, _ = fmt.Fprintln(out, "the LLM could not help, and the brain is made without it:", err)
	}
	return nil
}

func report(w io.Writer, file string, b *bto.Brain) {
	c, kinds := b.Manifest.Coverage, map[string]int{}
	for _, r := range b.Records {
		kinds[r.Kind]++
	}
	_, _ = fmt.Fprintf(w, "%s\n  screens: %d (both %d, only code %d, only app %d)\n",
		file, c.Screens, c.Both, c.OnlyCode, c.OnlyApp)
	_, _ = fmt.Fprintf(w, "  fields: %d  rules: %d  elements: %d  states: %d  actions: %d  tasks: %d\n", kinds["field"],
		kinds["rule"],
		kinds["element"], kinds["state"], kinds["action"], kinds["task"])
	for _, r := range b.Records {
		if r.Status == bto.Conflict {
			_, _ = fmt.Fprintf(w, "  conflict: %s: the code says %q and the screen %q\n", r.ID, r.Value, r.ValueApp)
		}
	}
	for _, m := range b.Manifest.Missing {
		_, _ = fmt.Fprintf(w, "  missing: %s\n", m)
	}
}
