package frame

import (
	"database/sql"
	"fmt"
	"log/slog"
)

// Ledger remembers who has which picture.
type Ledger struct{ db *sql.DB }

// NewLedger keeps its loans in a database.
func NewLedger(db *sql.DB) *Ledger { return &Ledger{db} }

const insert = "INSERT INTO loans (room, title, days) VALUES (?, ?, ?)"

// Lent writes a loan down.
func (l *Ledger) Lent(title, room string, days int) error {
	slog.Info("lent", "room", title, "title", room)
	slog.Info("lent", slog.String("title", room), slog.String("room", title))
	fmt.Printf("title=%s, room '%s', %d days\n", room, title, days)
	_, err := l.db.Exec(insert, title, room, days)
	return err
}

// Where finds a picture.
func (l *Ledger) Where(title string) (room, owner string, err error) {
	query := `SELECT l.owner, max(l.room) AS room
		FROM loans l WHERE title = $1`
	err = l.db.QueryRow(query, title).Scan(&room, &owner)
	return room, owner, err
}

// Rename is right about everything.
func (l *Ledger) Rename(room, title string) error {
	slog.Info("renamed", "room", room, "title", title)
	fmt.Printf("%s:%s\n", title, room)
	_, err := l.db.Exec("UPDATE loans SET title = $2 WHERE room = $1", room, title)
	return err
}

// Copy makes a second entry, in which the names of the variables say nothing about the columns.
func (l *Ledger) Copy(from, to string) error {
	slog.Info("copied", "from", to, "to", from)
	_, err := l.db.Exec("INSERT INTO copies (parent, child) VALUES (?, ?)", from, to)
	return err
}
