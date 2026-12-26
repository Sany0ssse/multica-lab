package teaminsights

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Transactions use local shadow tables with real column types. No existing
// data is read, written or depended upon (including the blocker graph).
func TestRead(t *testing.T) {
	url := os.Getenv("TEAM_INSIGHTS_TEST_DB")
	if url == "" {
		t.Skip("set TEAM_INSIGHTS_TEST_DB to a migrated test database")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, table := range []string{"workspace", "member", "user", "project", "project_member", "issue", "issue_status", "agent", "squad", "activity_log", "comment", "effective_issue_blocker"} {
		name := pgx.Identifier{table}.Sanitize()
		if _, err := tx.Exec(ctx, "CREATE TEMP TABLE "+name+" AS SELECT * FROM public."+name+" WITH NO DATA"); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, `
  INSERT INTO workspace(id,issue_prefix) VALUES ('00000000-0000-0000-0000-000000000001','LAB');
  INSERT INTO member(workspace_id,user_id,role) SELECT id,'00000000-0000-0000-0000-000000000002','owner' FROM workspace;
  INSERT INTO "user"(id,name) SELECT user_id,'Operator' FROM member;
  INSERT INTO agent(id,workspace_id,name,kind) SELECT user_id,workspace_id,'Muted','user' FROM member;
  INSERT INTO project(id,workspace_id,visibility,title)
    SELECT '00000000-0000-0000-0000-000000000003',id,'private','Secret board' FROM workspace;
  INSERT INTO issue_status(workspace_id,key,category) SELECT id,'released','done' FROM workspace;
  INSERT INTO issue(id,workspace_id,number,title,assignee_type,assignee_id,status,created_at,status_changed_at,project_id)
    SELECT gen_random_uuid(),workspace_id,n,CASE n WHEN 3 THEN 'Private item' ELSE 'Visible' END,
      CASE n WHEN 2 THEN 'agent' ELSE 'member' END,user_id,
      CASE n WHEN 1 THEN 'released' ELSE 'todo' END,'2026-03-24','2026-03-25',
      CASE n WHEN 3 THEN (SELECT id FROM project) END
    FROM member CROSS JOIN generate_series(1,4) n;
  INSERT INTO issue(id,workspace_id,number,title,status,created_at)
    VALUES (gen_random_uuid(),gen_random_uuid(),99,'Foreign','todo','2026-03-27');
  INSERT INTO effective_issue_blocker(workspace_id,issue_id,blocker_issue_id)
    SELECT a.workspace_id,a.id,b.id FROM issue a CROSS JOIN issue b WHERE a.number=2 AND b.number!=2;
  INSERT INTO activity_log(workspace_id,issue_id,actor_id,actor_type,created_at,action,details)
    SELECT workspace_id,id,assignee_id,assignee_type,'2026-03-29 21:30Z','status_changed','{"to":"released"}'
    FROM issue WHERE number IN(1,2,3);
  INSERT INTO comment(workspace_id,issue_id,author_id,author_type,type,created_at,deleted_at)
    SELECT workspace_id,id,assignee_id,'member','comment','2026-03-30 10:30Z',CASE WHEN n=2 THEN now() END
    FROM issue CROSS JOIN generate_series(1,2) n WHERE number=1;
 `)
	if err != nil {
		t.Fatal(err)
	}
	var scope Scope
	if err := tx.QueryRow(ctx, "SELECT workspace_id,user_id FROM member").Scan(&scope.Workspace, &scope.Viewer); err != nil {
		t.Fatal(err)
	}
	scope.Restricted = []string{scope.Viewer.String()}
	window := Window{From: "2026-03-30", To: "2026-03-30", Previous: "2026-03-29", Today: "2026-03-30", Timezone: "Europe/Kyiv"}
	data, err := Read(ctx, tx, scope, window)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(data)
	for _, secret := range []string{"Private item", "Secret board", "Foreign", "Muted", "agent:", "LAB-3", "LAB-99"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("exposed %s", secret)
		}
	}
	var issues []struct {
		Identifier, Worker, Completed string
		Blockers                      []string
	}
	if err := json.Unmarshal(data.Issues, &issues); err != nil || len(issues) != 3 || issues[0].Completed != window.To || issues[1].Worker != "other" || strings.Join(issues[1].Blockers, ",") != "LAB-4" {
		t.Fatalf("evidence: %s %v", data.Issues, err)
	}
	var activity []struct {
		Count, Comments int
		Day             string
	}
	if err := json.Unmarshal(data.Events, &activity); err != nil || len(activity) != 1 || activity[0].Count != 2 || activity[0].Comments != 1 || activity[0].Day != window.To {
		t.Fatalf("events: %s %v", data.Events, err)
	}
	var private pgtype.UUID
	if err := tx.QueryRow(ctx, "SELECT id FROM project").Scan(&private); err != nil {
		t.Fatal(err)
	}
	scope.Project = private
	if _, err := Read(ctx, tx, scope, window); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("private project: %v", err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO project_member(project_id,user_id,workspace_id) SELECT p.id,m.user_id,m.workspace_id FROM member m JOIN project p ON p.workspace_id=m.workspace_id"); err != nil {
		t.Fatal(err)
	}
	data, err = Read(ctx, tx, scope, window)
	if err != nil || !strings.Contains(string(data.Issues), "Private item") || strings.Contains(string(data.Issues), "LAB-1") {
		t.Fatalf("member view: %v %s", err, data.Issues)
	}
	scope.Hidden = []pgtype.UUID{private}
	if _, err := Read(ctx, tx, scope, window); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("hidden project: %v", err)
	}
	scope.Project = pgtype.UUID{}
	if _, err = tx.Exec(ctx, "UPDATE member SET role='guest'"); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(ctx, tx, scope, window); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("guest: %v", err)
	}
}
