package outbox

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

func Enqueue(ctx context.Context, tx pgx.Tx, to, subject, body string) error {
	_, err := tx.Exec(ctx, "INSERT INTO mail_queue(recipient,subject,body) VALUES($1,$2,$3)", to, strings.NewReplacer("\r", " ", "\n", " ").Replace(subject), body)
	return err
}
