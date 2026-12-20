package model

// The kinds of survey questions.
const (
	SurveyText        = "text"
	SurveyTextarea    = "textarea"
	SurveyInteger     = "integer"
	SurveyFloat       = "float"
	SurveyChoice      = "choice"
	SurveyMultichoice = "multichoice"
)

// SurveyQuestion is asked when a saved job runs. The answer is a variable of the playbook, or
// replaces {{ variable }} in the command.
type SurveyQuestion struct {
	Variable string `json:"variable" example:"version"`
	Label    string `json:"label" example:"Version to deploy"`
	Help     string `json:"help"`
	Type     string `json:"type" enums:"text,textarea,integer,float,choice,multichoice"`
	Required bool   `json:"required"`
	// Default is used when the question isn't answered, such as when a schedule runs the job.
	Default any `json:"default" swaggertype:"object"`
	// Choices are the answers of choice and multichoice questions.
	Choices []string `json:"choices"`
	// Min and Max limit numbers, or the length of texts.
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}
