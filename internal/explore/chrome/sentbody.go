package chrome

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/chromedp/cdproto/network"

	"github.com/camtordev/bunji/internal/explore"
)

const (
	// maxBody is the size of the largest body that is read: the one of a form with files is not its names.
	maxBody = 64 << 10
	// maxDepth is how deep the values of a JSON body are read.
	maxDepth = 6
)

// bodyOf returns the names and the values that a request sends, or nil when it sends none that can be read.
func bodyOf(q *network.Request) *explore.Body {
	if q == nil || !q.HasPostData {
		return nil
	}
	var raw []byte
	for _, part := range q.PostDataEntries {
		if part != nil && len(raw)+len(part.Bytes) <= maxBody {
			raw = append(raw, part.Bytes...)
		}
	}
	kind := ""
	for name, value := range q.Headers {
		if text, ok := value.(string); ok && strings.EqualFold(name, "content-type") {
			kind = text
		}
	}
	sent := sentIn(raw, kind)
	if len(sent) == 0 {
		return nil
	}
	return &explore.Body{Sent: sent}
}

func sentIn(raw []byte, contentType string) []explore.Sent {
	kind, params, _ := mime.ParseMediaType(contentType)
	switch kind {
	case "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil
		}
		var out []explore.Sent
		for name, list := range values {
			for _, v := range list {
				out = append(out, explore.Sent{Name: name, Value: v})
			}
		}
		slices.SortFunc(out, func(a, b explore.Sent) int { return strings.Compare(a.Name, b.Name) })
		return out
	case "multipart/form-data":
		return partsOf(raw, params["boundary"])
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return leaves(nil, "", value, 0)
}

// partsOf reads the parts of a form that are not files.
func partsOf(raw []byte, boundary string) []explore.Sent {
	var out []explore.Sent
	for r := multipart.NewReader(bytes.NewReader(raw), boundary); ; {
		part, err := r.NextPart()
		if err != nil {
			return out
		}
		value, err := io.ReadAll(part)
		if err == nil && part.FileName() == "" && part.FormName() != "" {
			out = append(out, explore.Sent{Name: part.FormName(), Value: string(value)})
		}
	}
}

// leaves adds the texts, numbers and answers of a JSON value, each with the name of the property that has it.
func leaves(out []explore.Sent, name string, value any, depth int) []explore.Sent {
	if depth > maxDepth {
		return out
	}
	switch v := value.(type) {
	case map[string]any:
		names := make([]string, 0, len(v))
		for k := range v {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			out = leaves(out, k, v[k], depth+1)
		}
	case []any:
		for _, item := range v {
			out = leaves(out, name, item, depth+1)
		}
	case string:
		out = append(out, explore.Sent{Name: name, Value: v})
	case float64:
		out = append(out, explore.Sent{Name: name, Value: strconv.FormatFloat(v, 'f', -1, 64)})
	}
	return out
}
