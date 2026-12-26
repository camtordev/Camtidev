package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// maxResolving is how many elements are asked for at once.
const maxResolving = 16

// elementGroup names the objects of a reading, to release them together.
const elementGroup = "bunji-elements"

// describeAllScript describes the elements it is given with one message, in their order; null is one that cannot be
// described. Asking for each one by itself took most of the time of an exploration.
const describeAllScript = `function (...all) {
  const describe = ` + describeScript + `;
  return all.map((el) => {
    try {
      const d = describe.call(el);
      if (d && el.getClientRects().length) {
        const r = el.getBoundingClientRect();
        d.box = {x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height)};
      }
      return d;
    } catch (e) {
      return null;
    }
  });
}`

// describeAll adds the elements of the nodes to the page, in the order of the nodes. A node that went away is left out.
func describeAll(ctx context.Context, nodes []axNode, p *explore.Page) error {
	if len(nodes) == 0 {
		return nil
	}
	defer func() {
		_, _ = chromedp.Call(ctx, runtime.ReleaseObjectGroup,
			runtime.ReleaseObjectGroupParams{ObjectGroup: elementGroup})
	}()
	var here []axNode
	var args []*runtime.CallArgument
	for i, id := range resolveAll(ctx, nodes) {
		if id != "" {
			here = append(here, nodes[i])
			args = append(args, &runtime.CallArgument{ObjectID: id})
		}
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("chrome: describe element: %w", err)
	}
	if len(args) == 0 {
		return nil
	}
	byValue := true
	res, err := chromedp.Call(ctx, runtime.CallFunctionOn, runtime.CallFunctionOnParams{
		FunctionDeclaration: describeAllScript, ObjectID: args[0].ObjectID, Arguments: args, ReturnByValue: &byValue})
	if err != nil {
		return fmt.Errorf("chrome: describe element: %w", err)
	}
	if res.ExceptionDetails != nil || res.Result == nil {
		return errors.New("chrome: describe element: the script failed")
	}
	var found []*description
	if err := json.Unmarshal(res.Result.Value, &found); err != nil {
		return fmt.Errorf("chrome: decode element: %w", err)
	}
	for i, d := range found {
		if d != nil && i < len(here) {
			p.Elements = append(p.Elements, d.element(here[i].role, here[i].name))
		}
	}
	return nil
}

// resolveAll returns the object of each node in the page, "" for the ones that are no longer there.
func resolveAll(ctx context.Context, nodes []axNode) []runtime.RemoteObjectID {
	ids := make([]runtime.RemoteObjectID, len(nodes))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(maxResolving, len(nodes)) {
		wg.Go(func() {
			for i := range next {
				obj, err := chromedp.Call(ctx, dom.ResolveNode, dom.ResolveNodeParams{
					BackendNodeID: cdpBackend(nodes[i].backend), ObjectGroup: elementGroup})
				if err == nil && obj.Object != nil {
					ids[i] = obj.Object.ObjectID
				}
			}
		})
	}
	for i := range nodes {
		next <- i
	}
	close(next)
	wg.Wait()
	return ids
}
