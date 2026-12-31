package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	writes = regexp.MustCompile(
		`\b([A-Za-z_]\w*)(?:::|\.|->)(?:objects\.|query\(\)\.|session\.)?(create|createMany|insertOne|` +
			`insertMany|insert|findByIdAndUpdate|findOneAndUpdate|updateOne|updateMany|update|updateOrCreate|` +
			`get_or_create|findByIdAndDelete|findByIdAndRemove|findOneAndDelete|deleteOne|deleteMany|` +
			`deleteById|delete|destroy|remove|save|forceDelete|restore)\(`)
	made = regexp.MustCompile(
		`\b(\w+)\s*=\s*(?:new\s+|await\s+)?([A-Z]\w*)\(|\b(\w+)\s*=\s*(?:await\s+)?([A-Z]\w*)(?:::|\.)`)
	rubyAt = regexp.MustCompile(`@(\w+)(?:\.(\w+))?\s*=\s*([A-Z]\w*)`)
	mails  = regexp.MustCompile(`(?i)send_?(?:\w+_)?e?mail\w*\(|Mail::|sendMail\(|\.deliver_(?:now|later)|mailer\.|` +
		`EmailMessage\(|->notify\(`)
	files = regexp.MustCompile(
		`(?i)\.save\(\s*os\.path|->store(?:As)?\(|storage\.put|multer|upload_file|transferTo\(|\.mv\(`)
	// byName matches a function of the project that names what it changes: delete_by_id('products', $id).
	byName = regexp.MustCompile(`(?i)\b(delete|insert|create|update|remove)_?\w*\(\s*['"](\w+)['"]\s*[,)]`)
	sqls   = regexp.MustCompile(`(?i)["'\x60]\s*(insert\s+into|update|delete\s+from)\s+[\x60"]?(\w+)`)
)

var verbs = []struct{ part, say string }{{"delet", "delete"}, {"destroy", "delete"}, {"remove", "delete"}, {"update",
	"update"},
	{"restore", "restore"}, {"create", "create"}, {"insert", "create"}, {"save", "save"}}

// notData are names whose writes are not about the data of the system.
var notData = map[string]bool{"session": true, "cache": true, "fs": true, "logger": true, "form": true, "res": true,
	"req": true, "db": true,
	"localstorage": true, "classlist": true, "crypto": true, "hash": true, "object": true, "axios": true, "api": true,
	"router": true, "context": true, "ctx": true, "kwargs": true, "params": true, "initial": true}

// effects says what a function changes, from the calls that it makes. It reads names only: what a call does inside is
// not followed, so an empty list does not mean that nothing changes.
func effects(body string) []string {
	kind := map[string]string{}
	for _, m := range made.FindAllStringSubmatch(body, -1) {
		kind[m[1]+m[3]] = m[2] + m[4]
	}
	for _, m := range rubyAt.FindAllStringSubmatch(body, -1) {
		kind[m[1]] = m[3]
	}
	var out []string
	for _, m := range writes.FindAllStringSubmatch(body, -1) {
		name := cmpOr(kind[m[1]], m[1])
		if notData[strings.ToLower(name)] || name == "this" || name == "self" {
			continue
		}
		low := strings.ToLower(m[2])
		for _, v := range verbs {
			if strings.Contains(low, v.part) {
				out = addAll(out, []string{v.say + " " + name})
				break
			}
		}
	}
	for _, m := range sessionAdd.FindAllStringSubmatch(body, -1) {
		if k := kind[m[1]]; k != "" {
			out = addAll(out, []string{"create " + k})
		}
	}
	for _, m := range byName.FindAllStringSubmatch(body, -1) {
		verb := strings.ToLower(m[1])
		verb = cmpOr(map[string]string{"insert": "create", "remove": "delete"}[verb], verb)
		out = addAll(out, []string{verb + " " + m[2]})
	}
	for _, m := range sqls.FindAllStringSubmatch(body, -1) {
		out = addAll(out, []string{map[byte]string{'i': "create", 'u': "update",
			'd': "delete"}[strings.ToLower(m[1])[0]] + " " + m[2]})
	}
	if mails.MatchString(body) {
		out = append(out, "send mail")
	}
	if files.MatchString(body) {
		out = append(out, "store file")
	}
	slices.Sort(out)
	return out
}

// locate points each message to its own line, when only one place of the code has it.
func (t *tree) locate(r *Route) {
	for i := range r.Fields {
		for j := range r.Fields[i].Rules {
			rule := &r.Fields[i].Rules[j]
			if len(rule.Message) < 5 {
				continue
			}
			if t.where == nil {
				t.where = map[string]string{}
			}
			ref, ok := t.where[rule.Message]
			if !ok {
				ref = t.only(rule.Message)
				t.where[rule.Message] = ref
			}
			rule.Ref = cmpOr(ref, rule.Ref)
		}
	}
}

func (t *tree) only(s string) string {
	ref := ""
	for _, p := range t.paths {
		f := t.files[p]
		i := strings.Index(f.text, s)
		if i < 0 {
			continue
		}
		if ref != "" || strings.Contains(f.text[i+1:], s) {
			return ""
		}
		ref = f.ref(i)
	}
	return ref
}
