package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type API struct {
	DB *sql.DB
}

type Resp struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg,omitempty"`
	Data interface{} `json:"data,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data interface{}) {
	writeJSON(w, 200, Resp{Code: 0, Data: data})
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, Resp{Code: code, Msg: msg})
}

func (a *API) HandleTables(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ts, err := ListTables(a.DB)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		if ts == nil {
			ts = []Table{}
		}
		ok(w, ts)

	case http.MethodPost:
		var t Table
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			fail(w, 400, "参数错误")
			return
		}
		if t.Number == "" || t.Type == "" || t.HourlyRate <= 0 {
			fail(w, 400, "桌号、类型和每小时费用不能为空")
			return
		}
		if err := CreateTable(a.DB, &t); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, t)

	default:
		fail(w, 405, "方法不允许")
	}
}

func (a *API) HandleTableByID(w http.ResponseWriter, r *http.Request, id int64) {
	switch r.Method {
	case http.MethodPut:
		var t Table
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			fail(w, 400, "参数错误")
			return
		}
		t.ID = id
		if err := UpdateTable(a.DB, &t); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, t)

	case http.MethodDelete:
		if err := DeleteTable(a.DB, id); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, nil)

	default:
		fail(w, 405, "方法不允许")
	}
}

func (a *API) HandleMembers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ms, err := ListMembers(a.DB)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		if ms == nil {
			ms = []Member{}
		}
		ok(w, ms)

	case http.MethodPost:
		var m Member
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			fail(w, 400, "参数错误")
			return
		}
		if m.Nick == "" || m.Phone == "" {
			fail(w, 400, "昵称和手机号不能为空")
			return
		}
		if err := CreateMember(a.DB, &m); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, m)

	default:
		fail(w, 405, "方法不允许")
	}
}

func (a *API) HandleMemberByID(w http.ResponseWriter, r *http.Request, id int64) {
	switch r.Method {
	case http.MethodDelete:
		if err := DeleteMember(a.DB, id); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, nil)

	default:
		fail(w, 405, "方法不允许")
	}
}

func (a *API) HandleRecharge(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodPost {
		fail(w, 405, "方法不允许")
		return
	}
	var body struct {
		Amount int64 `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		fail(w, 400, "参数错误")
		return
	}
	if body.Amount <= 0 {
		fail(w, 400, "充值金额必须大于0")
		return
	}
	if err := UpdateMemberBalance(a.DB, id, body.Amount); err != nil {
		fail(w, 500, err.Error())
		return
	}
	m, _ := GetMember(a.DB, id)
	ok(w, m)
}

func (a *API) HandleStartSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "方法不允许")
		return
	}
	var body struct {
		TableID  int64 `json:"table_id"`
		MemberID int64 `json:"member_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		fail(w, 400, "参数错误")
		return
	}
	s, err := StartSession(a.DB, body.TableID, body.MemberID)
	if err != nil {
		var ibe *InsufficientBalanceError
		if errors.As(err, &ibe) {
			diff := ibe.Need - ibe.Have
			fail(w, 400, fmt.Sprintf("余额不足，差额 %d 分（%.2f 元）", diff, float64(diff)/100))
			return
		}
		if errors.Is(err, ErrTableNotIdle) {
			fail(w, 400, "桌台不是空闲状态，无法开台")
			return
		}
		fail(w, 500, err.Error())
		return
	}
	ok(w, s)
}

func (a *API) HandleEndSession(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodPost {
		fail(w, 405, "方法不允许")
		return
	}
	s, err := EndSession(a.DB, id)
	if err != nil {
		if errors.Is(err, ErrSessionEnded) {
			fail(w, 400, "该会话已结束")
			return
		}
		if errors.Is(err, ErrInsufficientBalance) {
			fail(w, 400, "余额不足，无法结台")
			return
		}
		fail(w, 500, err.Error())
		return
	}
	ok(w, s)
}

func (a *API) HandleActiveSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, 405, "方法不允许")
		return
	}
	ss, err := ListActiveSessions(a.DB)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if ss == nil {
		ss = []Session{}
	}
	ok(w, ss)
}

func (a *API) HandleTodayUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, 405, "方法不允许")
		return
	}
	us, err := GetTodayUsage(a.DB)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if us == nil {
		us = []TableUsage{}
	}
	ok(w, us)
}

func (a *API) HandleMonthlyRevenue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, 405, "方法不允许")
		return
	}
	rev, err := GetMonthlyRevenue(a.DB)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, map[string]int64{"revenue": rev})
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")

	switch {
	case path == "/tables" && r.Method == http.MethodGet || path == "/tables" && r.Method == http.MethodPost:
		a.HandleTables(w, r)
	case strings.HasPrefix(path, "/tables/"):
		id, err := strconv.ParseInt(strings.TrimPrefix(path, "/tables/"), 10, 64)
		if err != nil {
			fail(w, 400, "无效ID")
			return
		}
		a.HandleTableByID(w, r, id)

	case path == "/members" && r.Method == http.MethodGet || path == "/members" && r.Method == http.MethodPost:
		a.HandleMembers(w, r)
	case strings.HasPrefix(path, "/members/") && !strings.Contains(strings.TrimPrefix(path, "/members/"), "/"):
		id, err := strconv.ParseInt(strings.TrimPrefix(path, "/members/"), 10, 64)
		if err != nil {
			fail(w, 400, "无效ID")
			return
		}
		a.HandleMemberByID(w, r, id)
	case strings.HasPrefix(path, "/members/") && strings.HasSuffix(path, "/recharge"):
		parts := strings.Split(strings.TrimPrefix(path, "/members/"), "/")
		if len(parts) < 2 {
			fail(w, 400, "无效路径")
			return
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			fail(w, 400, "无效ID")
			return
		}
		a.HandleRecharge(w, r, id)

	case path == "/sessions/start":
		a.HandleStartSession(w, r)
	case strings.HasPrefix(path, "/sessions/") && strings.HasSuffix(path, "/end"):
		parts := strings.Split(strings.TrimPrefix(path, "/sessions/"), "/")
		if len(parts) < 2 {
			fail(w, 400, "无效路径")
			return
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			fail(w, 400, "无效ID")
			return
		}
		a.HandleEndSession(w, r, id)
	case path == "/sessions/active":
		a.HandleActiveSessions(w, r)

	case path == "/stats/today-usage":
		a.HandleTodayUsage(w, r)
	case path == "/stats/monthly-revenue":
		a.HandleMonthlyRevenue(w, r)

	default:
		fail(w, 404, "接口不存在")
	}
}
