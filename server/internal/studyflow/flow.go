// Package studyflow advances a persisted research log one authorized turn at a
// time. Queue I/O and cursor updates share the caller's transaction.
package studyflow

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/multica-ai/multica/server/internal/researchbrief"
)

type Plan struct {
	ContributorIDs     []string `json:"contributor_ids"`
	SynthesisAgentID   string   `json:"synthesis_agent_id,omitempty"`
	ReviewerID         string   `json:"reviewer_id"`
	FallbackReviewerID string   `json:"fallback_reviewer_id,omitempty"`
	DecisionAgentID    string   `json:"decision_agent_id,omitempty"`
}

const maxRetries = 2

func validID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && s == id.String()
}

// Participants validates the entire roster before the first task. Full plans
// store six consecutive triples in A–F order. Only Quick shares roles.
func (p Plan) Participants(mode string) ([]string, error) {
	count := 18
	if mode == "quick" {
		count = 1
	}
	if (mode != "full" && mode != "quick") || len(p.ContributorIDs) != count {
		return nil, fmt.Errorf("select %d distinct investigators for this mode", count)
	}
	ids := slices.Clone(p.ContributorIDs)
	if mode == "full" {
		ids = append(ids, p.SynthesisAgentID)
	} else if p.SynthesisAgentID != "" {
		return nil, errors.New("quick research uses its investigator for synthesis")
	}
	if p.DecisionAgentID != "" && (mode == "full" || !slices.Contains(ids, p.DecisionAgentID)) {
		ids = append(ids, p.DecisionAgentID)
	}
	ids = append(ids, p.ReviewerID)
	if p.FallbackReviewerID != "" {
		ids = append(ids, p.FallbackReviewerID)
	}
	for i, id := range ids {
		if !validID(id) || slices.Contains(ids[:i], id) {
			return nil, errors.New("select distinct investigators and separate agents for synthesis, decision and review")
		}
	}
	return ids, nil
}

func Start(s *researchbrief.State, p Plan, operatorID, locale, scope string) error {
	if s.Flow != nil || s.Revision != 0 || s.Status != "collect" || s.Round != "A" || s.Prompt(locale) == "" {
		return errors.New("start automation on a new, empty research brief")
	}
	if !validID(operatorID) || scope == "" {
		return errors.New("missing operator or issue scope")
	}
	if _, err := p.Participants(s.Mode); err != nil {
		return err
	}
	if strings.EqualFold(locale, "uk") {
		locale = "uk"
	} else {
		locale = "en"
	}
	s.Flow = &researchbrief.Flow{OperatorID: operatorID, Scope: scope, Locale: locale, Status: "running",
		ContributorIDs: slices.Clone(p.ContributorIDs), SynthesisAgentID: p.SynthesisAgentID, ReviewerID: p.ReviewerID,
		FallbackReviewerID: p.FallbackReviewerID, DecisionAgentID: p.DecisionAgentID}
	return nil
}

// Control never creates or repeats a task. A paused flow retains its one
// in-flight task, even if it completes while the operator is away.
func Control(s *researchbrief.State, action string) error {
	f := s.Flow
	if f == nil {
		return errors.New("automation has not started")
	}
	if s.LegacyFlow() && action != "cancel" {
		return errors.New("stop this older plan and start a new study with 18 investigators")
	}
	switch {
	case action == "pause" && f.Status == "running":
		f.Status = "paused"
	case action == "resume" && f.Status == "paused":
		f.Status = "running"
	case action == "retry" && f.Status == "failed" && f.CanRetry && f.Retries < maxRetries && f.TaskID == "":
		f.Retries++
		f.Status, f.Error, f.CanRetry = "running", "", false
	case action == "cancel" && (f.Status == "running" || f.Status == "paused" || f.Status == "failed" || f.Status == "waiting_decision"):
		f.Status, f.TaskID, f.Error, f.CanRetry = "cancelled", "", "", false
	case action == "advance" && Active(s):
	default:
		return errors.New("this action is not available at the current step")
	}
	return nil
}

func Active(s *researchbrief.State) bool {
	return s != nil && s.Flow != nil && (s.Flow.Status == "running" || (s.Flow.Status == "waiting_decision" && s.Status == "verify"))
}

func Fail(s *researchbrief.State, reason string, retryable bool) {
	f := s.Flow
	f.Status, f.TaskID, f.Error = "failed", "", reason
	f.CanRetry = retryable && f.Retries < maxRetries
}

// Settle also handles a decision submitted through the manual endpoint.
func Settle(s *researchbrief.State) {
	if !Active(s) {
		return
	}
	if s.LegacyFlow() {
		Fail(s, "This older plan is read-only. Stop automation and start a new study with 18 investigators.", false)
		return
	}
	if s.Flow.TaskID != "" {
		return
	}
	f := s.Flow
	switch {
	case s.Status == "approved" || s.Status == "unresolved":
		f.Status = "completed"
	case s.Status == "decide" && f.DecisionAgentID == "":
		f.Status = "waiting_decision"
	case (s.Status == "verify" || s.Status == "audit") && revised(s) && f.FallbackReviewerID == "":
		Fail(s, "A fresh reviewer is required after correction. Cancel automation to continue manually.", false)
	default:
		f.Status = "running"
	}
}

func revised(s *researchbrief.State) bool {
	for _, e := range s.Entries {
		if e.Verdict == "revise" {
			return true
		}
	}
	return false
}

type Turn struct {
	AgentID string
	Author  string
	Prompt  string
}

// Next reconstructs the exact same assignment after a process restart. Agent
// labels are server-issued and stable across turns, regardless of agent renames.
func Next(s *researchbrief.State) (Turn, error) {
	if !Active(s) || s.Flow.Status != "running" {
		return Turn{}, errors.New("no automated step available")
	}
	f := s.Flow
	p := Plan{ContributorIDs: f.ContributorIDs, SynthesisAgentID: f.SynthesisAgentID, ReviewerID: f.ReviewerID, FallbackReviewerID: f.FallbackReviewerID, DecisionAgentID: f.DecisionAgentID}
	if _, err := p.Participants(s.Mode); err != nil {
		return Turn{}, err
	}
	prompt := s.Assignment(f.Locale)
	if prompt == "" {
		return Turn{}, errors.New("invalid or completed research history")
	}
	var id, label string
	slot := 0
	switch s.Status {
	case "collect", "synthesize":
		if s.Status == "synthesize" && s.Mode == "full" {
			id, label = f.SynthesisAgentID, "Synthesis lead"
			break
		}
		if s.Status == "collect" {
			for _, e := range s.Entries {
				if e.Round == s.Round && e.Kind == "collect" {
					slot++
				}
			}
		}
		index := slot
		if s.Mode == "full" {
			index += 3 * int(s.Round[0]-'A')
		}
		if index >= len(f.ContributorIDs) {
			return Turn{}, errors.New("no investigator available for this step")
		}
		id = f.ContributorIDs[index]
		label = fmt.Sprintf("Investigator %d", index+1)
	case "decide":
		id, label = f.DecisionAgentID, "Decision lead"
		if i := slices.Index(f.ContributorIDs, id); i >= 0 {
			label = fmt.Sprintf("Investigator %d", i+1)
		}
	case "verify", "audit":
		id, label = f.ReviewerID, "Reviewer 1"
		if revised(s) {
			id, label = f.FallbackReviewerID, "Reviewer 2"
		}
	}
	if id == "" {
		return Turn{}, errors.New("no participant configured for this step")
	}
	return Turn{id, label, prompt + instructions(s, slot)}, nil
}

// Bind seals one queue ID to one revision. It is called before the enqueue
// transaction commits, so a failed insert or save never leaves a live cursor.
func Bind(s *researchbrief.State, taskID string) error {
	if !Active(s) || s.LegacyFlow() || s.Flow.Status != "running" || s.Flow.TaskID != "" || !validID(taskID) {
		return errors.New("cannot bind this task")
	}
	f := s.Flow
	// Six teams of four turns, two decisions with two checks, two retries.
	limit := 30 + maxRetries
	if s.Mode == "quick" {
		limit = 10 + maxRetries
	}
	if f.Steps >= limit {
		return errors.New("automated turn limit reached")
	}
	f.TaskID, f.TaskRevision = taskID, s.Revision
	f.Steps++
	return nil
}

// Complete does not trust agent-provided identity, step, round or task ID.
// Unrelated or stale callbacks have no side effects.
func Complete(s *researchbrief.State, taskID, agentID, output string) error {
	if !Active(s) || s.Flow.Status != "running" || taskID == "" || taskID != s.Flow.TaskID || s.Revision != s.Flow.TaskRevision {
		return errors.New("unexpected or stale research task")
	}
	t, err := Next(s)
	if err != nil || t.AgentID != agentID {
		return errors.New("task does not belong to this participant")
	}
	e, err := decode(output, s.Status)
	if err == nil {
		e.Author, e.Kind, e.Round = t.Author, s.Status, s.Round
		err = s.Submit(e)
	}
	if err != nil {
		Fail(s, err.Error(), true)
		return nil
	}
	s.Flow.TaskID = ""
	Settle(s)
	return nil
}
