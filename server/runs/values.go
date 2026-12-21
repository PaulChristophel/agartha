package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/survey"
)

// receive gives the playbook of a step the values that earlier steps set with set_stats, as far as
// its saved job asks for them. It returns what is wrong with them, or an empty text: the job
// shouldn't run with another value than the one that was meant for it.
func (s *Service) receive(ctx context.Context, run *model.JobRun) (string, error) {
	if run.ParentID == nil || run.Playbook == nil {
		return "", nil
	}
	var rollout model.JobRun
	if err := s.database.WithContext(ctx).First(&rollout, *run.ParentID).Error; err != nil {
		return "", err
	}
	if run.Step >= len(rollout.Steps) || len(rollout.Steps[run.Step].Accepts) == 0 {
		return "", nil
	}
	var started []model.JobRun
	err := s.database.WithContext(ctx).
		Where("parent_id = ? AND step IN ? AND jid <> '' AND playbook IS NOT NULL", rollout.ID, earlier(rollout.Steps, run.Step)).
		Order("step").Find(&started).Error
	if err != nil {
		return "", err
	}
	received, problem := map[string]any{}, ""
	for _, step := range started {
		results, err := s.records.results(ctx, step.JID)
		if err != nil {
			return "", err
		}
		for _, question := range rollout.Steps[run.Step].Accepts {
			value, found, same := statOf(results, question.Variable)
			if !found {
				continue
			}
			if !same {
				return fmt.Sprintf("Step %d set different values for %s on its hosts, so it isn't clear which one to use.", step.Step+1, question.Variable), nil
			}
			if value, problem = accept(question, value); problem != "" {
				return fmt.Sprintf("The value that step %d set for %s can't be used: %s", step.Step+1, question.Variable, problem), nil
			}
			received[question.Variable] = value
		}
	}
	if len(received) == 0 {
		return "", nil
	}
	playbook := *run.Playbook
	playbook.Variables = maps.Clone(playbook.Variables)
	for name, value := range received {
		playbook.Variables = withVariable(playbook.Variables, name, value)
	}
	run.Playbook, run.Received = &playbook, received
	return "", s.database.WithContext(ctx).Model(run).Select("Received").UpdateColumns(run).Error
}

// earlier returns the steps that a step follows, directly or not.
func earlier(steps []model.RunStep, step int) []int {
	found := []int{}
	pending := []int{step}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		for _, after := range conditions(next, steps[next].After) {
			if !slices.Contains(found, after.Step) {
				found, pending = append(found, after.Step), append(pending, after.Step)
			}
		}
	}
	return found
}

// accept checks a value as if someone had answered the question with it.
func accept(question model.SurveyQuestion, value any) (any, string) {
	if hasTemplate(value) {
		// It can come from a machine that shouldn't decide what runs on others.
		return nil, "it holds a template, which Ansible would run."
	}
	switch question.Type {
	case model.SurveyInteger, model.SurveyFloat:
		// Ansible turns many values into texts.
		if text, ok := value.(string); ok {
			if number, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
				value = number
			}
		}
	case model.SurveyText, model.SurveyTextarea, model.SurveyChoice:
		switch number := value.(type) {
		case float64:
			value = strconv.FormatFloat(number, 'f', -1, 64)
		case bool:
			value = strconv.FormatBool(number)
		}
	}
	if value == nil || value == "" {
		return nil, "it is empty."
	}
	values, problem := survey.Resolve([]model.SurveyQuestion{question}, map[string]any{question.Variable: value})
	if problem != "" {
		return nil, strings.TrimPrefix(problem, question.Label+": ")
	}
	return values[question.Variable], ""
}

func hasTemplate(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, "{{") || strings.Contains(value, "{%") || strings.Contains(value, "{#")
	case []any:
		return slices.ContainsFunc(value, hasTemplate)
	case map[string]any:
		for key, item := range value {
			if hasTemplate(key) || hasTemplate(item) {
				return true
			}
		}
	}
	return false
}

// statOf finds what the playbook of a job set for a variable, and whether all its hosts agree on it.
func statOf(results []result, name string) (value any, found, same bool) {
	for _, item := range results {
		set, ok, agreed := statIn(output(item.Return.Data), name)
		switch {
		case !ok:
		case !agreed:
			return nil, true, false
		case !found:
			value, found = set, true
		case !reflect.DeepEqual(value, set):
			return nil, true, false
		}
	}
	return value, found, true
}

// output returns what Ansible's JSON callback printed: as it is from minions, and as the output of a
// command from the Salt master and from runners.
func output(value any) map[string]any {
	fields := object(value)
	switch {
	case fields == nil:
		return nil
	case fields["plays"] != nil:
		return normal(fields)
	case fields["return"] != nil:
		return output(fields["return"])
	}
	text, _ := fields["stdout"].(string)
	var printed map[string]any
	if json.Unmarshal([]byte(text), &printed) != nil {
		return nil
	}
	return printed
}

// normal makes sure that all numbers have the same type.
func normal(fields map[string]any) map[string]any {
	var plain map[string]any
	encoded, err := json.Marshal(fields)
	if err != nil || json.Unmarshal(encoded, &plain) != nil {
		return nil
	}
	return plain
}

// statIn finds the last value that set_stats kept for a variable, and whether all hosts of that task
// agree on it. Ansible's own summary would add up the numbers of the hosts and join their texts, even
// if they are the same.
func statIn(printed map[string]any, name string) (value any, found, same bool) {
	same = true
	plays, _ := printed["plays"].([]any)
	for _, play := range plays {
		tasks, _ := object(play)["tasks"].([]any)
		for _, task := range tasks {
			set := []any{}
			for _, answer := range object(object(task)["hosts"]) {
				if kept, ok := keptBy(answer, name); ok {
					set = append(set, kept)
				}
			}
			if len(set) > 0 {
				value, found = set[0], true
				same = !slices.ContainsFunc(set, func(other any) bool { return !reflect.DeepEqual(set[0], other) })
			}
		}
	}
	return value, found, same
}

// keptBy reads the result of a task on a host. In a loop, the last item wins.
func keptBy(answer any, name string) (value any, found bool) {
	items, _ := object(answer)["results"].([]any)
	for _, item := range append([]any{answer}, items...) {
		set := object(object(item)["ansible_stats"])
		if perHost, _ := set["per_host"].(bool); perHost {
			continue
		}
		if kept, ok := object(set["data"])[name]; ok {
			value, found = kept, true
		}
	}
	return value, found
}
