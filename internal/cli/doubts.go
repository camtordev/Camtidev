package cli

import (
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/review"
)

// shownRoutes is how many routes the detail of a doubt names.
const shownRoutes = 10

// doubtsOf returns what the result of the exploration says against itself, for the dev to look at (HU-REV-03).
func doubtsOf(exploreReport string, published model.Model) ([]review.Item, error) {
	var rep explore.Report
	if err := readJSONFile(exploreReport, &rep); err != nil {
		return nil, err
	}
	var items []review.Item
	for _, pair := range rep.RolesAlike() {
		items = append(items, review.NewItem(review.KindRolesAlike, strings.Join(pair[:], ","),
			"both saw the same on every route: check that their test users have the role"))
	}
	for _, area := range rep.Areas() {
		items = append(items, review.NewItem(review.KindAreaOfRole, area,
			"no test user could open it: add a user with its role in config.yml"))
	}
	if lost := rep.NoWay(published); len(lost) > 0 {
		subject := fmt.Sprintf("%d of %d", len(lost), len(published.Screens))
		items = append(items, review.NewItem(review.KindNoWay, subject,
			strings.Join(lost[:min(len(lost), shownRoutes)], ", ")))
	}
	return items, nil
}
