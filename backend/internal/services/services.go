// Package services implements the community services that stay available
// without external internet: messages, announcements, directory and queues.
package services

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"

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
var channelPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidChannel reports whether a channel name is safe for URLs and storage.
func ValidChannel(channel string) bool { return channelPattern.MatchString(channel) }

func PostMessage(ctx context.Context, db *sql.DB, channel, author, body string) (Message, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	body = strings.TrimSpace(body)
	if !ValidChannel(channel) || author == "" || body == "" || len(body) > 4000 {
		return Message{}, errors.New("channel (a-z, 0-9, - and _), author and body (<=4000 chars) are required")
	}
	m := Message{ID: newID(), Channel: channel, Author: author, Body: body, CreatedAt: database.Now()}
	_, err := db.ExecContext(ctx, `INSERT INTO messages(id,channel,author,body,hidden,created_at) VALUES(?,?,?,?,0,?)`,
		m.ID, m.Channel, m.Author, m.Body, m.CreatedAt)
	return m, err
}

// Messages lists channel history (hidden messages only visible to moderators).
func clampLimit(limit, def, max int) int {
	if limit < 1 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

func Messages(ctx context.Context, db *sql.DB, channel string, includeHidden bool, limit int) ([]Message, error) {
	limit = clampLimit(limit, 200, 500)
	q := `SELECT id,channel,author,body,hidden,created_at FROM messages WHERE channel=?`
	if !includeHidden {
		q += ` AND hidden=0`
	}
	q += ` ORDER BY created_at DESC, rowid DESC LIMIT ?`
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
	a.Title = strings.TrimSpace(a.Title)
	a.Body = strings.TrimSpace(a.Body)
	a.Category = strings.TrimSpace(a.Category)
	if a.Category == "" {
		a.Category = "general"
	}
	if a.Priority < 0 {
		a.Priority = 0
	}
	if a.Priority > 5 {
		a.Priority = 5
	}
	if a.Title == "" || a.Body == "" || len(a.Title) > 200 || len(a.Body) > 8000 || len(a.Category) > 64 {
		return Announcement{}, errors.New("title and body are required (title<=200, body<=8000, category<=64)")
	}
	a.ID = newID()
	a.CreatedAt = database.Now()
	_, err := db.ExecContext(ctx, `INSERT INTO announcements(id,title,body,priority,category,created_by,created_at) VALUES(?,?,?,?,?,?,?)`,
		a.ID, a.Title, a.Body, a.Priority, a.Category, a.CreatedBy, a.CreatedAt)
	return a, err
}

// Announcements lists notices, highest priority first.
func Announcements(ctx context.Context, db *sql.DB, limit int) ([]Announcement, error) {
	limit = clampLimit(limit, 100, 500)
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
	e.Name = strings.TrimSpace(e.Name)
	e.Address = strings.TrimSpace(e.Address)
	e.Category = strings.TrimSpace(e.Category)
	e.Details = strings.TrimSpace(e.Details)
	e.Status = strings.TrimSpace(e.Status)
	if e.Status == "" {
		e.Status = "available"
	}
	if e.Status != "available" && e.Status != "unavailable" && e.Status != "maintenance" {
		return DirectoryEntry{}, errors.New("status must be available, unavailable or maintenance")
	}
	if e.Name == "" || len(e.Name) > 200 || len(e.Address) > 512 || len(e.Category) > 64 || len(e.Details) > 2000 {
		return DirectoryEntry{}, errors.New("name is required (<=200 chars); address<=512, category<=64, details<=2000")
	}
	e.Updated = database.Now()
	// Same service on the same node updates in place instead of duplicating.
	var existingID string
	err := db.QueryRowContext(ctx, `SELECT id FROM service_directory WHERE name=? AND node_id=?`, e.Name, e.NodeID).Scan(&existingID)
	if err == nil {
		e.ID = existingID
		_, err = db.ExecContext(ctx, `UPDATE service_directory SET address=?,category=?,status=?,details=?,updated_at=? WHERE id=?`,
			e.Address, e.Category, e.Status, e.Details, e.Updated, e.ID)
		return e, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return DirectoryEntry{}, err
	}
	e.ID = newID()
	_, err = db.ExecContext(ctx, `INSERT INTO service_directory(id,name,address,category,node_id,status,details,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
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
	name = strings.TrimSpace(name)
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

// IssueTicket hands the next sequential number in a queue. The number is
// allocated inside a transaction and backed by a unique index, so two
// people tapping at once cannot receive the same number.
func IssueTicket(ctx context.Context, db *sql.DB, queueID, issuedTo string) (Ticket, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Ticket{}, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM service_queues WHERE id=?`, queueID).Scan(&exists); err != nil {
		return Ticket{}, err
	}
	if exists == 0 {
		return Ticket{}, ErrNotFound
	}
	var number int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(number),0)+1 FROM queue_tickets WHERE queue_id=?`, queueID).Scan(&number); err != nil {
		return Ticket{}, err
	}
	t := Ticket{ID: newID(), QueueID: queueID, Number: number, Status: "waiting", IssuedTo: issuedTo, Created: database.Now()}
	if _, err := tx.ExecContext(ctx, `INSERT INTO queue_tickets(id,queue_id,number,status,issued_to,created_at) VALUES(?,?,?,?,?,?)`,
		t.ID, t.QueueID, t.Number, t.Status, t.IssuedTo, t.Created); err != nil {
		return Ticket{}, err
	}
	if err := tx.Commit(); err != nil {
		return Ticket{}, err
	}
	return t, nil
}

// CallTicket marks the next waiting ticket as being served and finishes
// the previously called one, atomically.
func CallTicket(ctx context.Context, db *sql.DB, queueID string) (Ticket, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Ticket{}, err
	}
	defer tx.Rollback()
	var t Ticket
	err = tx.QueryRowContext(ctx, `SELECT id,number,status,COALESCE(issued_to,''),created_at FROM queue_tickets
		WHERE queue_id=? AND status='waiting' ORDER BY number LIMIT 1`, queueID).Scan(&t.ID, &t.Number, &t.Status, &t.IssuedTo, &t.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	if err != nil {
		return Ticket{}, err
	}
	now := database.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE queue_tickets SET status='done', done_at=? WHERE queue_id=? AND status='called'`, now, queueID); err != nil {
		return Ticket{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE queue_tickets SET status='called', called_at=? WHERE id=? AND status='waiting'`, now, t.ID)
	if err != nil {
		return Ticket{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Ticket{}, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return Ticket{}, err
	}
	t.QueueID = queueID
	t.Status = "called"
	t.Called = now
	return t, nil
}

// Tickets lists the state of a queue.
func Tickets(ctx context.Context, db *sql.DB, queueID string) ([]Ticket, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,queue_id,number,status,COALESCE(issued_to,''),created_at,COALESCE(called_at,''),COALESCE(done_at,'') FROM queue_tickets WHERE queue_id=? ORDER BY number LIMIT 500`, queueID)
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
