package studyflow

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/multica-ai/multica/server/internal/researchbrief"
)

func fixture(t *testing.T, mode string, manual bool) *researchbrief.State {
	t.Helper()
	s, err := researchbrief.New(mode, "Evaluate an index for a synthetic event table")
	if err != nil {
		t.Fatal(err)
	}
	p := Plan{ContributorIDs: []string{uuid.NewString()}, ReviewerID: uuid.NewString(), FallbackReviewerID: uuid.NewString()}
	if mode == "full" {
		for range 17 {
			p.ContributorIDs = append(p.ContributorIDs, uuid.NewString())
		}
		p.SynthesisAgentID = uuid.NewString()
	}
	if !manual {
		p.DecisionAgentID = p.ContributorIDs[0]
		if mode == "full" {
			p.DecisionAgentID = uuid.NewString()
		}
	}
	if err = Start(&s, p, uuid.NewString(), "uk", "seed-scope"); err != nil {
		t.Fatal(err)
	}
	return &s
}

func restart(t *testing.T, s *researchbrief.State) *researchbrief.State {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored researchbrief.State
	if err = json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	return &restored
}

func answer(t *testing.T, s *researchbrief.State, verdict string) {
	t.Helper()
	turn, err := Next(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(turn.Prompt, "об’єкт JSON") || strings.Contains(turn.Prompt, turn.AgentID) {
		t.Fatal("missing instructions or agent ID exposed")
	}
	reply := map[string]string{"text": fmt.Sprintf("secret-input-%d", s.Revision), "evidence": "verified with fixture"}
	switch s.Status {
	case "collect":
		if strings.Contains(turn.Prompt, "secret-input-") || strings.Contains(turn.Prompt, "mechanism-") {
			t.Fatal("another proposal entered a clean turn")
		}
	case "synthesize":
		if !strings.Contains(turn.Prompt, "secret-input-") {
			t.Fatal("synthesis missing inputs")
		}
		reply["text"] = "mechanism-" + s.Round
		if s.Round != "A" {
			reply["evidence"] = "+A original verified"
		}
	case "decide":
		reply["choice"] = "S"
		reply["evidence"] = "comparison-rationale"
		reply["text"] = fmt.Sprintf("exact-proposal-%d", s.Revision)
	case "verify":
		if !strings.Contains(turn.Prompt, "exact-proposal-") || strings.Contains(turn.Prompt, "comparison-rationale") || strings.Contains(turn.Prompt, "mechanism-") {
			t.Fatal("reviewer was not blinded")
		}
		reply["verdict"] = verdict
	case "audit":
		if !strings.Contains(turn.Prompt, "comparison-rationale") || !strings.Contains(turn.Prompt, "mechanism-") {
			t.Fatal("audit missing alternatives")
		}
		reply["verdict"] = verdict
	default:
		t.Fatal(s.Status)
	}
	b, _ := json.Marshal(reply)
	taskID := uuid.NewString()
	if err = Bind(s, taskID); err != nil {
		t.Fatal(err)
	}
	*s = *restart(t, s)
	if err = Complete(s, taskID, turn.AgentID, string(b)); err != nil {
		t.Fatal(err)
	}
	if s.Flow.Status == "failed" {
		t.Fatal(s.Flow.Error)
	}
}

func TestFullIsolatedCycleAndCorrection(t *testing.T) {
	for _, verdict := range []string{"accept", "revise"} {
		t.Run(verdict, func(t *testing.T) {
			s := fixture(t, "full", false)
			seen := map[string]bool{}
			for _, round := range "ABCDEF" {
				for range 3 {
					turn, err := Next(s)
					if err != nil || s.Round != string(round) || seen[turn.AgentID] || s.Flow.ContributorIDs[len(seen)] != turn.AgentID {
						t.Fatal("investigator reused", err)
					}
					seen[turn.AgentID] = true
					answer(t, s, "")
				}
				turn, err := Next(s)
				if err != nil || seen[turn.AgentID] || turn.AgentID != s.Flow.SynthesisAgentID || s.Status != "synthesize" {
					t.Fatal("invalid lead", err)
				}
				answer(t, s, "")
			}
			for _, reviewer := range []string{s.Flow.ReviewerID, s.Flow.FallbackReviewerID} {
				lead, err := Next(s)
				if err != nil || len(seen) != 18 || lead.AgentID != s.Flow.DecisionAgentID || seen[lead.AgentID] || seen[reviewer] {
					t.Fatal("invalid full roster", err)
				}
				answer(t, s, "")
				for _, step := range []string{"verify", "audit"} {
					turn, err := Next(s)
					if err != nil || turn.AgentID != reviewer || s.Status != step {
						t.Fatal("wrong reviewer", err)
					}
					decision := "accept"
					if step == "audit" {
						decision = "revise"
						if reviewer == s.Flow.FallbackReviewerID {
							decision = verdict
						}
					}
					answer(t, s, decision)
				}
			}
			want := "approved"
			if verdict == "revise" {
				want = "unresolved"
			}
			if s.Status != want || s.Flow.Status != "completed" || s.Flow.Steps != 30 || len(s.Entries) != 30 || s.Flow.TaskID != "" || Active(s) {
				t.Fatalf("invalid terminal state %s / %+v", s.Status, s.Flow)
			}
		})
	}
}

func TestFullPlanRejectsCrossTeamAndRoleReuse(t *testing.T) {
	for _, replace := range []func(p *Plan){
		func(p *Plan) { p.ContributorIDs[17] = p.ContributorIDs[0] },
		func(p *Plan) { p.ContributorIDs = p.ContributorIDs[:3] },
		func(p *Plan) { p.SynthesisAgentID = "" },
		func(p *Plan) { p.SynthesisAgentID = p.ContributorIDs[1] },
		func(p *Plan) { p.DecisionAgentID = p.ContributorIDs[2] },
		func(p *Plan) { p.ReviewerID = p.ContributorIDs[14] },
		func(p *Plan) { p.FallbackReviewerID = p.ContributorIDs[17] },
		func(p *Plan) { p.ReviewerID = p.SynthesisAgentID },
		func(p *Plan) { p.DecisionAgentID = p.SynthesisAgentID },
	} {
		f := fixture(t, "full", false).Flow
		p := Plan{ContributorIDs: f.ContributorIDs, SynthesisAgentID: f.SynthesisAgentID, DecisionAgentID: f.DecisionAgentID, ReviewerID: f.ReviewerID, FallbackReviewerID: f.FallbackReviewerID}
		replace(&p)
		if _, err := p.Participants("full"); err == nil {
			t.Fatal("invalid plan accepted")
		}
	}
}

func TestOldPlansCanOnlyBeStopped(t *testing.T) {
	for _, status := range []string{"running", "paused", "failed", "waiting_decision"} {
		s := fixture(t, "full", true)
		id := uuid.NewString()
		if err := Bind(s, id); err != nil {
			t.Fatal(err)
		}
		s.Flow.ContributorIDs = s.Flow.ContributorIDs[:3]
		s.Flow.SynthesisAgentID = ""
		s.Flow.Status = status
		s = restart(t, s)
		for _, action := range []string{"advance", "pause", "resume", "retry"} {
			if Control(s, action) == nil {
				t.Fatalf("legacy plan allowed %s", action)
			}
		}
		if _, err := Next(s); err == nil {
			t.Fatal("unsafe legacy turn")
		}
		if Complete(s, id, s.Flow.ContributorIDs[0], `{"text":"a","evidence":"b"}`) == nil {
			t.Fatal("accepted old task")
		}
		Settle(s)
		if status == "running" && (s.Flow.Status != "failed" || s.Flow.CanRetry || s.Flow.TaskID != "") {
			t.Fatal("did not retire old plan")
		}
		if Control(s, "cancel") != nil || s.Revision != 0 || s.Flow.Steps != 1 {
			t.Fatal("could not retire previous plan safely")
		}
	}
}

func TestHumanDecisionAndMissingReviewer(t *testing.T) {
	s := fixture(t, "quick", true)
	s.Flow.FallbackReviewerID = ""
	for range 4 {
		answer(t, s, "")
	}
	if Active(s) || s.Flow.Status != "waiting_decision" {
		t.Fatal("missing operator gate")
	}
	decide := func() {
		e := researchbrief.Entry{Author: "Human", Kind: "decide", Choice: "A", Text: fmt.Sprintf("exact-proposal-%d", s.Revision), Evidence: "comparison-rationale"}
		if err := s.Submit(e); err != nil {
			t.Fatal(err)
		}
		if !Active(s) {
			t.Fatal("worker will not pick up a manual choice")
		}
		Settle(s)
	}
	decide()
	answer(t, s, "revise")
	decide()
	if s.Flow.Status != "failed" || s.Flow.CanRetry || Control(s, "cancel") != nil || s.Flow.Status != "cancelled" {
		t.Fatal("missing fallback should require manual review")
	}
	if err := s.Submit(researchbrief.Entry{Kind: "verify", Author: "New human", Text: "manual check", Evidence: "fixture", Verdict: "accept"}); err != nil {
		t.Fatal(err)
	}
}

func TestReplayAndRetryBound(t *testing.T) {
	s := fixture(t, "quick", false)
	turn, _ := Next(s)
	for attempt := 0; attempt <= maxRetries; attempt++ {
		id := uuid.NewString()
		if err := Bind(s, id); err != nil {
			t.Fatal(err)
		}
		if Bind(s, uuid.NewString()) == nil || Complete(s, id, uuid.NewString(), "") == nil || Complete(s, uuid.NewString(), turn.AgentID, "") == nil {
			t.Fatal("accepted duplicate or stale task")
		}
		if Control(s, "pause") != nil || Complete(s, id, turn.AgentID, "") == nil || Control(s, "resume") != nil {
			t.Fatal("pause did not preserve the pending task")
		}
		if err := Complete(s, id, turn.AgentID, `{"text":"answer","evidence":"source","author":"forged"}`); err != nil {
			t.Fatal(err)
		}
		if s.Flow.Status != "failed" || s.Revision != 0 || s.Flow.TaskID != "" {
			t.Fatal("invalid answer accepted")
		}
		err := Control(s, "retry")
		if (err == nil) != (attempt < maxRetries) {
			t.Fatal("retry budget incorrect")
		}
	}
	if s.Flow.CanRetry || Control(s, "cancel") != nil || Control(s, "resume") == nil {
		t.Fatal("cancellation or bounded retry broken")
	}
}

func TestInvalidPlansAndAmbiguousPayloads(t *testing.T) {
	id := uuid.NewString()
	for _, p := range []Plan{
		{}, {ContributorIDs: []string{id}, ReviewerID: id}, {ContributorIDs: []string{id}, ReviewerID: uuid.NewString(), FallbackReviewerID: id},
		{ContributorIDs: []string{uuid.NewString()}, ReviewerID: id, DecisionAgentID: id}, {ContributorIDs: []string{uuid.Nil.String()}, ReviewerID: id},
	} {
		if _, err := p.Participants("quick"); err == nil {
			t.Fatal("accepted invalid agent selection")
		}
	}
	for _, bad := range []string{
		"not JSON", `{"text":"a","text":"b","evidence":"test"}`, `{"text":"a","evidence":null}`, `{"text":"a","evidence":"test"}[]`,
		`{"text":"a","evidence":"test","choice":"A"}`, `{"text":1,"evidence":"test"}`, `{"TEXT":"a","evidence":"text"}`, strings.Repeat("x", 100000),
	} {
		if _, err := decode(bad, "collect"); err == nil {
			t.Fatal("ambiguous response accepted")
		}
	}
}
