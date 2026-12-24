package upkeep

import (
	"context"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// retryAfter keeps a refresh that fails, or that finds no minions, from starting all the time.
	retryAfter = time.Hour
	// keepConformityDays is how long the history goes back.
	keepConformityDays = 730
)

// refreshConformity collects the conformity data again once it is too old.
func (s *Service) refreshConformity(ctx context.Context) error {
	hours := s.Options().Conformity.RefreshHours
	if hours == 0 || time.Since(s.refreshTried) < retryAfter {
		return nil
	}
	return s.alone(ctx, refreshLock, func(tx *gorm.DB) error {
		var refreshed *time.Time
		if err := tx.Raw("SELECT MAX(refreshed_at) FROM mat_conformity").Row().Scan(&refreshed); err != nil {
			return err
		}
		if refreshed != nil && time.Since(*refreshed) < time.Duration(hours)*time.Hour {
			return nil
		}
		s.refreshTried = time.Now()
		return tx.Exec("REFRESH MATERIALIZED VIEW CONCURRENTLY mat_conformity").Error
	})
}

// storeConformity keeps the totals of the latest refresh, whoever started it. The last one of a day
// wins.
func (s *Service) storeConformity(ctx context.Context) error {
	database := s.Database.WithContext(ctx)
	var counts struct {
		Total, Conforming, NonConforming, FailedToRun, NoHighstate int64
		RefreshedAt                                                *time.Time
	}
	err := database.Raw(`SELECT COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'conforming') AS conforming,
		COUNT(*) FILTER (WHERE status = 'non_conforming') AS non_conforming,
		COUNT(*) FILTER (WHERE status = 'failed_to_run') AS failed_to_run,
		COUNT(*) FILTER (WHERE status = 'no_highstate') AS no_highstate,
		MAX(refreshed_at) AS refreshed_at FROM mat_conformity`).Scan(&counts).Error
	if err != nil || counts.RefreshedAt == nil {
		return err
	}
	day := model.ConformityDay{
		Day: counts.RefreshedAt.Local().Format(time.DateOnly), Total: counts.Total, Conforming: counts.Conforming,
		NonConforming: counts.NonConforming, FailedToRun: counts.FailedToRun, NoHighstate: counts.NoHighstate,
		RefreshedAt: *counts.RefreshedAt,
	}
	if err := database.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "day"}}, UpdateAll: true}).Create(&day).Error; err != nil {
		return err
	}
	return database.Delete(&model.ConformityDay{}, "day < ?", time.Now().AddDate(0, 0, -keepConformityDays).Format(time.DateOnly)).Error
}
