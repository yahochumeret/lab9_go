package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "modernc.org/sqlite"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(1)
	if err := initDB(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return newServer(db)
}

func request(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	loginReq := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"admin","password":"admin"}`))
	loginRec := httptest.NewRecorder()
	s.ServeHTTP(loginRec, loginReq)
	var loginResult struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResult)
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+loginResult.Token)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestCreateAndGetUser(t *testing.T) {
	s := testServer(t)
	created := request(t, s, http.MethodPost, "/users", `{"name":"Ivan","age":20}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("ожидали 201, получили %d: %s", created.Code, created.Body.String())
	}

	var user User
	if err := json.Unmarshal(created.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	got := request(t, s, http.MethodGet, "/users/"+itoa(user.ID), "")
	if got.Code != http.StatusOK {
		t.Fatalf("ожидали 200, получили %d", got.Code)
	}
}

func TestGetUsers(t *testing.T) {
	s := testServer(t)
	request(t, s, http.MethodPost, "/users", `{"name":"Ivan","age":20}`)
	request(t, s, http.MethodPost, "/users", `{"name":"Anna","age":22}`)

	got := request(t, s, http.MethodGet, "/users?name=Ann&limit=1&offset=0", "")
	if got.Code != http.StatusOK {
		t.Fatalf("ожидали 200, получили %d", got.Code)
	}
	var users []User
	if err := json.Unmarshal(got.Body.Bytes(), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Name != "Anna" {
		t.Fatalf("неверный результат фильтрации: %+v", users)
	}
}

func TestUpdateUser(t *testing.T) {
	s := testServer(t)
	created := request(t, s, http.MethodPost, "/users", `{"name":"Ivan","age":20}`)
	var user User
	_ = json.Unmarshal(created.Body.Bytes(), &user)

	got := request(t, s, http.MethodPut, "/users/"+itoa(user.ID), `{"name":"Petr","age":25}`)
	if got.Code != http.StatusOK {
		t.Fatalf("ожидали 200, получили %d", got.Code)
	}
}

func TestDeleteUser(t *testing.T) {
	s := testServer(t)
	created := request(t, s, http.MethodPost, "/users", `{"name":"Ivan","age":20}`)
	var user User
	_ = json.Unmarshal(created.Body.Bytes(), &user)

	got := request(t, s, http.MethodDelete, "/users/"+itoa(user.ID), "")
	if got.Code != http.StatusOK {
		t.Fatalf("ожидали 200, получили %d", got.Code)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	s := testServer(t)
	bad := request(t, s, http.MethodPost, "/users", `{"name":"","age":200}`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("ожидали 400, получили %d", bad.Code)
	}
	missing := request(t, s, http.MethodGet, "/users/999", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("ожидали 404, получили %d", missing.Code)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}
