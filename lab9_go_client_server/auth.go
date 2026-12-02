package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

type AuthManager struct {
	db       *sql.DB
	mu       sync.Mutex
	sessions map[string]string // token -> username
}

// Теперь принимает db
func newAuthManager(db *sql.DB) *AuthManager {
	return &AuthManager{db: db, sessions: map[string]string{}}
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *AuthManager) register(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		sendError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		sendError(w, http.StatusBadRequest, "логин и пароль не могут быть пустыми")
		return
	}

	_, err := a.db.Exec(
		`INSERT INTO auth_users(username, password) VALUES(?, ?)`,
		c.Username, c.Password,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "constraint") {
			sendError(w, http.StatusConflict, "пользователь уже существует")
			return
		}
		sendError(w, http.StatusInternalServerError, "ошибка базы данных")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"message": "Пользователь зарегистрирован",
	})
}

func (a *AuthManager) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		sendError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	c.Username = strings.TrimSpace(c.Username)

	var stored string
	err := a.db.QueryRow(`SELECT password FROM auth_users WHERE username = ?`, c.Username).Scan(&stored)
	if err == sql.ErrNoRows || stored != c.Password {
		sendError(w, http.StatusUnauthorized, "неверный логин или пароль")
		return
	}
	if err != nil {
		sendError(w, http.StatusInternalServerError, "ошибка базы данных")
		return
	}

	token := newToken()
	a.mu.Lock()
	a.sessions[token] = c.Username
	a.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]string{
		"token":   token,
		"message": "Авторизация успешна",
	})
}

func (a *AuthManager) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" || r.URL.Path == "/register" {
			next.ServeHTTP(w, r)
			return
		}

		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			sendError(w, http.StatusUnauthorized, "требуется токен")
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")

		a.mu.Lock()
		_, ok := a.sessions[token]
		a.mu.Unlock()
		if !ok {
			sendError(w, http.StatusUnauthorized, "недействительный токен")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
