package upkeep

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestUnusual(t *testing.T) {
	today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)
	history := func(succeeded, failed, succeededToday, failedToday int64) []model.FunctionDay {
		days := []model.FunctionDay{{Day: "2026-12-23", Fun: "x", Succeeded: succeededToday, Failed: failedToday}}
		for i := 1; i <= usualDays; i++ {
			days = append(days, model.FunctionDay{Day: today.AddDate(0, 0, -i).Format(time.DateOnly), Fun: "x", Succeeded: succeeded, Failed: failed})
		}
		return days
	}
	for name, test := range map[string]struct {
		days  []model.FunctionDay
		first string
		want  bool
	}{
		"an uptick":                     {history(95, 5, 80, 20), "2026-01-01", true},
		"as usual":                      {history(95, 5, 95, 6), "2026-01-01", false},
		"more runs with the same share": {history(95, 5, 950, 50), "2026-01-01", false},
		"never failed before":           {history(100, 0, 90, 10), "2026-01-01", true},
		"only a few failures":           {history(100, 0, 91, 9), "2026-01-01", false},
		"always fails half of the time": {history(5, 5, 0, 20), "2026-01-01", true},
		"new function":                  {history(0, 0, 0, 10), "2026-01-01", true},
		"counts too new":                {history(95, 5, 80, 20), "2026-12-17", false},
		"a week of counts":              {history(95, 5, 80, 20), "2026-12-16", true},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, test.want, len(unusual(test.days, today, test.first)) == 1)
		})
	}
}
