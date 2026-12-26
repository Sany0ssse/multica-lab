package studio

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
)

func key(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }

// A rule belongs to its source issue and its original project. Approval
// exposes a reference. Only an explicit import creates an acceptance check.
func (v *View) curate(c Command) error {
	if !v.project.Valid {
		return errors.New("choose a project before sharing lessons")
	}
	if c.Action == "propose" {
		if len(v.Lessons) >= 24 || !check(c.Text, 500) || !check(c.Evidence, 2000) {
			return errors.New("provide a rule and supporting evidence, up to 24 rules per issue")
		}
		for _, l := range v.Lessons {
			if key(l.Text) == key(c.Text) {
				return errors.New("this rule already exists")
			}
		}
		v.Lessons = append(v.Lessons, Lesson{ID: uuid.NewString(), ProjectID: v.project.String(), Text: c.Text, Evidence: c.Evidence})
		return nil
	}
	for i, l := range v.Lessons {
		if l.ID != c.ID || l.ProjectID != v.project.String() {
			continue
		}
		if c.Action == "forget" {
			v.Lessons = append(v.Lessons[:i], v.Lessons[i+1:]...)
		} else {
			v.Lessons[i].Approved = true
		}
		return nil
	}
	return errors.New("unknown project rule")
}

func (v *View) library(ctx context.Context, tx pgx.Tx, ws, id pgtype.UUID) error {
	if !v.project.Valid {
		return nil
	}
	rows, err := tx.Query(ctx, `WITH available AS (
 SELECT i.id,i.number,i.title,s.updated_at,l,
 row_number() OVER (PARTITION BY lower(regexp_replace(btrim(l->>'text'),'[[:space:]]+',' ','g')) ORDER BY s.updated_at DESC, i.id,l->>'id') AS pos
 FROM issue_studio s JOIN issue i ON i.id=s.issue_id AND i.workspace_id=s.workspace_id
 CROSS JOIN LATERAL jsonb_array_elements(s.data->'lessons') l
 WHERE s.workspace_id=$1 AND i.id<>$2 AND i.project_id=$3
 AND s.data @> '{"lessons":[{"approved":true}]}' AND l->>'approved'='true' AND l->>'project_id'=i.project_id::text)
 SELECT id::text,number,title,l->>'id',l->>'text',l->>'evidence' FROM available WHERE pos=1
 ORDER BY updated_at DESC,id,l->>'id' LIMIT 20`, ws, id, v.project)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r Reference
		if err := rows.Scan(&r.IssueID, &r.Number, &r.Title, &r.ID, &r.Text, &r.Evidence); err != nil {
			return err
		}
		r.ProjectID = v.project.String()
		r.Approved = true
		v.Library = append(v.Library, r)
	}
	return rows.Err()
}
