package studio

import "time"

type Delivery struct {
	Stage       string     `json:"stage"`
	ExecutorID  string     `json:"executor_id"`
	ReviewerID  string     `json:"reviewer_id"`
	FixerID     string     `json:"fixer_id"`
	OperatorID  string     `json:"operator_id"`
	TaskID      string     `json:"task_id,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Attempt     int        `json:"attempt"`
	Evidence    string     `json:"evidence,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	WaitSince   *time.Time `json:"wait_since,omitempty"`
	Scope       string     `json:"scope"`
	IssueStatus string     `json:"issue_status"`
	Content     string     `json:"content"`
}

func (d *Delivery) Active() bool {
	if d == nil {
		return false
	}
	switch d.Stage {
	case "execute", "review", "rework", "ci":
		return true
	}
	return false
}
func (d *Delivery) Handoff(reason string) { d.Stage = "needs_human"; d.Reason = reason }
func (v *View) Recheck() {
	if v.Interface != nil {
		v.Interface = &InterfaceCheck{Status: "waiting"}
	}
	for i := range v.Criteria {
		v.Criteria[i].Scope = "recheck"
	}
}
