package survey

import (
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var questions = []model.SurveyQuestion{
	{Variable: "version", Label: "Version", Type: model.SurveyText, Required: true, Max: new(float64(10))},
	{Variable: "count", Label: "Count", Type: model.SurveyInteger, Default: float64(2), Min: new(float64(1)), Max: new(float64(5))},
	{Variable: "env", Label: "Environment", Type: model.SurveyChoice, Choices: []string{"test", "prod"}},
	{Variable: "roles", Label: "Roles", Type: model.SurveyMultichoice, Choices: []string{"web", "db"}},
}

func TestValidate(t *testing.T) {
	assert.Empty(t, Validate(questions))
	for _, broken := range [][]model.SurveyQuestion{
		{{Variable: "1x", Label: "X", Type: model.SurveyText}},
		{{Variable: "x", Label: "X", Type: model.SurveyText}, {Variable: "x", Label: "Y", Type: model.SurveyText}},
		{{Variable: "x", Label: " ", Type: model.SurveyText}},
		{{Variable: "x", Label: "X", Type: "password"}},
		{{Variable: "x", Label: "X", Type: model.SurveyChoice}},
		{{Variable: "x", Label: "X", Type: model.SurveyChoice, Choices: []string{"a", "a"}}},
		{{Variable: "x", Label: "X", Type: model.SurveyText, Choices: []string{"a"}}},
		{{Variable: "x", Label: "X", Type: model.SurveyInteger, Min: new(float64(3)), Max: new(float64(1))}},
		{{Variable: "x", Label: "X", Type: model.SurveyInteger, Default: 1.5}},
	} {
		assert.NotEmpty(t, Validate(broken), "%+v", broken)
	}
}

func TestResolve(t *testing.T) {
	values, problem := Resolve(questions, map[string]any{"version": "1.2", "roles": []any{"db"}})
	require.Empty(t, problem)
	assert.Equal(t, map[string]any{"version": "1.2", "count": int64(2), "roles": []string{"db"}}, values)

	for _, answers := range []map[string]any{
		{},
		{"version": "1\n2"},
		{"version": "12345678901"},
		{"version": "1", "count": 2.5},
		{"version": "1", "count": float64(9)},
		{"version": "1", "env": "staging"},
		{"version": "1", "roles": []any{"web", "web"}},
		{"version": "1", "other": "x"},
	} {
		_, problem := Resolve(questions, answers)
		assert.NotEmpty(t, problem, "%v", answers)
	}
}

func TestCommandKeepsTypesAndOtherTemplates(t *testing.T) {
	command := model.JobCommand{
		Tgt:  "{{ env }}-*",
		Args: []any{"{{version}}", "pkg-{{ version }}", "{{ grains.id }}"},
		Kwargs: map[string]any{
			"pillar": map[string]any{"count": "{{ count }}", "roles": "{{ roles }}", "unset": "{{ env }}"},
		},
	}
	values, _ := Resolve(questions, map[string]any{"version": "1.2", "roles": []any{"web", "db"}})
	filled := Command(command, questions, values)
	assert.Equal(t, "-*", filled.Tgt)
	assert.Equal(t, []any{"1.2", "pkg-1.2", "{{ grains.id }}"}, filled.Args)
	assert.Equal(t, map[string]any{"count": int64(2), "roles": []string{"web", "db"}, "unset": ""}, filled.Kwargs["pillar"])
	// The saved job stays as it was.
	assert.Equal(t, "{{ env }}-*", command.Tgt)
}

func TestApplyAddsVariablesToPlaybooks(t *testing.T) {
	template := model.JobTemplate{
		Survey:   questions,
		Playbook: &model.PlaybookJob{Tgt: "{{ env }}*", Variables: map[string]any{"version": "old", "keep": true}},
	}
	_, job, problem := Apply(template, map[string]any{"version": "2", "env": "prod"})
	require.Empty(t, problem)
	assert.Equal(t, "prod*", job.Tgt)
	assert.Equal(t, map[string]any{"version": "2", "count": int64(2), "env": "prod", "keep": true}, job.Variables)
	assert.Equal(t, "old", template.Playbook.Variables["version"])
}
