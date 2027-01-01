package model

import "time"

// JobCommand is a Salt command as the Run page builds it.
type JobCommand struct {
	Client  string         `json:"client" example:"local"`
	Async   bool           `json:"async"`
	Batch   string         `json:"batch" example:"10%"`
	Timeout string         `json:"timeout" example:"30"`
	Tgt     string         `json:"tgt" example:"web*"`
	TgtType string         `json:"tgtType" example:"glob"`
	Fun     string         `json:"fun" example:"state.apply"`
	Args    []any          `json:"args" swaggertype:"array,object"`
	Kwargs  map[string]any `json:"kwargs" swaggertype:"object"`
}

// Shown returns the command as the API shows it: without arguments, their lists are empty rather than
// null. Jobs that someone saved through the API may lack them.
func (c JobCommand) Shown() JobCommand {
	if c.Args == nil {
		c.Args = []any{}
	}
	if c.Kwargs == nil {
		c.Kwargs = map[string]any{}
	}
	return c
}

// The places where Ansible can run.
const (
	OnMinions = "minions"
	OnMaster  = "master"
	// OnRunner is a minion that reaches devices without a minion, which an inventory lists.
	OnRunner = "runner"
)

// PlaybookJob is a stored playbook with everything that is chosen to run it.
type PlaybookJob struct {
	PlaybookID uint `json:"playbook_id" example:"12"`
	// Version is 0 for the latest one at the time of the run.
	Version int `json:"version" example:"3"`
	// Place is where Ansible runs: on each of the minions, on the Salt master, or on the runner of an
	// inventory that lists devices.
	Place   string `json:"place" example:"minions" enums:"minions,master,runner"`
	Tgt     string `json:"tgt" example:"web*"`
	TgtType string `json:"tgtType" example:"glob"`
	// Groups are the inventory groups that the minions belong to.
	Groups    []string       `json:"groups"`
	Variables map[string]any `json:"variables" swaggertype:"object"`
	Tags      string         `json:"tags"`
	SkipTags  string         `json:"skipTags"`
	// Limit is an Ansible host pattern that narrows down the devices of a run from a runner.
	Limit string `json:"limit,omitempty" example:"displays"`
	// Check shows what would change without changing it.
	Check bool `json:"check"`
	// Diff shows what changed in files. Checks always do that.
	Diff bool `json:"diff,omitempty"`
	// Forks is how many hosts a run from the master or a runner works on at once, or 0 for Ansible's default.
	Forks int `json:"forks,omitempty" example:"20"`
	// Verbosity is how many times -v is given to a run from the master or a runner.
	Verbosity int `json:"verbosity,omitempty" example:"1"`
	// RestartSilent restarts the Salt minion through salt-ssh where it doesn't answer, before the
	// playbook runs on the minions or from the master.
	RestartSilent bool `json:"restart_silent,omitempty"`
	// SSHFallback lets a run from the master reach minions over SSH that don't answer.
	SSHFallback bool `json:"ssh_fallback,omitempty"`
	// Environment names one of the Ansible versions of the runner. Without it, the runner uses the
	// Ansible on its path.
	Environment string `json:"environment,omitempty" example:"2.16"`
	// Credentials are the IDs of the credentials that Ansible gets.
	Credentials []uint `json:"credentials"`
	// Devices are what a run from a runner works on. Agartha fills them in when the job starts.
	Devices *DeviceTarget `json:"devices,omitempty" swaggerignore:"true"`
	// InventoryID is where the variables and groups of minions come from. Agartha sets it if the
	// target is an inventory that has some. Together with another target, it runs on a part of them.
	InventoryID uint `json:"inventory_id,omitempty"`
	// Inventory holds those variables and groups. Agartha fills them in when the job starts.
	Inventory *InventoryAnsible `json:"inventory,omitempty" swaggerignore:"true"`
}

// Short returns the job as the history keeps and shows it, without the contents of the inventory.
func (j *PlaybookJob) Short() *PlaybookJob {
	if j == nil || (j.Devices == nil && j.Inventory == nil) {
		return j
	}
	short := *j
	short.Devices, short.Inventory = nil, nil
	return &short
}

// The results of a step that another one can wait for.
const (
	AfterSuccess = "success"
	AfterFailure = "failure"
	// AfterEnd is for both.
	AfterEnd = "always"
)

// StepAfter is a condition of a step: the result of an earlier one.
type StepAfter struct {
	// Step is the earlier step, counted from 0.
	Step int    `json:"step" example:"0"`
	When string `json:"when" example:"success" enums:"success,failure,always"`
}

// RolloutStep runs another saved job, usually once the step before it succeeded on all minions.
type RolloutStep struct {
	JobID uint `json:"job_id" example:"3"`
	// Answers answer the survey of the job. The survey of the rollout wins for the same variables.
	Answers map[string]any `json:"answers" swaggertype:"object"`
	// Tgt replaces the target of the job, if it is set.
	Tgt     string `json:"tgt" example:"web1"`
	TgtType string `json:"tgtType" example:"glob"`
	// After are the conditions of the step. Without the list, the step before has to succeed. With an
	// empty one, the step starts together with the rollout.
	After []StepAfter `json:"after"`
	// Any tells that one of the conditions is enough. Otherwise all of them have to be met.
	Any bool `json:"any"`
	// Wait is how many minutes pass between the end of the steps before and this one.
	Wait int `json:"wait" example:"30"`
	// Approval holds the rollout until someone lets the step start.
	Approval bool `json:"approval"`
	// ApprovalByOther keeps whoever started the rollout from approving the step. The owner of the
	// schedule counts as that for scheduled runs, and the owner of the token for API tokens.
	ApprovalByOther bool `json:"approval_by_other,omitempty"`
	// ApprovalTimeout is how many minutes the step waits for an approval before it counts as failed.
	// Steps that follow its failure then start. 0 means 7 days.
	ApprovalTimeout int `json:"approval_timeout,omitempty" example:"240"`
	// TimeLimit is how many minutes the step may take before it counts as failed.
	TimeLimit int `json:"time_limit" example:"60"`
}

// What a saved job does if another run of it hasn't finished.
const (
	OverlapAllow = "allow"
	// OverlapRefuse doesn't start the new run.
	OverlapRefuse = "refuse"
	// OverlapQueue lets the new run wait.
	OverlapQueue = "queue"
)

// JobTemplate is a saved job. Only its owner can see it unless it is shared with everyone or a team.
type JobTemplate struct {
	ID          uint       `gorm:"primaryKey;autoIncrement:true"`
	Name        string     `gorm:"type:varchar(255);not null;index"`
	Description string     `gorm:"type:text;not null;default:''"`
	Job         JobCommand `gorm:"type:jsonb;not null;serializer:json"`
	// Playbook is set if the job runs a playbook. Then Job is empty.
	Playbook *PlaybookJob `gorm:"type:jsonb;serializer:json"`
	// Steps are set if the job is a rollout. Then Job and Playbook are empty.
	Steps []RolloutStep `gorm:"type:jsonb;serializer:json"`
	// Survey asks for values when the job runs.
	Survey []SurveyQuestion `gorm:"type:jsonb;serializer:json"`
	// Notify is one of never, failure and always. It is for runs that someone starts by hand or with
	// an API token. Schedules have settings of their own.
	Notify   string   `gorm:"type:varchar(16);not null;default:'never'"`
	Channels []string `gorm:"type:jsonb;serializer:json"`
	// Overlap is one of allow, refuse and queue. Steps of a rollout wait in both of the last cases.
	Overlap string   `gorm:"type:varchar(16);not null;default:'allow'"`
	UserID  uint     `gorm:"not null;index"`
	User    AuthUser `gorm:"foreignKey:UserID;references:ID"`
	Shared  bool     `gorm:"index"`
	// EditedByID is set if someone other than the owner changed what the job runs, until the owner
	// saves it. Such a job never runs unattended with the rights of the owner.
	EditedByID *uint     `gorm:"column:edited_by_id"`
	EditedBy   *AuthUser `gorm:"foreignKey:EditedByID;references:ID;constraint:OnDelete:SET NULL"`
	CreatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (JobTemplate) TableName() string {
	return "job_templates"
}
