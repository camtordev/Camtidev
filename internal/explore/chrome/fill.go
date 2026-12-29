package chrome

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// fill types a value into a field as a user does, on a field emptied first. chromedp.Clear does not empty a field a
// framework fills (pingcrm prefills its demo user): the typed value was appended, the email became invalid and the
// browser blocked the login without a word. The field is emptied through its native setter, typed into, and set
// once more when the framework kept something else.
func fill(ctx context.Context, f explore.Fill) error {
	sel, err := json.Marshal(f.Selector)
	if err != nil {
		return fmt.Errorf("chrome: encode selector: %w", err)
	}
	value, err := json.Marshal(f.Value)
	if err != nil {
		return fmt.Errorf("chrome: encode value: %w", err)
	}
	chosen, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(chooseScript, sel, value)))
	if err != nil || chosen {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(setValueScript, sel, `""`))); err != nil {
		return fmt.Errorf("chrome: empty %s: %w", f.Selector, err)
	}
	if err := chromedp.Do(ctx, chromedp.SendKeys(chromedp.CSS(f.Selector), f.Value)); err != nil {
		return fmt.Errorf("chrome: fill %s: %w", f.Selector, err)
	}
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(valueIsScript, sel, value)))
	if err != nil || ok {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(setValueScript, sel, value))); err != nil {
		return fmt.Errorf("chrome: set %s: %w", f.Selector, err)
	}
	return nil
}

// probeFill writes one value of a probe, whatever the page says about it. Each one is a call of its own: a framework
// such as React takes the change of a field when the script that made it ends, and with all of them in one script each
// field undid the one before.
func probeFill(ctx context.Context, f explore.Fill) error {
	args, err := json.Marshal(struct {
		Selector string `json:"selector"`
		Value    string `json:"value"`
		Choose   bool   `json:"choose"`
	}{f.Selector, f.Value, f.Choose})
	if err != nil {
		return fmt.Errorf("chrome: encode fill: %w", err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(probeScript, args))); err != nil {
		return fmt.Errorf("chrome: probe fill: %w", err)
	}
	return nil
}
