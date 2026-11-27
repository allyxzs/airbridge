// Package services implements the community services that stay available
// without external internet: messages, announcements, directory and queues.
package services

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/allyxzs/airbridge/backend/internal/database"
)

var ErrNotFound = errors.New("not found")

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// --- Community messages ---

// Message is one local community message.
type Message struct {
	ID        string `json:"id"`
	Channel   string `json:"channel"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	Hidden    bool   `json:"hidden"`
	CreatedAt string `json:"created_at"`
}

// PostMessage stores a message in a channel.
func PostMessage(ctx context.Context, db *sql.DB, channel, author, body string) (Message, error) {
	if channel == "" || author == "" || body == "" || len(body) > 4000 {
		return Message{}, errors.New("channel, author and body (<=4000 chars) are required")
	}
	m := Message{ID: newID(), Channel: channel, Author: author, Body: body, CreatedAt: database.Now()}
	_, err := db.ExecContext(ctx, `INSERT INTO messages(id,channel,author,body,hidden,created_at) VALUES(?,?,?,?,0,?)`,
		m.ID, m.Channel, m.Author, m.Body, m.CreatedAt)
	return m, err
}

// Messages lists channel history (hidden messages only visible to moderators).
func Messages(ctx context.Context, db *sql.DB, channel string, includeHidden bool, limit int) ([]Message, error) {
	q := `SELECT id,channel,author,body,hidden,created_at FROM messages WHERE channel=?`
	if !includeHidden {
		q += ` AND hidden=0`
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	rows, err := db.QueryContext(ctx, q, channel, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var hidden int
		if err := rows.Scan(&m.ID, &m.Channel, &m.Author, &m.Body, &hidden, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Hidden = hidden == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMessageHidden moderates a message.
func SetMessageHidden(ctx context.Context, db *sql.DB, id string, hidden bool) error {
	v := 0
	if hidden {
		v = 1
	}
	res, err := db.ExecContext(ctx, "UPDATE messages SET hidden=? WHERE id=?", v, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Announcements ---

// Announcement is an administrative/community notice.
type Announcement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Priority  int    `json:"priority"`
	Category  string `json:"category"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

// PublishAnnouncement stores a notice.
func PublishAnnouncement(ctx context.Context, db *sql.DB, a Announcement) (Announcement, error) {
	if a.Title == "" || a.Body == "" || len(a.Title) > 200 || len(a.Body) > 8000 {
		return Announcement{}, errors.New("title and body are required (title<=200, body<=8000)")
	}
	a.ID = newID()
	a.CreatedAt = database.Now()
	_, err := db.ExecContext(ctx, `INSERT INTO announcements(id,title,body,priority,category,created_by,created_at) VALUES(?,?,?,?,?,?,?)`,
		a.ID, a.Title, a.Body, a.Priority, a.Category, a.CreatedBy, a.CreatedAt)
	return a, err
}

// Announcements lists notices, highest priority first.
func Announcements(ctx context.Context, db *sql.DB, limit int) ([]Announcement, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,title,body,priority,category,COALESCE(created_by,''),created_at FROM announcements ORDER BY priority DESC, created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(&a.ID, &a.Title, &a.Body, &a.Priority, &a.Category, &a.CreatedBy, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Service directory ---

// DirectoryEntry describes a local service.
type DirectoryEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Category string `json:"category"`
	NodeID   string `json:"node_id"`
	Status   string `json:"status"`
	Details  string `json:"details"`
	Updated  string `json:"updated_at"`
}

// UpsertService registers or updates a directory entry.
func UpsertService(ctx context.Context, db *sql.DB, e DirectoryEntry) (DirectoryEntry, error) {
	if e.Name == "" || len(e.Name) > 200 {
		return DirectoryEntry{}, errors.New("name is required (<=200 chars)")
	}
	e.ID = newID()
	e.Updated = database.Now()
	_, err := db.ExecContext(ctx, `INSERT INTO service_directory(id,name,address,category,node_id,status,details,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		e.ID, e.Name, e.Address, e.Category, e.NodeID, e.Status, e.Details, e.Updated)
	return e, err
}

// Services lists directory entries with optional category filter.
func Services(ctx context.Context, db *sql.DB, category string) ([]DirectoryEntry, error) {
	q := `SELECT id,name,COALESCE(address,''),COALESCE(category,''),COALESCE(node_id,''),COALESCE(status,'available'),COALESCE(details,''),updated_at FROM service_directory`
	args := []any{}
	if category != "" {
		q += ` WHERE category=?`
		args = append(args, category)
	}
	q += ` ORDER BY name LIMIT 500`
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DirectoryEntry{}
	for rows.Next() {
		var e DirectoryEntry
		if err := rows.Scan(&e.ID, &e.Name, &e.Address, &e.Category, &e.NodeID, &e.Status, &e.Details, &e.Updated); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- Community queues ---

// Queue is a local attendance queue.
type Queue struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// Ticket is one issued queue ticket.
type Ticket struct {
	ID       string `json:"id"`
	QueueID  string `json:"queue_id"`
	Number   int    `json:"number"`
	Status   string `json:"status"`
	IssuedTo string `json:"issued_to"`
	Created  string `json:"created_at"`
	Called   string `json:"called_at"`
	Done     string `json:"done_at"`
}

// CreateQueue starts a new attendance queue.
func CreateQueue(ctx context.Context, db *sql.DB, name string) (Queue, error) {
	if name == "" || len(name) > 200 {
		return Queue{}, errors.New("queue name is required (<=200)")
	}
	q := Queue{ID: newID(), Name: name, CreatedAt: database.Now()}
	_, err := db.ExecContext(ctx, `INSERT INTO service_queues(id,name,created_at) VALUES(?,?,?)`, q.ID, q.Name, q.CreatedAt)
	return q, err
}

// Queues lists queues.
func Queues(ctx context.Context, db *sql.DB) ([]Queue, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,name,created_at FROM service_queues ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Queue{}
	for rows.Next() {
		var q Queue
		if err := rows.Scan(&q.ID, &q.Name, &q.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// IssueTicket hands the next sequential number in a queue.
func IssueTicket(ctx context.Context, db *sql.DB, queueID, issuedTo string) (Ticket, error) {
	var number int
	err := db.QueryRowContext(ctx, `SELECT COALESCE(max(number),0)+1 FROM queue_tickets WHERE queue_id=?`, queueID).Scan(&number)
	if err != nil {
		return Ticket{}, err
	}
	t := Ticket{ID: newID(), QueueID: queueID, Number: number, Status: "waiting", IssuedTo: issuedTo, Created: database.Now()}
	_, err = db.ExecContext(ctx, `INSERT INTO queue_tickets(id,queue_id,number,status,issued_to,created_at) VALUES(?,?,?,?,?,?)`,
		t.ID, t.QueueID, t.Number, t.Status, t.IssuedTo, t.Created)
	return t, err
}

// CallTicket marks the next waiting ticket as being served.
func CallTicket(ctx context.Context, db *sql.DB, queueID string) (Ticket, error) {
	var t Ticket
	var called sql.NullString
	err := db.QueryRowContext(ctx, `SELECT id,number,status,COALESCE(issued_to,''),created_at FROM queue_tickets
		WHERE queue_id=? AND status='waiting' ORDER BY number LIMIT 1`, queueID).Scan(&t.ID, &t.Number, &t.Status, &t.IssuedTo, &t.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	if err != nil {
		return Ticket{}, err
	}
	now := database.Now()
	if _, err := db.ExecContext(ctx, `UPDATE queue_tickets SET status='called', called_at=? WHERE id=?`, now, t.ID); err != nil {
		return Ticket{}, err
	}
	t.Status = "called"
	t.Called = now
	_ = called
	return t, nil
}

// Tickets lists the state of a queue.
func Tickets(ctx context.Context, db *sql.DB, queueID string) ([]Ticket, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,queue_id,number,status,COALESCE(issued_to,''),created_at,COALESCE(called_at,''),COALESCE(done_at,'') FROM queue_tickets WHERE queue_id=? ORDER BY number`, queueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ticket{}
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.ID, &t.QueueID, &t.Number, &t.Status, &t.IssuedTo, &t.Created, &t.Called, &t.Done); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
