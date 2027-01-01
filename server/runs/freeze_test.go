package runs

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func at(text string) time.Time {
	moment, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return moment
}

func TestFreezePeriod(t *testing.T) {
	start, end := at("2026-12-20T00:00:00Z"), at("2027-01-04T06:00:00Z")
	single := model.ChangeFreeze{Enabled: true, StartsAt: &start, EndsAt: &end, TimeZone: "UTC"}
	// Weekdays from 6:00 to 22:00 in Berlin, so that changes only happen at night.
	days := model.ChangeFreeze{Enabled: true, Cron: "0 6 * * 1-5", Duration: 16 * 60, TimeZone: "Europe/Berlin"}
	// From Friday evening to Monday morning.
	weekend := model.ChangeFreeze{Enabled: true, Cron: "0 18 * * 5", Duration: 60 * 60, TimeZone: "UTC"}
	off := single
	off.Enabled = false
	for name, test := range map[string]struct {
		freeze model.ChangeFreeze
		now    string
		until  string
	}{
		"before":              {single, "2026-12-19T23:59:59Z", ""},
		"at the start":        {single, "2026-12-20T00:00:00Z", "2027-01-04T06:00:00Z"},
		"at the end":          {single, "2027-01-04T06:00:00Z", ""},
		"switched off":        {off, "2026-12-25T00:00:00Z", ""},
		"early morning":       {days, "2026-12-21T04:59:00Z", ""},
		"weekday":             {days, "2026-12-21T05:00:00Z", "2026-12-21T21:00:00Z"},
		"summer time":         {days, "2026-07-01T04:00:00Z", "2026-07-01T20:00:00Z"},
		"night":               {days, "2026-12-21T21:00:00Z", ""},
		"Saturday":            {days, "2026-12-26T12:00:00Z", ""},
		"across days":         {weekend, "2026-12-27T12:00:00Z", "2026-12-28T06:00:00Z"},
		"after several days":  {weekend, "2026-12-28T06:00:00Z", ""},
		"between two of them": {weekend, "2026-12-30T12:00:00Z", ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, until, on := FreezePeriod(test.freeze, at(test.now))
			require.Equal(t, test.until != "", on)
			if on {
				require.True(t, until.Equal(at(test.until)), until)
			}
		})
	}
	require.True(t, NextFreeze(days, at("2026-12-26T12:00:00Z")).Equal(at("2026-12-28T05:00:00Z")))
	require.Nil(t, NextFreeze(single, at("2026-12-25T00:00:00Z")))
	require.Nil(t, NextFreeze(off, at("2026-12-01T00:00:00Z")))
}

func TestValidateFreeze(t *testing.T) {
	now, later := at("2026-12-20T00:00:00Z"), at("2026-12-21T00:00:00Z")
	far := now.AddDate(2, 0, 0)
	for name, test := range map[string]struct {
		freeze model.ChangeFreeze
		ok     bool
	}{
		"single":                  {model.ChangeFreeze{StartsAt: &now, EndsAt: &later, TimeZone: "UTC"}, true},
		"without times":           {model.ChangeFreeze{TimeZone: "UTC"}, false},
		"without an end":          {model.ChangeFreeze{StartsAt: &now, TimeZone: "UTC"}, false},
		"ends first":              {model.ChangeFreeze{StartsAt: &later, EndsAt: &now, TimeZone: "UTC"}, false},
		"too long":                {model.ChangeFreeze{StartsAt: &now, EndsAt: &far, TimeZone: "UTC"}, false},
		"unknown zone":            {model.ChangeFreeze{StartsAt: &now, EndsAt: &later, TimeZone: "Mars"}, false},
		"zone of the server":      {model.ChangeFreeze{StartsAt: &now, EndsAt: &later, TimeZone: "Local"}, false},
		"comes back":              {model.ChangeFreeze{Cron: "0 6 * * 1-5", Duration: 960, TimeZone: "UTC"}, true},
		"whole days":              {model.ChangeFreeze{Cron: "0 0 * * *", Duration: 1440, TimeZone: "Europe/Berlin"}, true},
		"both":                    {model.ChangeFreeze{StartsAt: &now, EndsAt: &later, Cron: "0 6 * * *", Duration: 60, TimeZone: "UTC"}, false},
		"no duration":             {model.ChangeFreeze{Cron: "0 6 * * *", TimeZone: "UTC"}, false},
		"more than a week":        {model.ChangeFreeze{Cron: "0 6 1 * *", Duration: 7*24*60 + 1, TimeZone: "UTC"}, false},
		"bad cron":                {model.ChangeFreeze{Cron: "every day", Duration: 60, TimeZone: "UTC"}, false},
		"overlaps itself":         {model.ChangeFreeze{Cron: "0 * * * *", Duration: 180, TimeZone: "UTC"}, false},
		"overlaps on some days":   {model.ChangeFreeze{Cron: "0 6 * * 1,2", Duration: 2000, TimeZone: "UTC"}, false},
		"overlaps within minutes": {model.ChangeFreeze{Cron: "*/10 * * * *", Duration: 30, TimeZone: "UTC"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			problem := ValidateFreeze(test.freeze, now)
			require.Equal(t, test.ok, problem == "", problem)
		})
	}
}

func TestFreezeStops(t *testing.T) {
	from := at("2026-12-20T00:00:00Z")
	freeze := activeFreeze{model.ChangeFreeze{ExemptJobs: []uint{1}}, from, from.Add(time.Hour)}
	exempt, other := uint(1), uint(2)
	before, during := from.Add(-time.Minute), from.Add(time.Minute)
	for name, test := range map[string]struct {
		run     model.JobRun
		rollout *model.JobRun
		stops   bool
	}{
		"on its own":                  {model.JobRun{SavedJobID: &other, CreatedAt: during}, nil, true},
		"exempt":                      {model.JobRun{SavedJobID: &exempt, CreatedAt: during}, nil, false},
		"by hand":                     {model.JobRun{SavedJobID: &other, ByHand: true}, nil, false},
		"by hand, queued before":      {model.JobRun{ByHand: true, CreatedAt: before}, nil, true},
		"step":                        {model.JobRun{StepJobID: &other}, &model.JobRun{SavedJobID: &other, CreatedAt: before}, true},
		"step of an exempt rollout":   {model.JobRun{StepJobID: &other}, &model.JobRun{SavedJobID: &exempt, CreatedAt: before}, false},
		"exempt step":                 {model.JobRun{StepJobID: &exempt}, &model.JobRun{SavedJobID: &other, CreatedAt: before}, false},
		"step, by hand before":        {model.JobRun{StepJobID: &other}, &model.JobRun{ByHand: true, CreatedAt: before}, true},
		"step, by hand in the freeze": {model.JobRun{StepJobID: &other}, &model.JobRun{ByHand: true, CreatedAt: during}, false},
	} {
		t.Run(name, func(t *testing.T) { require.Equal(t, test.stops, freeze.stops(test.run, test.rollout)) })
	}
}
