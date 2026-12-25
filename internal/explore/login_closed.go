package explore

import (
	"context"
	"fmt"
)

// maxOpeners is how many menus and dialogs of the start page are opened to look for the login.
const maxOpeners = 8

// closedLogin looks for a login form that the start page keeps in a closed menu or dialog, as many shops do in their
// bar, and leaves it open. Without any it returns the start page.
func (r *run) closedLogin(ctx context.Context, tab Tab, start Page) (Page, error) {
	reload := func() (Page, error) { // the tab went on to other pages, or has a menu open
		page, err := r.open(ctx, tab, start.URL)
		if err != nil {
			return page, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		return page, nil
	}
	tried := 0
	for _, e := range start.Elements {
		if e.Popup == "" || e.Selector == "" || logoutName.MatchString(e.Name) || destructiveName.MatchString(e.Name) {
			continue
		}
		if tried++; tried > maxOpeners {
			break
		}
		if _, err := reload(); err != nil {
			return start, err
		}
		page, err := tab.Click(ctx, e.Selector)
		if err != nil {
			r.c.deps.Logger.DebugContext(ctx, "menu not opened", "name", e.Name, "error", err)
		} else if page.hasPassword() && !onlySignsUp(page.Elements) {
			r.loginOpener = e.Selector
			return page, nil
		}
	}
	return start, nil
}

// openedLogin opens the menu or dialog that has the login on the page that a role came back to. Without the menu, or
// without the form in it, the role is still inside.
func (r *run) openedLogin(ctx context.Context, tab Tab, page Page) Page {
	if r.loginOpener == "" || page.hasPassword() {
		return page
	}
	if opened, err := tab.Click(ctx, r.loginOpener); err == nil {
		return opened
	}
	return page
}
