package studio

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// The command accepts no URLs, programs, screenshots or verdicts.
// Only the local browser worker can supply evidence.
type BrowserProbe struct {
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Actions    int      `json:"actions"`
	Assertions int      `json:"assertions"`
	Errors     int      `json:"errors"`
	Overflow   int      `json:"overflow"`
	Violations int      `json:"violations"`
	Difference *float64 `json:"difference,omitempty"`
	Tolerance  float64  `json:"tolerance"`
	Frames     int      `json:"frames"`
	Changes    int      `json:"changes"`
	Duration   int      `json:"duration"`
	Motion     string   `json:"motion"`
	Reduced    string   `json:"reduced"`
	Images     [][]byte `json:"images"`
}

type InterfaceCheck struct {
	Status     string         `json:"status"`
	RunID      string         `json:"run_id,omitempty"`
	OperatorID string         `json:"operator_id,omitempty"`
	Scope      string         `json:"scope,omitempty"`
	Head       string         `json:"head,omitempty"`
	Reason     string         `json:"reason,omitempty"`
	Updated    time.Time      `json:"updated"`
	Probes     []BrowserProbe `json:"probes,omitempty"`
}

func (v *View) QueueInterface(operator string) {
	v.Interface = &InterfaceCheck{RunID: uuid.NewString(), Scope: v.Scope, Status: "queued", OperatorID: operator, Updated: time.Now().UTC()}
}

func (v *View) interfaceAction(c Command) error {
	if v.Pipeline.Active() {
		return errors.New("stop delivery before changing browser checks")
	}
	check := v.Interface
	active := check != nil && (check.Status == "queued" || check.Status == "running")
	switch c.Action {
	case "interface_run":
		if active {
			return errors.New("browser checks already running")
		}
		v.QueueInterface(c.OperatorID)
	case "interface_cancel":
		if !active {
			return errors.New("no browser checks running")
		}
		check.Status = "cancelled"
		check.Updated = time.Now().UTC()
	case "interface_disable":
		if active || check == nil {
			return errors.New("cancel browser checks before removing them")
		}
		v.Interface = nil
	}
	return nil
}

// Delivery waits for observed results. Restarting or repairing a delivery
// resets the previous run even if a linked commit was reused.
func (v *View) BrowserStep(head string, available bool) (wait, changed bool) {
	c := v.Interface
	if c == nil {
		return false, false
	}
	switch {
	case !available:
		v.Pipeline.Handoff("Browser plan unavailable. Ask the operator to stage the build.")
	case c.Status == "waiting":
		v.QueueInterface(v.Pipeline.OperatorID)
	case c.Scope != v.Scope:
		v.Pipeline.Handoff("Browser checks belong to a different revision.")
	case c.Status == "running" || c.Status == "queued":
		return true, false
	case c.Status == "passed" && head != "" && c.Head == head && len(c.Probes) >= 2:
		return false, false
	default:
		v.Pipeline.Handoff("Browser checks did not confirm this commit. Inspect the captured results.")
	}
	return true, true
}
