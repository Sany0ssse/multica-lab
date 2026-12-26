package researchbrief

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func start(t *testing.T, mode string) State {
	t.Helper()
	s, err := New(mode, "  Improve indexing time  ")
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "collect" || s.Round != "A" || s.Revision != 0 || s.Brief != "Improve indexing time" || s.Entries == nil {
		t.Fatalf("unexpected start: %+v", s)
	}
	return s
}

func submit(t *testing.T, s *State, e Entry) {
	t.Helper()
	rev := s.Revision
	if err := s.Submit(e); err != nil {
		t.Fatalf("%s/%s failed at %d: %v", e.Kind, e.Round, rev, err)
	}
	if s.Revision != rev+1 || len(s.Entries) != s.Revision {
		t.Fatalf("revision and history out of sync at %d", rev)
	}
}

func reject(t *testing.T, s *State, e Entry) {
	t.Helper()
	before, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Submit(e); err == nil {
		t.Fatalf("accepted invalid %q by %q at revision %d", e.Kind, e.Author, s.Revision)
	}
	after, err := json.Marshal(s)
	if err != nil || string(before) != string(after) {
		t.Fatalf("rejected action changed state at revision %d: %v", s.Revision, err)
	}
}

func contribution(round string, n int) Entry {
	return Entry{Kind: "collect", Round: round, Author: fmt.Sprintf("Agent %d", n),
		Text: fmt.Sprintf("isolated note %s%d", round, n), Evidence: "observation from raw input"}
}

func TestAssignmentPreservesEvidenceWithoutLeakingCollection(t *testing.T) {
	s := start(t, "full")
	e := contribution("A", 1)
	e.Evidence = strings.Repeat("x", 1300) + "-end-of-evidence"
	submit(t, &s, e)
	e.Author = "Agent 2"
	reject(t, &s, e)
	if strings.Contains(s.Assignment("en"), "-end-of-evidence") {
		t.Fatal("isolated assignment leaked findings")
	}
	submit(t, &s, contribution("A", 2))
	submit(t, &s, contribution("A", 3))
	if !strings.Contains(s.Assignment("en"), "-end-of-evidence") || strings.Contains(s.Prompt("en"), "-end-of-evidence") {
		t.Fatal("automatic synthesis needs full input, manual prompt needs excerpts")
	}
}

func synthesis(round string) Entry {
	e := Entry{Kind: "synthesize", Round: round, Author: "Agent 1",
		Text: "Method " + round + "\nFindings", Evidence: "benchmark " + round}
	if round != "A" {
		e.Evidence = "+A " + e.Evidence
	}
	return e
}

func decision(choice string) Entry {
	return Entry{Kind: "decide", Author: "Chair", Text: "exact proposal with source",
		Evidence: "selection rationale and comparison", Choice: choice}
}

func review(kind, reviewer, verdict string) Entry {
	return Entry{Kind: kind, Author: reviewer, Text: "findings from " + kind,
		Evidence: "counterexample from " + kind, Verdict: verdict}
}

func toDecision(t *testing.T, mode string) State {
	t.Helper()
	s := start(t, mode)
	letters, count := "AB", 1
	if mode == "full" {
		letters, count = "ABCDEF", 3
	}
	isolated := s.Prompt("en")
	for _, letter := range letters {
		round := string(letter)
		for i := 1; i <= count; i++ {
			if s.Status != "collect" || s.Round != round || s.Prompt("en") != isolated {
				t.Fatalf("expected isolated collection %s/%d at %d", round, i, s.Revision)
			}
			e := contribution(round, i)
			if mode == "full" {
				e.Author = fmt.Sprintf("Agent %s%d", round, i)
			}
			submit(t, &s, e)
		}
		prompt := s.Prompt("uk-UA")
		if s.Status != "synthesize" || s.Round != round || strings.Contains(prompt, "Agent") {
			t.Fatalf("invalid synthesis %s", round)
		}
		for i := 1; i <= count; i++ {
			if !strings.Contains(prompt, contribution(round, i).Text) {
				t.Errorf("missing contribution %d in %s", i, round)
			}
		}
		if round != "A" && (!strings.Contains(prompt, "benchmark A") || strings.Contains(prompt, "isolated note A1")) {
			t.Fatalf("incorrect prior material passed to lead %s", round)
		}
		e := synthesis(round)
		if mode == "full" {
			e.Author = "Synthesis lead"
		}
		if round == "F" {
			e.Evidence = "-E benchmark F"
		}
		submit(t, &s, e)
	}
	if s.Status != "decide" || s.Round != "" || s.Revision != len(letters)*(count+1) {
		t.Fatal("expected a decision after all syntheses")
	}
	for _, letter := range letters {
		if !strings.Contains(s.Prompt("en"), "benchmark "+string(letter)) {
			t.Fatalf("missing alternative %c", letter)
		}
	}
	return s
}

func TestCompleteResearch(t *testing.T) {
	for _, mode := range []string{"quick", "full"} {
		t.Run(mode, func(t *testing.T) {
			s := toDecision(t, mode)
			submit(t, &s, decision("S"))
			if s.Status != "verify" {
				t.Fatalf("got %s, expected verify", s.Status)
			}
			for _, lang := range []string{"uk", "en"} {
				p := s.Prompt(lang)
				if !strings.Contains(p, s.Brief) || !strings.Contains(p, "exact proposal") {
					t.Fatalf("proposal or issue missing in %s", lang)
				}
				for _, hidden := range []string{"selection rationale", "benchmark", "isolated note", "Chair", "Agent 1"} {
					if strings.Contains(p, hidden) {
						t.Errorf("first review disclosed %q", hidden)
					}
				}
			}
			submit(t, &s, review("verify", "Reviewer", "accept"))
			if s.Status != "audit" {
				t.Fatalf("got %s, expected audit", s.Status)
			}
			p := s.Prompt("en")
			for _, want := range []string{"benchmark A", "benchmark B", "Decision S", "selection rationale", "findings from verify"} {
				if !strings.Contains(p, want) {
					t.Errorf("missing %q during audit", want)
				}
			}
			submit(t, &s, review("audit", "reviewer", "accept"))
			if s.Status != "approved" || s.Prompt("en") != "" {
				t.Fatal("expected a closed, approved brief")
			}
			reject(t, &s, decision("B"))
		})
	}
}

func TestSubmissionValidation(t *testing.T) {
	for _, input := range [][2]string{{"other", "x"}, {"quick", "  "}, {"full", "\x00"}, {"quick", strings.Repeat("ж", 8001)}} {
		if _, err := New(input[0], input[1]); err == nil {
			t.Error("accepted invalid mode or brief")
		}
	}
	s := start(t, "full")
	base := contribution("A", 1)
	for _, mutate := range []func(*Entry){
		func(e *Entry) { e.Kind = "decide" },
		func(e *Entry) { e.Round = "B" },
		func(e *Entry) { e.Text = "" },
		func(e *Entry) { e.Text = "bad\x00input" },
		func(e *Entry) { e.Text = "\xff" },
		func(e *Entry) { e.Text = strings.Repeat("x", 8001) },
		func(e *Entry) { e.Author = "  " },
		func(e *Entry) { e.Author = "Agent\n1" },
		func(e *Entry) { e.Author = "Agent\u200b1" },
		func(e *Entry) { e.Author = strings.Repeat("Ж", 81) },
		func(e *Entry) { e.Evidence = " \t\n " },
		func(e *Entry) { e.Evidence = "\u200b\u0300" },
		func(e *Entry) { e.Evidence = strings.Repeat("x", 4001) },
		func(e *Entry) { e.Choice = "A" },
		func(e *Entry) { e.Verdict = "accept" },
	} {
		e := base
		mutate(&e)
		reject(t, &s, e)
	}
	submit(t, &s, base)
	copy := base
	copy.Author = "  aGENT  1  "
	reject(t, &s, copy)
	submit(t, &s, contribution("A", 2))
	reject(t, &s, synthesis("A"))
	submit(t, &s, contribution("A", 3))
	reject(t, &s, contribution("A", 4))
	reject(t, &s, synthesis("A"))
	lead := synthesis("A")
	lead.Author = "Independent lead"
	submit(t, &s, lead)
	reject(t, &s, contribution("B", 1))
	next := contribution("B", 2)
	next.Author = "independent LEAD"
	reject(t, &s, next)
}

func TestFullDecisionAndReviewNeedSeparateAuthors(t *testing.T) {
	s := toDecision(t, "full")
	e := decision("A")
	for _, name := range []string{"agent A1", "Agent F3", "Synthesis lead"} {
		e.Author = name
		reject(t, &s, e)
	}
	submit(t, &s, decision("A"))
	reject(t, &s, review("verify", "Agent D2", "accept"))
	reject(t, &s, review("verify", "Synthesis lead", "accept"))
}

func TestLegacyStudyPreservesArchive(t *testing.T) {
	s := start(t, "full")
	s.Flow = &Flow{ContributorIDs: []string{"one", "two", "three"}}
	if s.Prompt("en") != "" || s.Assignment("uk") != "" {
		t.Fatal("legacy study still produced input")
	}
	reject(t, &s, contribution("A", 1))
}

func TestPriorClaimAndDistinctMechanism(t *testing.T) {
	s := start(t, "quick")
	submit(t, &s, contribution("A", 1))
	submit(t, &s, synthesis("A"))
	submit(t, &s, contribution("B", 1))
	duplicate := synthesis("B")
	duplicate.Text = "metHod   a\r\nDifferent wording"
	reject(t, &s, duplicate)
	duplicate.Text = "\u200b\nMissing method"
	reject(t, &s, duplicate)
	for _, invalid := range []string{"claim", "+B result", "+C result", "!A claim", "+A ", "+Aclaim", "+a result", "+A \u200b"} {
		e := synthesis("B")
		e.Evidence = invalid
		reject(t, &s, e)
	}
	e := synthesis("B")
	e.Text = "Alternative method"
	e.Evidence = "-A timed out twice"
	submit(t, &s, e)
	for _, choice := range []string{"", "AB", "C", "s", "Z"} {
		reject(t, &s, decision(choice))
	}
	submit(t, &s, decision("A"))
}

func TestFreshReviewAndCorrection(t *testing.T) {
	s := toDecision(t, "quick")
	submit(t, &s, decision("B"))
	for _, reviewer := range []string{"chair", "AGENT   1"} {
		reject(t, &s, review("verify", reviewer, "accept"))
	}
	reject(t, &s, review("audit", "Independent", "accept"))
	reject(t, &s, review("verify", "Independent", "pass"))
	submit(t, &s, review("verify", "Independent", "accept"))
	reject(t, &s, review("audit", "Other", "accept"))
	submit(t, &s, review("audit", "Independent", "revise"))
	if s.Status != "decide" || !strings.Contains(s.Prompt("en"), "counterexample from audit") {
		t.Fatal("correction must include the objection")
	}
	reject(t, &s, decision("B"))
	fixed := decision("B")
	fixed.Text = "changed proposal"
	submit(t, &s, fixed)
	reject(t, &s, review("verify", "Independent", "accept"))
	if p := s.Prompt("uk"); !strings.Contains(p, fixed.Text) || strings.Contains(p, "counterexample from audit") {
		t.Fatal("revised proposal was not isolated")
	}
	submit(t, &s, review("verify", "Fresh", "accept"))
	if p := s.Prompt("en"); !strings.Contains(p, "counterexample from audit") || strings.Contains(p, "exact proposal with source") {
		t.Fatal("audit must include earlier objections and the current proposal only")
	}
	submit(t, &s, review("audit", "Fresh", "accept"))
	if s.Status != "approved" || s.Revision != 10 || s.Entries[6].Verdict != "revise" {
		t.Fatal("corrected research lost its history")
	}
}

func TestSecondRejectionClosesResearch(t *testing.T) {
	s := toDecision(t, "quick")
	submit(t, &s, decision("A"))
	submit(t, &s, review("verify", "Review 1", "revise"))
	submit(t, &s, decision("B"))
	submit(t, &s, review("verify", "Review 2", "revise"))
	if s.Status != "unresolved" || s.Prompt("uk") != "" {
		t.Fatal("second rejection must close research without approval")
	}
	reject(t, &s, decision("S"))
}

func TestPersistedHistoryAndPromptLimits(t *testing.T) {
	var empty State
	reject(t, &empty, contribution("A", 1))
	s := start(t, "quick")
	if s.Prompt("uk") == s.Prompt("en") || s.Prompt("unknown") != s.Prompt("en") {
		t.Fatal("unexpected locale resolution")
	}
	e := contribution("A", 1)
	e.Author = strings.Repeat("Ї", 80)
	e.Text = strings.Repeat("Ї", 8000)
	e.Evidence = strings.Repeat("Є", 4000)
	submit(t, &s, e)
	p := s.Prompt("uk")
	if !utf8.ValidString(p) || !strings.Contains(p, " […]") || strings.Contains(p, e.Evidence) {
		t.Fatal("long context must be bounded and marked without breaking UTF-8")
	}
	wire, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(wire, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Prompt("uk") != p {
		t.Fatal("round trip changed the assignment")
	}
	e = synthesis("A")
	e.Author = s.Entries[0].Author
	submit(t, &restored, e)
	restored.Status = "audit"
	reject(t, &restored, review("audit", e.Author, "accept"))
	if restored.Prompt("en") != "" {
		t.Fatal("tampered stage should produce no assignment")
	}
	s.Revision++
	reject(t, &s, e)
	s.Revision--
	s.Entries[0].Kind = "audit"
	reject(t, &s, e)
}
