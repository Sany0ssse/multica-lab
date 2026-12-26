package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/qualityci"
	"github.com/multica-ai/multica/server/internal/researchbrief"
)

type Criterion struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Result   string `json:"result"`
	Evidence string `json:"evidence"`
	Scope    string `json:"scope"`
	At       string `json:"at"`
}
type Lesson struct {
	ProjectID string `json:"project_id"`
	ID        string `json:"id"`
	Text      string `json:"text"`
	Evidence  string `json:"evidence"`
	Approved  bool   `json:"approved"`
}
type Reference struct {
	Lesson
	IssueID string `json:"issue_id"`
	Number  int32  `json:"number"`
	Title   string `json:"title"`
}
type State struct {
	Interface *InterfaceCheck      `json:"interface,omitempty"`
	Pipeline  *Delivery            `json:"pipeline,omitempty"`
	Criteria  []Criterion          `json:"criteria"`
	Lessons   []Lesson             `json:"lessons"`
	Research  *researchbrief.State `json:"research"`
}
type View struct {
	InterfaceAvailable bool `json:"interface_available"`
	CanManageLessons   bool `json:"can_manage_lessons"`
	project            pgtype.UUID
	State
	Version int64            `json:"version"`
	Scope   string           `json:"scope"`
	Ready   bool             `json:"ready"`
	CI      qualityci.Report `json:"ci"`
	Prompt  string           `json:"prompt"`
	Library []Reference      `json:"library"`
}
type Command struct {
	OperatorID string              `json:"-"`
	ExecutorID string              `json:"executor_id"`
	ReviewerID string              `json:"reviewer_id"`
	FixerID    string              `json:"fixer_id"`
	Version    int64               `json:"version"`
	Scope      string              `json:"scope"`
	Action     string              `json:"action"`
	Mode       string              `json:"mode"`
	Brief      string              `json:"brief"`
	Entry      researchbrief.Entry `json:"entry"`
	ID         string              `json:"id"`
	Text       string              `json:"text"`
	Result     string              `json:"result"`
	Evidence   string              `json:"evidence"`
}

var ErrConflict = errors.New("the issue or evidence changed, reload to review the current revision")
var ErrInput = errors.New("invalid request")

func check(s string, max int) bool {
	return s != "" && !strings.ContainsRune(s, 0) && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max
}
func (v *View) apply(c Command) error {
	c.Text = strings.TrimSpace(c.Text)
	c.Evidence = strings.TrimSpace(c.Evidence)
	switch c.Action {
	case "interface_run", "interface_disable", "interface_cancel":
		return v.interfaceAction(c)
	case "add":
		if len(v.Criteria) >= 32 || !check(c.Text, 500) {
			return errors.New("use up to 32 criteria of 1–500 characters")
		}
		for _, item := range v.Criteria {
			if strings.EqualFold(item.Text, c.Text) {
				return errors.New("this criterion already exists")
			}
		}
		v.Criteria = append(v.Criteria, Criterion{ID: uuid.NewString(), Text: c.Text, Result: "open"})
	case "evaluate", "remove":
		for i, item := range v.Criteria {
			if item.ID != c.ID {
				continue
			}
			if c.Action == "remove" {
				v.Criteria = append(v.Criteria[:i], v.Criteria[i+1:]...)
				return nil
			}
			if (c.Result != "pass" && c.Result != "fail") || !check(c.Evidence, 2000) {
				return errors.New("provide a pass or fail verdict and evidence of 1–2000 characters")
			}
			item.Scope = v.Scope
			item.At = time.Now().UTC().Format(time.RFC3339)
			item.Result = c.Result
			item.Evidence = c.Evidence
			v.Criteria[i] = item
			return nil
		}
		return errors.New("criterion not found")
	case "propose", "approve", "forget":
		return v.curate(c)
	case "start":
		if v.Research != nil {
			return errors.New("a research session is already running")
		}
		s, err := researchbrief.New(c.Mode, c.Brief)
		if err != nil {
			return err
		}
		v.Research = &s
	case "submit":
		if v.Research == nil {
			return errors.New("start research first")
		}
		if f := v.Research.Flow; f != nil && f.Status != "cancelled" {
			if f.Status != "waiting_decision" || c.Entry.Kind != "decide" || f.OperatorID != c.OperatorID || f.Scope != v.Scope {
				return errors.New("the running study manages this step")
			}
		}
		return v.Research.Submit(c.Entry)
	case "reset":
		if v.Research == nil {
			return errors.New("no research to reset")
		}
		if f := v.Research.Flow; f != nil && f.Status != "cancelled" && f.Status != "completed" && f.Status != "complete" {
			return errors.New("cancel the study before resetting")
		}
		v.Research = nil
	default:
		return errors.New("unknown action")
	}
	return nil
}

// Separate the row lock from the read. A concurrent writer may have committed
// a new version while we waited for the issue row.
func Lock(ctx context.Context, tx pgx.Tx, ws, id pgtype.UUID) (View, error) {
	var one int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM issue WHERE id=$1 AND workspace_id=$2 FOR NO KEY UPDATE", id, ws).Scan(&one); err != nil {
		return View{}, err
	}
	return read(ctx, tx, ws, id)
}

func read(ctx context.Context, tx pgx.Tx, ws, id pgtype.UUID) (View, error) {
	v := View{State: State{Criteria: []Criterion{}, Lessons: []Lesson{}}, Library: []Reference{}}
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT studio_scope(i), i.project_id, COALESCE(s.version,0),s.data
 FROM issue i LEFT JOIN issue_studio s ON s.issue_id=i.id AND s.workspace_id=i.workspace_id
 WHERE i.id=$1 AND i.workspace_id=$2`, id, ws).Scan(&v.Scope, &v.project, &v.Version, &raw)
	if err == nil && raw != nil {
		err = json.Unmarshal(raw, &v.State)
	}
	if err == nil {
		// Drop project-bound material at a project boundary, even before an edit.
		visible := v.Lessons[:0]
		for _, l := range v.Lessons {
			if v.project.Valid && l.ProjectID == v.project.String() {
				visible = append(visible, l)
			}
		}
		v.Lessons = visible
	}
	return v, err
}

func Save(ctx context.Context, tx pgx.Tx, ws, id pgtype.UUID, v *View) error {
	data, err := json.Marshal(v.State)
	if err != nil {
		return err
	}
	cmd, err := tx.Exec(ctx, `INSERT INTO issue_studio(issue_id,workspace_id,version,data)
   VALUES($1,$2,$3,$4) ON CONFLICT(issue_id) DO UPDATE SET data=excluded.data,version=excluded.version,updated_at=now()
   WHERE issue_studio.workspace_id=excluded.workspace_id AND issue_studio.version=excluded.version-1`, id, ws, v.Version+1, data)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() != 1 {
		return ErrConflict
	}
	v.Version++
	return nil
}

func Load(ctx context.Context, tx pgx.Tx, ws, id pgtype.UUID, locale string, c *Command) (View, error) {
	var v View
	var err error
	if c != nil {
		v, err = Lock(ctx, tx, ws, id)
		if err != nil {
			return v, err
		}
		if c.Version != v.Version || c.Scope != v.Scope {
			return v, ErrConflict
		}
		if err = v.apply(*c); err != nil {
			return v, fmt.Errorf("%w: %s", ErrInput, err)
		}
		if err = Save(ctx, tx, ws, id, &v); err != nil {
			return v, err
		}
	} else {
		v, err = read(ctx, tx, ws, id)
		if err != nil {
			return v, err
		}
	}
	if v.Ready, err = Ready(ctx, tx, id); err != nil {
		return v, err
	}
	if v.CI, err = qualityci.Read(ctx, tx, ws, id); err != nil {
		return v, err
	}
	if v.Research != nil {
		v.Prompt = v.Research.Prompt(locale)
	}
	err = v.library(ctx, tx, ws, id)
	return v, err
}
