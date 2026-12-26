// Package researchbrief coordinates research on one issue.
// It validates the protocol and attribution labels. The people reviewing the
// evidence remain responsible for its accuracy and for actual independence.
package researchbrief

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// State is an append-only record. Revision counts accepted submissions.
type State struct {
	Mode     string  `json:"mode"`
	Brief    string  `json:"brief"`
	Entries  []Entry `json:"entries"`
	Status   string  `json:"status"`
	Round    string  `json:"round"`
	Revision int     `json:"revision"`
	Flow     *Flow   `json:"flow,omitempty"`
}

// Flow is a resumable cursor stored with the submission log. Only the server
// writes it. TaskID refers to the single outstanding private chat turn.
type Flow struct {
	Status             string   `json:"status"`
	OperatorID         string   `json:"operator_id"`
	ContributorIDs     []string `json:"contributor_ids"`
	SynthesisAgentID   string   `json:"synthesis_agent_id,omitempty"`
	ReviewerID         string   `json:"reviewer_id"`
	FallbackReviewerID string   `json:"fallback_reviewer_id,omitempty"`
	DecisionAgentID    string   `json:"decision_agent_id,omitempty"`
	TaskID             string   `json:"task_id,omitempty"`
	TaskRevision       int      `json:"task_revision"`
	Steps              int      `json:"steps"`
	Retries            int      `json:"retries"`
	CanRetry           bool     `json:"can_retry"`
	Error              string   `json:"error,omitempty"`
	Locale             string   `json:"locale"`
	Scope              string   `json:"scope"`
}

// Entry.Kind and Entry.Round must match the current Status and Round.
// A decision's Text is the exact proposal, separate from its comparative
// Evidence, so the first review can be blinded to the selection rationale.
type Entry struct {
	Kind     string `json:"kind"`
	Round    string `json:"round"`
	Author   string `json:"author"`
	Text     string `json:"text"`
	Evidence string `json:"evidence"`
	Choice   string `json:"choice"`
	Verdict  string `json:"verdict"`
}

// New starts with an isolated submission for approach A.
func New(mode, brief string) (State, error) {
	if mode != "quick" && mode != "full" {
		return State{}, errors.New("choose quick or full research")
	}
	brief = strings.TrimSpace(brief)
	if err := validateText("brief", brief, 8000); err != nil {
		return State{}, err
	}
	return State{Mode: mode, Brief: brief, Entries: []Entry{}, Status: "collect", Round: "A"}, nil
}

func validateText(field, value string, max int) error {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > max || !hasContent(value) {
		return fmt.Errorf("%s must contain 1 to %d characters", field, max)
	}
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return fmt.Errorf("%s contains an unsupported control character", field)
		}
	}
	return nil
}

// Zero-width formatting characters by themselves are not evidence.
func hasContent(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsMark(r)
	}) >= 0
}

func (s State) rounds() string {
	if s.Mode == "quick" {
		return "AB"
	}
	return "ABCDEF"
}

func (s State) contributors() int {
	if s.Mode == "quick" {
		return 1
	}
	return 3
}

// Replay the bounded history to protect the stage gates after a JSON round trip.
// This also gives Submit a detached copy, including the backing array.
func (s State) replay() (State, error) {
	// Older automatic studies reused the same three agents in every round.
	// Keep the journal readable, but never reinterpret it as an isolated plan.
	if s.LegacyFlow() {
		return State{}, errors.New("this older research plan is read-only. Start a new study with 18 investigators")
	}
	current, err := New(s.Mode, s.Brief)
	if err != nil {
		return State{}, err
	}
	if s.Revision != len(s.Entries) {
		return State{}, errors.New("research revision does not match the submission history")
	}
	for i, entry := range s.Entries {
		if err := current.appendEntry(entry); err != nil {
			return State{}, fmt.Errorf("invalid research submission %d: %w", i+1, err)
		}
	}
	if current.Status != s.Status || current.Round != s.Round {
		return State{}, errors.New("research step does not match the submission history")
	}
	current.Flow = s.Flow
	return current, nil
}

func (s State) LegacyFlow() bool {
	return s.Mode == "full" && s.Flow != nil && len(s.Flow.ContributorIDs) == 3
}

// Submit advances exactly one step or leaves the entire state unchanged.
func (s *State) Submit(e Entry) error {
	next, err := s.replay()
	if err != nil {
		return err
	}
	if err := next.appendEntry(e); err != nil {
		return err
	}
	*s = next
	return nil
}

func (s *State) appendEntry(e Entry) error {
	if s.Status == "approved" || s.Status == "unresolved" {
		return errors.New("this research is closed")
	}
	if e.Kind != s.Status || e.Round != s.Round {
		return errors.New("submit only for the current step and approach")
	}
	e.Author = strings.TrimSpace(e.Author)
	e.Text = strings.TrimSpace(e.Text)
	e.Evidence = strings.TrimSpace(e.Evidence)
	if err := validateText("author", e.Author, 80); err != nil {
		return err
	}
	if strings.IndexFunc(e.Author, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return errors.New("use a visible, single-line author label")
	}
	if err := validateText("text", e.Text, 8000); err != nil {
		return err
	}
	if err := validateText("evidence", e.Evidence, 4000); err != nil {
		return err
	}
	if e.Kind != "decide" && e.Choice != "" {
		return errors.New("only a decision can specify a choice")
	}
	if e.Kind != "verify" && e.Kind != "audit" && e.Verdict != "" {
		return errors.New("only a review can specify a verdict")
	}
	if s.Mode == "full" {
		for _, prior := range s.Entries {
			// A lead can synthesize several rounds and a decision-maker may
			// address corrections. Investigators cannot take a second role.
			if same(prior.Author, e.Author) && (e.Kind == "collect" || prior.Kind == "collect" ||
				(e.Kind == "decide" && prior.Kind != "decide")) {
				return errors.New("use a new investigator for each contribution and separate authors for synthesis, decision and review")
			}
		}
	}
	switch e.Kind {
	case "collect":
		count := 1
		for _, prior := range s.Entries {
			if prior.Round == e.Round {
				if same(prior.Author, e.Author) {
					return errors.New("use a different contributor for each independent submission in this approach")
				}
				if same(prior.Text, e.Text) && same(prior.Evidence, e.Evidence) {
					return errors.New("submit independent findings instead of a duplicate contribution")
				}
				count++
			}
		}
		if count == s.contributors() {
			s.Status = "synthesize"
		}
	case "synthesize":
		if err := s.checkSynthesis(e); err != nil {
			return err
		}
		_, remaining, _ := strings.Cut(s.rounds(), s.Round)
		if remaining == "" {
			s.Status, s.Round = "decide", ""
		} else {
			s.Status, s.Round = "collect", remaining[:1]
		}
	case "decide":
		if len(e.Choice) != 1 || !strings.Contains(s.rounds()+"S", e.Choice) {
			return errors.New("choose a completed approach or S for a combination")
		}
		for _, prior := range s.Entries {
			if prior.Kind == "decide" && prior.Choice == e.Choice && same(prior.Text, e.Text) && same(prior.Evidence, e.Evidence) {
				return errors.New("address the review findings before resubmitting this decision")
			}
		}
		s.Status = "verify"
	case "verify", "audit":
		if err := s.review(e); err != nil {
			return err
		}
	}
	s.Entries = append(s.Entries, e)
	s.Revision++
	return nil
}

func same(left, right string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(left), " "), strings.Join(strings.Fields(right), " "))
}

func mechanism(text string) string {
	if end := strings.IndexAny(text, "\r\n\u2028\u2029"); end >= 0 {
		return text[:end]
	}
	return text
}

func (s State) checkSynthesis(e Entry) error {
	if !hasContent(mechanism(e.Text)) {
		return errors.New("name the mechanism on the first line of the synthesis")
	}
	contributed := false
	for _, prior := range s.Entries {
		if prior.Round == e.Round && same(prior.Author, e.Author) {
			contributed = true
		}
		if prior.Kind == "synthesize" && same(mechanism(prior.Text), mechanism(e.Text)) {
			return errors.New("name a different mechanism on the first line of the synthesis")
		}
	}
	if s.Mode == "quick" && !contributed {
		return errors.New("the synthesis lead must be a contributor to this approach")
	}
	if e.Round != "A" {
		prefix, details, _ := strings.Cut(e.Evidence, " ")
		earlier, _, _ := strings.Cut(s.rounds(), e.Round)
		if len(prefix) != 2 || (prefix[0] != '+' && prefix[0] != '-') ||
			!strings.Contains(earlier, prefix[1:]) || !hasContent(details) {
			return errors.New("start evidence with +A to confirm or -A to refute, using any earlier approach letter, then a space and your evidence")
		}
	}
	return nil
}

func (s *State) review(e Entry) error {
	if e.Verdict != "accept" && e.Verdict != "revise" {
		return errors.New("choose accept or revise for the review")
	}
	alreadyRevised := false
	for _, prior := range s.Entries {
		if e.Kind == "verify" && same(e.Author, prior.Author) {
			return errors.New("choose a fresh reviewer who has not participated in this research")
		}
		if prior.Verdict == "revise" {
			alreadyRevised = true
		}
	}
	if e.Kind == "audit" && !same(s.Entries[len(s.Entries)-1].Author, e.Author) {
		return errors.New("the same reviewer must verify the proposal and audit the reasoning")
	}
	switch {
	case e.Verdict == "revise" && alreadyRevised:
		s.Status = "unresolved"
	case e.Verdict == "revise":
		s.Status = "decide"
	case e.Kind == "verify":
		s.Status = "audit"
	default:
		s.Status = "approved"
	}
	return nil
}
