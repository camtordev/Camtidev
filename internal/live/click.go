package live

import (
	"context"
	"fmt"
)

// maxClicks is how many buttons of one screen are tried to find what they open.
const maxClicks = 25

// idle remembers the buttons that opened nothing, so they are not tried again: in the same screen with another role,
// or in the same place of other screens, which is what the buttons of a menu are.
type idle map[string]int

// maxIdle is in how many screens a button has to do nothing to be taken for one of the menu.
const maxIdle = 2

func (i idle) known(route, key string, box []int) bool {
	return i[route+" "+key] > 0 || i[fmt.Sprint(key, box)] >= maxIdle
}

func (i idle) note(route, key string, box []int) {
	i[route+" "+key]++
	i[fmt.Sprint(key, box)]++
}

// clicks presses the buttons that send nothing, to find the dialogs, the tabs and the screens that they open.
func (v *visitor) clicks(ctx context.Context, p, route string, pg *Page, s seen) ([]string, error) {
	var links []string
	done := map[string]bool{}
	dirty := false
	for _, e := range s.Elements {
		key := e.Role + ":" + e.Name
		if !clickable(e) || done[key] || len(done) >= maxClicks || v.idle.known(route, key, e.Box) {
			continue
		}
		done[key] = true
		if dirty {
			if ok, err := v.again(ctx, p); err != nil || !ok {
				return links, err
			}
		}
		dirty = true
		if err := v.press(ctx, e.Index); err != nil {
			continue
		}
		now, err := v.tab.look(ctx)
		if err != nil {
			continue
		}
		if now.Text == s.Text && now.Path == s.Path && !now.Dialog {
			v.idle.note(route, key, e.Box)
			dirty = len(now.Elements) != len(s.Elements) // the same screen needs no new visit
			continue
		}
		if err := v.opened(ctx, route, pg, e.Role, e.Name, now, &links); err != nil {
			return links, err
		}
	}
	return links, nil
}

// again opens a screen to try another button, and reports whether it can be read.
func (v *visitor) again(ctx context.Context, p string) (bool, error) {
	if _, err := v.tab.visit(ctx, v.address(p)); err != nil {
		return false, err
	}
	_, err := v.tab.look(ctx)
	return err == nil, nil
}

// clickable tells whether a button can be tried: it is not a link, it sends nothing and its name changes nothing.
func clickable(e seenElement) bool {
	return (e.Href == "" || e.Role == "tab") && !e.Submit && e.Name != "" && !risky.MatchString(e.Name)
}

// opened records what a click showed: another screen, whose address is added to links, or a state of the same one.
func (v *visitor) opened(ctx context.Context, route string, pg *Page, role, name string, now seen,
	links *[]string) error {
	if to := v.router.of(now.Path); to != route {
		*links = append(*links, now.Path)
		pg.leads(role, name, to)
		return nil
	}
	return v.state(ctx, route, pg, role, name, now)
}

// press clicks an element; while its answer comes, the page only gets what is proven.
func (v *visitor) press(ctx context.Context, index int) error {
	v.tab.clicking.Store(true)
	defer v.tab.clicking.Store(false)
	err := v.tab.eval(ctx, fmt.Sprintf("(e => { if (e) e.click(); return true })(window.__bunji[%d])", index), nil)
	v.tab.settle(ctx)
	return err
}
