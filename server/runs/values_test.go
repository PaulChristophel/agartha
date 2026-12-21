package runs

import (
	"encoding/json"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/model/custom"
	"github.com/stretchr/testify/require"
)

func answer(t *testing.T, text string) result {
	t.Helper()
	var data any
	require.NoError(t, json.Unmarshal([]byte(text), &data))
	return result{Return: custom.JSON{Data: data}}
}

func TestStatOf(t *testing.T) {
	task := func(data string) string {
		return `{"plays":[{"tasks":[{"hosts":{"localhost":{"ansible_stats":{"per_host":false,"data":` + data + `}}}}]}]}`
	}
	one, two := answer(t, task(`{"version":"1.2","count":3}`)), answer(t, task(`{"version":"1.3","count":3}`))
	value, found, same := statOf([]result{one, two}, "count")
	require.True(t, found && same)
	require.InDelta(t, 3, value, 0)
	_, _, same = statOf([]result{one, two}, "version")
	require.False(t, same)
	_, found, _ = statOf([]result{one, answer(t, `"No such minion"`), answer(t, `{"stdout":"broken"}`)}, "other")
	require.False(t, found)

	printed, err := json.Marshal(`{"plays":[],"global_custom_stats":{"version":"2"}}`)
	require.NoError(t, err)
	for _, text := range []string{`{"stdout":` + string(printed) + `,"retcode":0}`, `{"fun":"runner.salt.cmd","return":{"stdout":` + string(printed) + `}}`} {
		value, _, _ = statOf([]result{answer(t, text)}, "version")
		require.Equal(t, "2", value)
	}
}

func TestAccept(t *testing.T) {
	text := model.SurveyQuestion{Variable: "v", Label: "Version", Type: model.SurveyText}
	number := model.SurveyQuestion{Variable: "v", Label: "Count", Type: model.SurveyInteger}
	choice := model.SurveyQuestion{Variable: "v", Label: "Stage", Type: model.SurveyChoice, Choices: []string{"test", "live"}}
	for _, item := range []struct {
		question    model.SurveyQuestion
		value, want any
		problem     string
	}{
		{text, "1.2", "1.2", ""},
		{text, 3.0, "3", ""},
		{number, "4", int64(4), ""},
		{choice, "live", "live", ""},
		{choice, "other", nil, "one of the choices"},
		{number, "many", nil, "must be a number"},
		{text, "{{ lookup('pipe', 'id') }}", nil, "template"},
		{text, "", nil, "empty"},
		{text, map[string]any{"a": 1.0}, nil, "must be a text"},
	} {
		value, problem := accept(item.question, item.value)
		require.Equal(t, item.want, value)
		require.Contains(t, problem, item.problem)
		require.Equal(t, item.problem == "", problem == "")
	}
}

func TestEarlier(t *testing.T) {
	steps := []model.RunStep{{}, {After: []model.StepAfter{}}, {After: []model.StepAfter{after(0, "always")}}, {}}
	require.Equal(t, []int{2, 0}, earlier(steps, 3))
	require.Empty(t, earlier(steps, 1))
}
