// Package studio manages human acceptance records for the issue workflow.
package studio

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Ready uses the same predicate as the database guard on manual and bulk moves.
// Caller has acquired the issue lock.
func Ready(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT studio_plan_ready(i) FROM issue i WHERE i.id=$1", id).Scan(&ok)
	return ok, err
}
