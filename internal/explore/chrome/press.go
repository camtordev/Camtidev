package chrome

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/chromedp/chromedp"
)

// coveredScript presses an element by itself when another one is over its center, and reports whether it did. The
// sandbox has no Internet, so a system that takes its styles from a CDN shows its closed menus open, and a click by
// its position would press what is over the button, such as "Log out".
const coveredScript = `((sel) => {
  const el = document.querySelector(sel);
  if (!el) return false;
  el.scrollIntoView({ block: 'center', inline: 'center' });
  const b = el.getBoundingClientRect();
  const top = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
  if (!b.width || !top || el.contains(top) || top.contains(el) || [...(el.labels || [])].some((l) => l.contains(top)))
    return false;
  setTimeout(() => el.click(), 0);
  return true;
})(%s)`

// press clicks the button that sends a form.
func press(ctx context.Context, selector string) error {
	sel, err := json.Marshal(selector)
	if err != nil {
		return fmt.Errorf("chrome: encode submit: %w", err)
	}
	covered, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(coveredScript, sel)))
	if err != nil {
		return fmt.Errorf("chrome: press %s: %w", selector, err)
	}
	if covered {
		return nil
	}
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS(selector))); err != nil {
		return fmt.Errorf("chrome: click %s: %w", selector, err)
	}
	return nil
}
