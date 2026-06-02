package main

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Table struct {
	ID         int64  `json:"id"`
	Number     string `json:"number"`
	Type       string `json:"type"`
	HourlyRate int64  `json:"hourly_rate"`
	Status     string `json:"status"`
}

type Member struct {
	ID      int64  `json:"id"`
	Nick    string `json:"nick"`
	Phone   string `json:"phone"`
	Balance int64  `json:"balance"`
}

type Session struct {
	ID              int64      `json:"id"`
	TableID         int64      `json:"table_id"`
	MemberID        int64      `json:"member_id"`
	StartTime       time.Time  `json:"-"`
	StartTimeMs     int64      `json:"start_time_ms"`
	EndTime         *time.Time `json:"-"`
	EndTimeMs       *int64     `json:"end_time_ms,omitempty"`
	Fee             *int64     `json:"fee"`
	TableName       string     `json:"table_name"`
	MemberNick      string     `json:"member_nick"`
	StartTimeDisplay string    `json:"start_time"`
	EndTimeDisplay   string    `json:"end_time,omitempty"`
}

type TableUsage struct {
	TableID   int64   `json:"table_id"`
	TableName string  `json:"table_name"`
	Minutes   float64 `json:"minutes"`
}

func parseTime(s string) time.Time {
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02T15:04:05Z07:00", s); err == nil {
		return t.In(time.Local)
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(time.Local)
	}
	return time.Time{}
}

func fillSessionDisplay(s *Session) {
	s.StartTimeMs = s.StartTime.UnixMilli()
	s.StartTimeDisplay = s.StartTime.Format("2006-01-02 15:04:05")
	if s.EndTime != nil {
		ms := s.EndTime.UnixMilli()
		s.EndTimeMs = &ms
		s.EndTimeDisplay = s.EndTime.Format("2006-01-02 15:04:05")
	}
}

var validTableTypes = map[string]bool{
	"中式":  true,
	"斯诺克": true,
	"美式":  true,
}

var validTableStatus = map[string]bool{
	"空闲":   true,
	"使用中": true,
	"维修":   true,
}

func ValidateTableType(t string) bool  { return validTableTypes[t] }
func ValidateTableStatus(s string) bool { return validTableStatus[s] }

func InitDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	if err := createSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func createSchema(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS tables (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		number TEXT NOT NULL UNIQUE,
		type TEXT NOT NULL CHECK(type IN ('中式','斯诺克','美式')),
		hourly_rate INTEGER NOT NULL CHECK(hourly_rate > 0),
		status TEXT NOT NULL DEFAULT '空闲' CHECK(status IN ('空闲','使用中','维修'))
	);
	CREATE TABLE IF NOT EXISTS members (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		nick TEXT NOT NULL,
		phone TEXT NOT NULL UNIQUE,
		balance INTEGER NOT NULL DEFAULT 0 CHECK(balance >= 0)
	);
	CREATE TABLE IF NOT EXISTS sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		table_id INTEGER NOT NULL,
		member_id INTEGER NOT NULL,
		start_time DATETIME NOT NULL DEFAULT (datetime('now','localtime')),
		end_time DATETIME,
		fee INTEGER,
		FOREIGN KEY(table_id) REFERENCES tables(id),
		FOREIGN KEY(member_id) REFERENCES members(id)
	);`
	_, err := db.Exec(schema)
	return err
}

func ListTables(db *sql.DB) ([]Table, error) {
	rows, err := db.Query("SELECT id, number, type, hourly_rate, status FROM tables ORDER BY number")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ts []Table
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.ID, &t.Number, &t.Type, &t.HourlyRate, &t.Status); err != nil {
			return nil, err
		}
		ts = append(ts, t)
	}
	return ts, rows.Err()
}

func CreateTable(db *sql.DB, t *Table) error {
	if !ValidateTableType(t.Type) {
		return fmt.Errorf("无效的球桌类型: %s（可选: 中式,斯诺克,美式）", t.Type)
	}
	res, err := db.Exec("INSERT INTO tables(number, type, hourly_rate, status) VALUES(?,?,?,?)",
		t.Number, t.Type, t.HourlyRate, "空闲")
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	t.Status = "空闲"
	return nil
}

func UpdateTableStatus(db *sql.DB, id int64, status string) error {
	if !ValidateTableStatus(status) {
		return fmt.Errorf("无效的球桌状态: %s（可选: 空闲,使用中,维修）", status)
	}
	_, err := db.Exec("UPDATE tables SET status=? WHERE id=?", status, id)
	return err
}

func UpdateTable(db *sql.DB, t *Table) error {
	if !ValidateTableType(t.Type) {
		return fmt.Errorf("无效的球桌类型: %s（可选: 中式,斯诺克,美式）", t.Type)
	}
	if !ValidateTableStatus(t.Status) {
		return fmt.Errorf("无效的球桌状态: %s（可选: 空闲,使用中,维修）", t.Status)
	}
	_, err := db.Exec("UPDATE tables SET number=?, type=?, hourly_rate=?, status=? WHERE id=?",
		t.Number, t.Type, t.HourlyRate, t.Status, t.ID)
	return err
}

func DeleteTable(db *sql.DB, id int64) error {
	_, err := db.Exec("DELETE FROM tables WHERE id=? AND status='空闲'", id)
	return err
}

func GetTable(db *sql.DB, id int64) (*Table, error) {
	var t Table
	err := db.QueryRow("SELECT id, number, type, hourly_rate, status FROM tables WHERE id=?", id).
		Scan(&t.ID, &t.Number, &t.Type, &t.HourlyRate, &t.Status)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func ListMembers(db *sql.DB) ([]Member, error) {
	rows, err := db.Query("SELECT id, nick, phone, balance FROM members ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ms []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Nick, &m.Phone, &m.Balance); err != nil {
			return nil, err
		}
		ms = append(ms, m)
	}
	return ms, rows.Err()
}

func CreateMember(db *sql.DB, m *Member) error {
	res, err := db.Exec("INSERT INTO members(nick, phone, balance) VALUES(?,?,?)", m.Nick, m.Phone, m.Balance)
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	return nil
}

func UpdateMemberBalance(db *sql.DB, id int64, delta int64) error {
	res, err := db.Exec("UPDATE members SET balance = balance + ? WHERE id=? AND balance + ? >= 0", delta, id, delta)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func GetMember(db *sql.DB, id int64) (*Member, error) {
	var m Member
	err := db.QueryRow("SELECT id, nick, phone, balance FROM members WHERE id=?", id).
		Scan(&m.ID, &m.Nick, &m.Phone, &m.Balance)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func DeleteMember(db *sql.DB, id int64) error {
	_, err := db.Exec("DELETE FROM members WHERE id=?", id)
	return err
}

func StartSession(db *sql.DB, tableID, memberID int64) (*Session, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var status string
	var hourlyRate int64
	err = tx.QueryRow("SELECT status, hourly_rate FROM tables WHERE id=?", tableID).Scan(&status, &hourlyRate)
	if err != nil {
		return nil, err
	}
	if status != "空闲" {
		return nil, ErrTableNotIdle
	}

	var balance int64
	err = tx.QueryRow("SELECT balance FROM members WHERE id=?", memberID).Scan(&balance)
	if err != nil {
		return nil, err
	}
	if balance < hourlyRate {
		return nil, &InsufficientBalanceError{Need: hourlyRate, Have: balance}
	}

	now := time.Now()
	res, err := tx.Exec("INSERT INTO sessions(table_id, member_id, start_time) VALUES(?,?,?)",
		tableID, memberID, now.Format("2006-01-02 15:04:05"))
	if err != nil {
		return nil, err
	}
	sid, _ := res.LastInsertId()

	_, err = tx.Exec("UPDATE tables SET status='使用中' WHERE id=?", tableID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	s := &Session{
		ID:        sid,
		TableID:   tableID,
		MemberID:  memberID,
		StartTime: now,
	}
	fillSessionDisplay(s)
	return s, nil
}

func EndSession(db *sql.DB, sessionID int64) (*Session, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var tableID, memberID int64
	var startStr string
	var endTimeStr sql.NullString
	var fee sql.NullInt64
	err = tx.QueryRow("SELECT table_id, member_id, strftime('%Y-%m-%d %H:%M:%S', start_time), end_time, fee FROM sessions WHERE id=?", sessionID).
		Scan(&tableID, &memberID, &startStr, &endTimeStr, &fee)
	if err != nil {
		return nil, err
	}
	if endTimeStr.Valid {
		return nil, ErrSessionEnded
	}

	startTime := parseTime(startStr)
	endTimeNow := time.Now()
	minutes := endTimeNow.Sub(startTime).Minutes()
	if minutes < 1 {
		minutes = 1
	}

	var hourlyRate int64
	err = tx.QueryRow("SELECT hourly_rate FROM tables WHERE id=?", tableID).Scan(&hourlyRate)
	if err != nil {
		return nil, err
	}

	totalFee := int64(float64(hourlyRate) / 60.0 * minutes)
	if totalFee < 1 {
		totalFee = 1
	}

	res, err := tx.Exec("UPDATE members SET balance = balance - ? WHERE id=? AND balance >= ?", totalFee, memberID, totalFee)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrInsufficientBalance
	}

	_, err = tx.Exec("UPDATE sessions SET end_time=?, fee=? WHERE id=?", endTimeNow.Format("2006-01-02 15:04:05"), totalFee, sessionID)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec("UPDATE tables SET status='空闲' WHERE id=?", tableID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	feeResult := totalFee
	s := &Session{
		ID:        sessionID,
		TableID:   tableID,
		MemberID:  memberID,
		StartTime: startTime,
		EndTime:   &endTimeNow,
		Fee:       &feeResult,
	}
	fillSessionDisplay(s)
	return s, nil
}

func ListActiveSessions(db *sql.DB) ([]Session, error) {
	rows, err := db.Query(`
		SELECT s.id, s.table_id, s.member_id,
		       strftime('%Y-%m-%d %H:%M:%S', s.start_time),
		       t.number, m.nick
		FROM sessions s
		JOIN tables t ON t.id = s.table_id
		JOIN members m ON m.id = s.member_id
		WHERE s.end_time IS NULL
		ORDER BY s.start_time`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ss []Session
	for rows.Next() {
		var s Session
		var startStr string
		if err := rows.Scan(&s.ID, &s.TableID, &s.MemberID, &startStr, &s.TableName, &s.MemberNick); err != nil {
			return nil, err
		}
		s.StartTime = parseTime(startStr)
		fillSessionDisplay(&s)
		ss = append(ss, s)
	}
	return ss, rows.Err()
}

func GetTodayUsage(db *sql.DB) ([]TableUsage, error) {
	today := time.Now().Format("2006-01-02")
	rows, err := db.Query(`
		SELECT t.id, t.number,
		       COALESCE(SUM(
		         CASE WHEN s.end_time IS NOT NULL
		           THEN (julianday(s.end_time) - julianday(s.start_time)) * 1440
		           ELSE (julianday('now','localtime') - julianday(s.start_time)) * 1440
		         END
		       ), 0) AS minutes
		FROM tables t
		LEFT JOIN sessions s ON s.table_id = t.id AND date(s.start_time) = ?
		GROUP BY t.id, t.number
		ORDER BY t.number`, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []TableUsage
	for rows.Next() {
		var u TableUsage
		if err := rows.Scan(&u.TableID, &u.TableName, &u.Minutes); err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return us, rows.Err()
}

func GetMonthlyRevenue(db *sql.DB) (int64, error) {
	month := time.Now().Format("2006-01")
	var total sql.NullInt64
	err := db.QueryRow(`
		SELECT COALESCE(SUM(fee), 0) FROM sessions
		WHERE fee IS NOT NULL AND strftime('%Y-%m', start_time) = ?`, month).Scan(&total)
	if err != nil {
		return 0, err
	}
	if !total.Valid {
		return 0, nil
	}
	return total.Int64, nil
}

type InsufficientBalanceError struct {
	Need int64
	Have int64
}

func (e *InsufficientBalanceError) Error() string {
	return "余额不足"
}

var ErrTableNotIdle = &tableNotIdleError{}
var ErrSessionEnded = &sessionEndedError{}
var ErrInsufficientBalance = &insufficientBalanceErr{}

type tableNotIdleError struct{}
func (e *tableNotIdleError) Error() string    { return "桌台不是空闲状态" }
type sessionEndedError struct{}
func (e *sessionEndedError) Error() string    { return "会话已结束" }
type insufficientBalanceErr struct{}
func (e *insufficientBalanceErr) Error() string { return "余额不足" }
