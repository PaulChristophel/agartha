package upkeep

import (
	"slices"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

const (
	// usualDays is how many days before a day show what is usual.
	usualDays = 14
	// leastUsualDays must have counts before anything counts as unusual.
	leastUsualDays = 7
	// leastFailures keeps a few failures of a function that hardly ever fails from being told about.
	leastFailures = 10
	// moreFailures is how many times the usual failures, and the usual share of them, are too many.
	moreFailures = 3
)

// failing finds the functions that failed far more often than usual today or yesterday. With
// yesterday, a problem that goes on isn't told about again after each midnight.
func failing(tx *gorm.DB, now time.Time) ([]string, error) {
	today := midnight(now)
	var first *string
	if err := tx.Raw("SELECT to_char(MIN(day), 'YYYY-MM-DD') FROM function_days").Row().Scan(&first); err != nil || first == nil {
		return nil, err
	}
	var days []model.FunctionDay
	err := tx.Model(&model.FunctionDay{}).Select("to_char(day, 'YYYY-MM-DD') AS day, fun, succeeded, failed").
		Where("day >= ?", today.AddDate(0, 0, -usualDays-1).Format(time.DateOnly)).Scan(&days).Error
	if err != nil {
		return nil, err
	}
	var found []string
	for _, day := range []time.Time{today, today.AddDate(0, 0, -1)} {
		found = append(found, unusual(days, day, *first)...)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// unusual compares the failures of a day with the days before it. A function that simply runs more
// often also fails more often, so the share of failures has to grow too.
func unusual(days []model.FunctionDay, day time.Time, first string) []string {
	date := day.Format(time.DateOnly)
	from := max(first, day.AddDate(0, 0, -usualDays).Format(time.DateOnly))
	if from > day.AddDate(0, 0, -leastUsualDays).Format(time.DateOnly) {
		return nil
	}
	start, err := time.ParseInLocation(time.DateOnly, from, time.Local)
	if err != nil {
		return nil
	}
	// Days with a change of the clock have 23 or 25 hours.
	before := day.Sub(start).Round(24*time.Hour).Hours() / 24
	type count struct{ failed, runs float64 }
	usual, now := map[string]count{}, map[string]count{}
	for _, row := range days {
		into := usual
		switch {
		case row.Day == date:
			into = now
		case row.Day < from || row.Day > date:
			continue
		}
		sum := into[row.Fun]
		into[row.Fun] = count{sum.failed + float64(row.Failed), sum.runs + float64(row.Failed+row.Succeeded)}
	}
	var found []string
	for fun, is := range now {
		was := usual[fun]
		share := 0.0
		if was.runs > 0 {
			share = was.failed / was.runs
		}
		if is.failed >= leastFailures && is.failed > moreFailures*was.failed/before &&
			is.failed/is.runs > min(moreFailures*share, (1+share)/2) {
			found = append(found, fun)
		}
	}
	return found
}
