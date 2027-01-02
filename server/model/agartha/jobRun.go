package model

import "time"

// The states of a run.
const (
	// RunQueued means that the run waits for another run of its job, for its runner, or for the end
	// of a change freeze. No server works on it.
	RunQueued = "queued"
	// RunStarting means that the job isn't at Salt yet. Copying a playbook and installing what it
	// needs comes first.
	RunStarting  = "starting"
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	// RunMissed means that a schedule came up but its job was never started.
	RunMissed = "missed"
)

// JobRun is a job that Agartha started itself: for a schedule, or a playbook for a user.
type JobRun struct {
	ID         uint         `gorm:"primaryKey;autoIncrement:true"`
	UserID     uint         `gorm:"not null;index;uniqueIndex:idx_job_runs_request,priority:1"`
	User       AuthUser     `gorm:"foreignKey:UserID;references:ID"`
	ScheduleID *uint        `gorm:"index"`
	Schedule   *JobSchedule `gorm:"foreignKey:ScheduleID;references:ID;constraint:OnDelete:SET NULL"`
	Name       string       `gorm:"type:varchar(255);not null"`
	State      string       `gorm:"type:varchar(16);not null;index"`
	// RequestKey is the Idempotency-Key of the request that started the run, if it had one. Another
	// request of the user with the same key gets this run instead of a new one.
	RequestKey *string `gorm:"type:varchar(255);uniqueIndex:idx_job_runs_request,priority:2"`
	// RequestHash tells whether another request with the key asks for the same.
	RequestHash string `gorm:"type:varchar(64);not null;default:''"`
	// JID is empty until Salt started the job, and for commands that Salt only runs while the
	// request is open.
	JID string `gorm:"column:jid;type:varchar(20);not null;default:''"`
	// HandedOver is set right before Salt gets the job, and PlannedJID is the ID that Agartha chose for
	// it, if it can. They tell what became of the job if Agartha stops before it stores the JID.
	HandedOver bool   `gorm:"not null;default:false"`
	PlannedJID string `gorm:"column:planned_jid;type:varchar(20);not null;default:''"`
	// OnMaster tells that the job runs on the Salt master rather than on minions.
	OnMaster bool `gorm:"not null;default:false"`
	// Playbook is what ran, with the survey answered, so that it can run again.
	Playbook *PlaybookJob `gorm:"type:jsonb;serializer:json"`
	// AdHoc is set for a module that a runner ran on devices without a playbook.
	AdHoc *AdHocCommand `gorm:"type:jsonb;serializer:json"`
	// Command is set for the steps of a rollout that run a command, and for other commands while they
	// are queued.
	Command *JobCommand `gorm:"type:jsonb;serializer:json"`
	// SavedJobID is the saved job that the run came from, if any. Who has the job through a team can
	// see the run. The job may be gone.
	SavedJobID *uint `gorm:"index"`
	// NotifiesJob tells that the settings of the saved job decide who hears about the run, because
	// someone started it by hand or with an API token. Those of the schedule do for its runs, and a
	// schedule that is gone tells nobody.
	NotifiesJob bool `gorm:"not null;default:false"`
	// ByHand tells that someone started the run in the browser. Change freezes let it through then. For
	// a step, its rollout counts.
	ByHand bool `gorm:"not null;default:false"`
	// StepJobID is the saved job of a step of a rollout. Its runs may not overlap either, but unlike
	// SavedJobID, it lets nobody see the run.
	StepJobID *uint
	// Runner is the minion from which a playbook reaches devices, and DeviceListID the inventory that
	// chose it. Both count for the limit of the runner.
	Runner       string `gorm:"type:varchar(255);not null;default:''"`
	DeviceListID *uint
	// QueuedSince is set while the run is queued.
	QueuedSince *time.Time `gorm:"type:timestamp with time zone"`
	// Frozen tells that a change freeze holds the queued run back, or refused it.
	Frozen bool `gorm:"not null;default:false"`
	// ThawedAt is when a change freeze last let go of the queued run. How long it may wait counts from
	// then.
	ThawedAt *time.Time `gorm:"type:timestamp with time zone"`
	// AuditID is the audit entry that a queued run completes once it starts.
	AuditID uint64 `gorm:"not null;default:0"`
	// Steps are set for a rollout. Each of them becomes a run of its own, which has the rollout as
	// its parent.
	Steps    []RunStep `gorm:"type:jsonb;serializer:json"`
	ParentID *uint     `gorm:"uniqueIndex:idx_job_runs_step"`
	Parent   *JobRun   `gorm:"foreignKey:ParentID;references:ID;constraint:OnDelete:CASCADE"`
	Step     int       `gorm:"not null;default:0;uniqueIndex:idx_job_runs_step"`
	// Trigger holds what a webhook told, if one started the run.
	Trigger map[string]string `gorm:"type:jsonb;serializer:json"`
	// Report says where to mark the commit of the webhook with the result.
	Report *GitReport `gorm:"type:jsonb;serializer:json"`
	// ReportDue is when to look whether there is something to report. Without it, there is nothing left.
	ReportDue *time.Time `gorm:"type:timestamp with time zone;index"`
	// ReportedState is what the commit shows, as far as Agartha knows.
	ReportedState string `gorm:"type:varchar(255);not null;default:''"`
	// ReportTries counts failed tries to report the current state.
	ReportTries int `gorm:"not null;default:0"`
	// ReportError tells why the commit doesn't show the result.
	ReportError string `gorm:"type:text;not null;default:''"`
	// Received are the values that a step of a rollout got from the playbooks of earlier steps.
	Received map[string]any `gorm:"type:jsonb;serializer:json"`
	// WaitingSince is set while a step of a rollout needs an approval.
	WaitingSince *time.Time `gorm:"type:timestamp with time zone"`
	Approvals    []Approval `gorm:"type:jsonb;serializer:json"`
	// Asked are the steps for which someone was asked to approve them.
	Asked []Asked `gorm:"type:jsonb;serializer:json"`
	// Secrets is the folder of the run's credentials on its minions, which is removed at the end.
	Secrets string `gorm:"type:varchar(255);not null;default:''"`
	// Minions are those that Salt sent the job to.
	Minions []string `gorm:"type:jsonb;not null;serializer:json"`
	// Reached are the minions that a playbook from the master works on, through Salt or over SSH. Its inventory
	// names them as hosts.
	Reached []string `gorm:"type:jsonb;serializer:json"`
	// Problems are what went wrong on single minions.
	Problems []RunProblem `gorm:"type:jsonb;not null;serializer:json"`
	// Recovered are the minions that didn't answer before a playbook, and what was done about it.
	Recovered []RecoveredMinion `gorm:"type:jsonb;serializer:json"`
	// Hosts are the recaps of a playbook, host by host, once it finished.
	Hosts []HostRecap `gorm:"type:jsonb;serializer:json"`
	// Message explains why the run as a whole failed, or what it waits for before it runs.
	Message string `gorm:"type:text;not null;default:''"`
	// NotificationError tells why nobody was told about the result.
	NotificationError string `gorm:"type:text;not null;default:''"`
	// Heartbeat moves on while a server works on a run without a job ID.
	Heartbeat  time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
	Deadline   time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
	CreatedAt  time.Time  `gorm:"type:timestamp with time zone;not null;default:now();index"`
	FinishedAt *time.Time `gorm:"type:timestamp with time zone"`
}

func (JobRun) TableName() string {
	return "job_runs"
}

// RunStep is a step of a rollout as it runs, with the surveys answered.
type RunStep struct {
	// JobID is the saved job that the step runs.
	JobID    uint         `json:"job_id,omitempty" example:"3"`
	Name     string       `json:"name" example:"Update web servers"`
	Command  JobCommand   `json:"command"`
	Playbook *PlaybookJob `json:"playbook"`
	// Accepts are the questions that values of earlier steps can answer.
	Accepts []SurveyQuestion `json:"accepts,omitempty"`
	// After and Any are the conditions of the step, as in RolloutStep.
	After []StepAfter `json:"after"`
	Any   bool        `json:"any"`
	// Wait is how many minutes pass after the steps before.
	Wait int `json:"wait" example:"30"`
	// Approval tells that someone has to let the step start.
	Approval bool `json:"approval"`
	// ApprovalByOther tells that whoever started the rollout can't do that, as in RolloutStep.
	ApprovalByOther bool `json:"approval_by_other,omitempty"`
	// ApprovalTimeout is how many minutes it waits for that, as in RolloutStep.
	ApprovalTimeout int `json:"approval_timeout,omitempty" example:"240"`
	// TimeLimit is how many minutes the step may take.
	TimeLimit int `json:"time_limit" example:"60"`
}

// Approval tells who let a rollout go on with a step, counted from 0.
type Approval struct {
	Step int       `json:"step"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// Asked tells since when a step waits for an approval, or waited for it.
type Asked struct {
	Step int       `json:"step"`
	At   time.Time `json:"at"`
}

// What a playbook run did about a minion that didn't answer.
const (
	// RecoveredByRestart means that the minion answers since salt-ssh restarted it.
	RecoveredByRestart = "restart"
	// RecoveredBySSH means that Ansible connects to the minion with SSH.
	RecoveredBySSH = "ssh"
)

// RecoveredMinion is a minion that didn't answer, but that a playbook runs on all the same.
type RecoveredMinion struct {
	Minion string `json:"minion" example:"web2"`
	How    string `json:"how" example:"ssh" enums:"restart,ssh"`
	// Message tells why Ansible uses SSH, such as why the minion can't be restarted.
	Message string `json:"message" example:"The minion did not answer."`
}

// RunProblem is what went wrong on a minion.
type RunProblem struct {
	Minion  string `json:"minion" example:"web1"`
	Message string `json:"message" example:"The minion did not answer."`
}
