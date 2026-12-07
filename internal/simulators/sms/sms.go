// Package sms reads the text messages the Twilio simulator captured, so the exploration can read a verification code
// (HU-SIM-04).
package sms

import (
	"errors"
	"regexp"

	"github.com/camtordev/bunji/internal/simulators/proxy"
)

// Simulator is the id of the Twilio simulator in the catalog.
const Simulator = "twilio"

// ErrNoMessage is returned when no message was captured for the number.
var ErrNoMessage = errors.New("sms: no captured message")

// Message is a captured SMS.
type Message struct {
	To   string
	Body string
	// Code is the first code of 4 to 8 digits in the body, or "".
	Code string
}

var codeRe = regexp.MustCompile(`\b\d{4,8}\b`)

// Last returns the newest message sent to to (any number when empty).
func Last(c *proxy.Captures, to string) (Message, error) {
	list := c.Of(Simulator)
	for i := len(list) - 1; i >= 0; i-- {
		q := list[i].Request
		if to != "" && q.Param("To") != to {
			continue
		}
		body := q.Param("Body")
		return Message{To: q.Param("To"), Body: body, Code: codeRe.FindString(body)}, nil
	}
	return Message{}, ErrNoMessage
}
