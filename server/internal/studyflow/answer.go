package studyflow

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/multica-ai/multica/server/internal/researchbrief"
)

func instructions(s *researchbrief.State, slot int) string {
	tr := func(en, uk string) string {
		if s.Flow.Locale == "uk" {
			return uk
		}
		return en
	}
	var b strings.Builder
	if s.Status == "collect" {
		// Different lenses are fixed before any contributions arrive. They never
		// reveal another participant's proposal or the order of earlier decisions.
		approaches := []string{
			tr("simplicity", "простота"), tr("a different data model", "інша модель даних"),
			tr("reordering operations", "зміна послідовності дій"), tr("eliminating a dependency", "усунення залежності"),
			tr("limiting failure impact", "обмеження наслідків помилок"), tr("reversing a key assumption", "перегляд ключового припущення"),
		}
		angles := []string{tr("feasibility", "здійсненність"), tr("counterexamples", "контрприклади"), tr("verification", "перевірка")}
		b.WriteString(tr("\nExplore the whole problem, with particular attention to ", "\nРозглянь задачу повністю, зверни особливу увагу на "))
		b.WriteString(approaches[s.Round[0]-'A'] + ", " + angles[slot] + ".")
	}
	b.WriteString(tr("\nUse only the supplied material. Do not call tools, open other conversations, or delegate. State any missing evidence. Return only one JSON object with nonempty string values, no Markdown. Required keys are ",
		"\nВикористовуй лише наданий матеріал. Не викликай інструменти, не відкривай інші діалоги й не делегуй. Вкажи прогалини в доказах. Поверни лише один об’єкт JSON з непорожніми рядками, без Markdown. Обов’язкові ключі "))
	b.WriteString(`"text", "evidence"`)
	switch s.Status {
	case "decide":
		choices := "A/B/C/D/E/F/S"
		if s.Mode == "quick" {
			choices = "A/B/S"
		}
		b.WriteString(`, "choice" (` + choices + ")")
	case "verify", "audit":
		b.WriteString(`, "verdict" (accept/revise)`)
	}
	return b.String() + "."
}

var errFormat = errors.New("expected a single JSON answer with text, evidence and only the requested fields")

// Use tokens rather than unmarshalling into a struct so duplicate names,
// unexpected case variants, nulls and additional JSON values are rejected too.
func decode(output, kind string) (researchbrief.Entry, error) {
	var e researchbrief.Entry
	if len(output) > 96*1024 || !utf8.ValidString(output) {
		return e, errFormat
	}
	d := json.NewDecoder(strings.NewReader(output))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return e, errFormat
	}
	expected := map[string]*string{"text": &e.Text, "evidence": &e.Evidence}
	switch kind {
	case "decide":
		expected["choice"] = &e.Choice
	case "verify", "audit":
		expected["verdict"] = &e.Verdict
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return e, errFormat
		}
		name, ok := key.(string)
		dst := expected[name]
		if !ok || dst == nil || d.Decode(dst) != nil || *dst == "" {
			return e, errFormat
		}
		delete(expected, name)
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') || len(expected) > 0 {
		return e, errFormat
	}
	if _, err := d.Token(); err != io.EOF {
		return e, errFormat
	}
	return e, nil
}
