// Package survey checks the questions of saved jobs and puts the answers into the jobs.
package survey

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

const (
	maxQuestions = 30
	maxChoices   = 100
	maxText      = 4096
	maxTextarea  = 65536
)

var (
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	placeholder  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	types        = []string{model.SurveyText, model.SurveyTextarea, model.SurveyInteger, model.SurveyFloat, model.SurveyChoice, model.SurveyMultichoice}
)

// Validate returns what is wrong with the questions, or an empty text.
func Validate(questions []model.SurveyQuestion) string {
	if len(questions) > maxQuestions {
		return fmt.Sprintf("A survey can have at most %d questions.", maxQuestions)
	}
	seen := map[string]bool{}
	for _, question := range questions {
		name := question.Variable
		choices := question.Type == model.SurveyChoice || question.Type == model.SurveyMultichoice
		switch {
		case !variableName.MatchString(name):
			return "Variable names start with a letter or an underscore and contain only letters, digits and underscores."
		case seen[name]:
			return "The variable " + name + " is asked twice."
		case strings.TrimSpace(question.Label) == "" || utf8.RuneCountInString(question.Label) > 255:
			return "Every question needs a label with at most 255 characters."
		case utf8.RuneCountInString(question.Help) > 1000:
			return "Help texts can have at most 1000 characters."
		case !slices.Contains(types, question.Type):
			return "The question " + question.Label + " has no known type."
		case choices && (len(question.Choices) == 0 || len(question.Choices) > maxChoices):
			return fmt.Sprintf("The question %s needs between 1 and %d choices.", question.Label, maxChoices)
		case !choices && len(question.Choices) > 0:
			return "Only choice questions have choices."
		case question.Min != nil && question.Max != nil && *question.Min > *question.Max:
			return "The minimum of " + question.Label + " is larger than its maximum."
		case !finite(question.Min) || !finite(question.Max):
			return "The limits of " + question.Label + " must be numbers."
		}
		unique := map[string]bool{}
		for _, choice := range question.Choices {
			if choice == "" || utf8.RuneCountInString(choice) > 255 || unique[choice] {
				return "The choices of " + question.Label + " must be different and have between 1 and 255 characters."
			}
			unique[choice] = true
		}
		if question.Default != nil {
			if _, problem := check(question, question.Default); problem != "" {
				return "The default of " + question.Label + " is not valid: " + problem
			}
		}
		seen[name] = true
	}
	return ""
}

func finite(value *float64) bool {
	return value == nil || (!math.IsNaN(*value) && !math.IsInf(*value, 0))
}

// Resolve checks the answers and fills in defaults. It returns the values to use, or what is wrong.
// Questions that are neither answered nor have a default are left out.
func Resolve(questions []model.SurveyQuestion, answers map[string]any) (map[string]any, string) {
	asked := map[string]bool{}
	values := map[string]any{}
	for _, question := range questions {
		asked[question.Variable] = true
		answer, given := answers[question.Variable]
		if !given || answer == nil || answer == "" {
			answer = question.Default
		}
		if answer == nil || answer == "" {
			if question.Required {
				return nil, question.Label + " needs an answer."
			}
			continue
		}
		value, problem := check(question, answer)
		if problem != "" {
			return nil, question.Label + ": " + problem
		}
		if list, ok := value.([]string); ok && len(list) == 0 && question.Required {
			return nil, question.Label + " needs an answer."
		}
		values[question.Variable] = value
	}
	for name := range answers {
		if !asked[name] {
			return nil, "The survey has no question " + name + "."
		}
	}
	return values, ""
}

// check returns the answer in the type that the question asks for, or what is wrong with it.
func check(question model.SurveyQuestion, answer any) (any, string) {
	switch question.Type {
	case model.SurveyText, model.SurveyTextarea:
		text, ok := answer.(string)
		if !ok {
			return nil, "the answer must be a text."
		}
		limit := maxText
		if question.Type == model.SurveyTextarea {
			limit = maxTextarea
		} else if strings.ContainsAny(text, "\r\n") {
			return nil, "the answer must be a single line."
		}
		length := float64(utf8.RuneCountInString(text))
		if length > float64(limit) || !inRange(question, length) {
			return nil, "the answer is too short or too long."
		}
		return text, ""
	case model.SurveyInteger, model.SurveyFloat:
		number, ok := answer.(float64)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, "the answer must be a number."
		}
		if !inRange(question, number) {
			return nil, "the answer is out of range."
		}
		if question.Type == model.SurveyFloat {
			return number, ""
		}
		if number != math.Trunc(number) || math.Abs(number) > 1<<53 {
			return nil, "the answer must be a whole number."
		}
		return int64(number), ""
	case model.SurveyChoice:
		text, ok := answer.(string)
		if !ok || !slices.Contains(question.Choices, text) {
			return nil, "the answer must be one of the choices."
		}
		return text, ""
	case model.SurveyMultichoice:
		list, ok := answer.([]any)
		if !ok {
			return nil, "the answer must be a list of choices."
		}
		chosen := make([]string, 0, len(list))
		for _, item := range list {
			text, ok := item.(string)
			if !ok || !slices.Contains(question.Choices, text) || slices.Contains(chosen, text) {
				return nil, "the answer must be a list of different choices."
			}
			chosen = append(chosen, text)
		}
		return chosen, ""
	}
	return nil, "the question has no known type."
}

func inRange(question model.SurveyQuestion, value float64) bool {
	return (question.Min == nil || value >= *question.Min) && (question.Max == nil || value <= *question.Max)
}

// Command puts the values into the target and the arguments, where they replace {{ variable }}.
// Placeholders of questions without an answer become empty. Other placeholders stay, because Salt
// may use them in templates.
func Command(command model.JobCommand, questions []model.SurveyQuestion, values map[string]any) model.JobCommand {
	if len(questions) == 0 {
		return command
	}
	asked := map[string]bool{}
	for _, question := range questions {
		asked[question.Variable] = true
	}
	fill := func(value any) any { return replace(value, asked, values) }
	command.Tgt, _ = fill(command.Tgt).(string)
	command.Args, _ = fill(command.Args).([]any)
	command.Kwargs, _ = fill(command.Kwargs).(map[string]any)
	return command
}

func replace(value any, asked map[string]bool, values map[string]any) any {
	switch value := value.(type) {
	case string:
		// A placeholder on its own keeps the type of the answer, such as a number or a list.
		if match := placeholder.FindStringSubmatch(value); match != nil && match[0] == value && asked[match[1]] {
			if answer, ok := values[match[1]]; ok {
				return answer
			}
			return ""
		}
		return placeholder.ReplaceAllStringFunc(value, func(found string) string {
			name := placeholder.FindStringSubmatch(found)[1]
			if !asked[name] {
				return found
			}
			return text(values[name])
		})
	case []any:
		replaced := make([]any, len(value))
		for i, item := range value {
			replaced[i] = replace(item, asked, values)
		}
		return replaced
	case map[string]any:
		replaced := make(map[string]any, len(value))
		for key, item := range value {
			replaced[key] = replace(item, asked, values)
		}
		return replaced
	}
	return value
}

func text(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case []string:
		return strings.Join(value, ",")
	}
	return fmt.Sprint(value)
}

// Playbook adds the values to the variables of the playbook, and puts them into the target.
func Playbook(job model.PlaybookJob, questions []model.SurveyQuestion, values map[string]any) model.PlaybookJob {
	if len(questions) == 0 {
		return job
	}
	variables := maps.Clone(job.Variables)
	if variables == nil {
		variables = map[string]any{}
	}
	maps.Copy(variables, values)
	job.Variables = variables
	job.Tgt = Command(model.JobCommand{Tgt: job.Tgt}, questions, values).Tgt
	return job
}

// Apply answers the survey of a saved job and returns the job to run, or what is wrong.
func Apply(template model.JobTemplate, answers map[string]any) (model.JobCommand, *model.PlaybookJob, string) {
	values, problem := Resolve(template.Survey, answers)
	if problem != "" {
		return model.JobCommand{}, nil, problem
	}
	if template.Playbook != nil {
		job := Playbook(*template.Playbook, template.Survey, values)
		return model.JobCommand{}, &job, ""
	}
	return Command(template.Job, template.Survey, values), nil, ""
}
