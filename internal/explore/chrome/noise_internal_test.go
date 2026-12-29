package chrome

import (
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.1: a request that keeps three pages in a row from becoming quiet is not waited for in the next ones,
// whatever the identifiers in its address; one that only is slow, and the document, are (srmXhealthsync).
func TestEXP01_1_BackgroundNoiseIsLearned(t *testing.T) {
	l := &eventLog{noise: &noise{}, early: map[hop]int{}, ended: map[network.RequestID]*network.EventLoadingFailed{}}
	ask := func(id, url string, done bool) {
		l.sent(&network.EventRequestWillBeSent{RequestID: network.RequestID(id), Type: "Fetch",
			Request: &network.Request{Method: "GET", URL: url}})
		if done {
			l.end(network.RequestID(id), nil)
		}
	}
	page := func(quiet bool, asks func()) mark {
		m := l.mark()
		asks()
		l.settled(m, quiet, time.Hour)
		return m
	}
	for i, id := range []string{"1", "2", "3"} {
		m := page(false, func() { ask("poll"+id, "http://app/live/"+id, false) })
		assert.Equal(t, i == 2, l.quiet(m, m.at, 0), "page %s", id)
	}

	page(false, func() { ask("a", "http://app/slow", false) })
	page(true, func() { ask("b", "http://app/slow", true) })
	page(false, func() { ask("c", "http://app/slow", false) })
	m := page(false, func() { ask("d", "http://app/slow", false) })
	assert.False(t, l.quiet(m, m.at, 0), "it was quiet once in between")
}
