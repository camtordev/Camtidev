package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/review"
	"github.com/camtordev/bunji/internal/seed"
)

// shownRoutes is how many routes the detail of a doubt names.
const shownRoutes = 10

// shownCommand is how much of a command the item of a failed seeder shows: its arguments may have a password.
const shownCommand = 40

// failedSeeder returns the item for the seeder of the project that failed, when the run went on without it (D-24).
// There is no report in a run without that stage.
func failedSeeder(seedReport string) ([]review.Item, error) {
	var rep seed.Report
	if err := readJSONFile(seedReport, &rep); errors.Is(err, fs.ErrNotExist) || err == nil && !rep.Continued {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	for _, c := range rep.Commands {
		if !c.OK {
			name := []rune(c.Command)
			return []review.Item{review.NewItem(review.KindSeederFailed, string(name[:min(len(name), shownCommand)]),
				"the system was explored with generated data: "+c.Error)}, nil
		}
	}
	return nil, nil
}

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
	if same, all := explore.PagesAlike(published); same > 0 {
		items = append(items, review.NewItem(review.KindPagesAlike, fmt.Sprintf("%d of %d", same, all),
			"different addresses showed the same: the application may have answered a notice instead of its pages"))
	}
	if lost := rep.NoWay(published); len(lost) > 0 {
		subject := fmt.Sprintf("%d of %d", len(lost), len(published.Screens))
		items = append(items, review.NewItem(review.KindNoWay, subject,
			strings.Join(lost[:min(len(lost), shownRoutes)], ", ")))
	}
	return items, nil
}
