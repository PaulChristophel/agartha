package upkeep

import (
	"context"
	"fmt"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

const (
	// countEvery is how often to count the returns of the day.
	countEvery = 15 * time.Minute
	// keepFunctionDays is how long the counts go back.
	keepFunctionDays = 730
)

// succeeded tells whether a return is one of a success. Salt keeps the flag of runners and wheel
// functions only inside of their return, and then stores "false" for all of them.
const succeeded = `CASE WHEN (fun LIKE 'runner.%%' OR fun LIKE 'wheel.%%') AND POSITION($nul$\u0000$nul$ IN full_ret::text) = 0
	THEN COALESCE(full_ret::jsonb -> 'return' ->> 'success', success::text) ELSE success::text END = 'true'`

// countFunctions counts the returns per function and day, from the last day that it counted on. The
// first time, that is all of them.
func (s *Service) countFunctions(ctx context.Context) error {
	if time.Since(s.counted) < countEvery {
		return nil
	}
	s.counted = time.Now()
	database := s.Database.WithContext(ctx)
	today := midnight(time.Now())
	oldest := today.AddDate(0, 0, -keepFunctionDays)
	day, err := s.lastCounted(database)
	if err == nil && day == nil {
		err = database.Table(s.Tables.SaltReturns).Select("MIN(alter_time)").Row().Scan(&day)
	}
	if err != nil || day == nil {
		return err
	}
	from := midnight(day.Local())
	if from.Before(oldest) {
		from = oldest
	}
	for ; !from.After(today); from = from.AddDate(0, 0, 1) {
		alone := false
		err := s.alone(ctx, countLock, func(tx *gorm.DB) error {
			alone = true
			// Rows may be deleted between two counts, so a count never goes down.
			return tx.Exec(fmt.Sprintf(`INSERT INTO function_days (day, fun, succeeded, failed)
				SELECT ?::date, fun, COUNT(*) FILTER (WHERE ok), COUNT(*) FILTER (WHERE ok IS NOT TRUE)
				FROM (SELECT fun, `+succeeded+` AS ok FROM %s WHERE alter_time >= ? AND alter_time < ?) AS returns
				GROUP BY fun
				ON CONFLICT (day, fun) DO UPDATE SET succeeded = GREATEST(function_days.succeeded, EXCLUDED.succeeded),
					failed = GREATEST(function_days.failed, EXCLUDED.failed)`, s.Tables.SaltReturns),
				from.Format(time.DateOnly), from, from.AddDate(0, 0, 1)).Error
		})
		// Another server at it goes on with the next days. Going ahead of it could leave a gap.
		if err != nil || !alone {
			return err
		}
	}
	return database.Delete(&model.FunctionDay{}, "day < ?", oldest.Format(time.DateOnly)).Error
}

// lastCounted returns the last day with counts. All days before it are complete.
func (s *Service) lastCounted(database *gorm.DB) (*time.Time, error) {
	var text *string
	if err := database.Raw("SELECT to_char(MAX(day), 'YYYY-MM-DD') FROM function_days").Row().Scan(&text); err != nil || text == nil {
		return nil, err
	}
	day, err := time.ParseInLocation(time.DateOnly, *text, time.Local)
	return &day, err
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}
