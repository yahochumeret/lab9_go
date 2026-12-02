package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type User struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type Server struct {
	db   *sql.DB
	auth *AuthManager
}

func newServer(db *sql.DB) *Server {
	return &Server{db: db, auth: newAuthManager(db)} // <-- передаем db сюда
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", s.auth.login)
	mux.HandleFunc("POST /register", s.auth.register) // <-- добавили регистрацию
	mux.HandleFunc("GET /users", s.getUsers)
	mux.HandleFunc("GET /users/{id}", s.getUser)
	mux.HandleFunc("POST /users", s.createUser)
	mux.HandleFunc("PUT /users/{id}", s.updateUser)
	mux.HandleFunc("DELETE /users/{id}", s.deleteUser)
	return s.auth.middleware(mux)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.routes().ServeHTTP(w, r)
}

func sendError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func readUser(r *http.Request) (User, error) {
	var user User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		return user, errors.New("некорректный JSON")
	}

	user.Name = strings.TrimSpace(user.Name)
	if user.Name == "" {
		return user, errors.New("имя не должно быть пустым")
	}
	if user.Age < 0 || user.Age > 120 {
		return user, errors.New("возраст должен быть от 0 до 120")
	}
	return user, nil
}

func (s *Server) getUsers(w http.ResponseWriter, r *http.Request) {

	limit := 10
	offset := 0

	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			sendError(w, http.StatusBadRequest, "limit должен быть от 1 до 100")
			return
		}
		limit = n
	}
	if value := r.URL.Query().Get("offset"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			sendError(w, http.StatusBadRequest, "offset должен быть 0 или больше")
			return
		}
		offset = n
	}

	name := r.URL.Query().Get("name")
	ageText := r.URL.Query().Get("age")

	query := "SELECT id, name, age FROM users WHERE name LIKE ?"
	args := []any{"%" + name + "%"}
	if ageText != "" {
		age, err := strconv.Atoi(ageText)
		if err != nil || age < 0 || age > 120 {
			sendError(w, http.StatusBadRequest, "age должен быть от 0 до 120")
			return
		}
		query += " AND age = ?"
		args = append(args, age)
	}
	query += " ORDER BY id LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "ошибка базы данных")
		return
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Name, &user.Age); err != nil {
			sendError(w, http.StatusInternalServerError, "ошибка чтения данных")
			return
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		sendError(w, http.StatusInternalServerError, "ошибка чтения данных")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}

	var user User
	err := s.db.QueryRow("SELECT id, name, age FROM users WHERE id = ?", id).
		Scan(&user.ID, &user.Name, &user.Age)
	if err == sql.ErrNoRows {
		sendError(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	if err != nil {
		sendError(w, http.StatusInternalServerError, "ошибка базы данных")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	user, err := readUser(r)
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.db.Exec("INSERT INTO users(name, age) VALUES(?, ?)", user.Name, user.Age)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "не удалось добавить пользователя")
		return
	}
	id, _ := result.LastInsertId()
	user.ID = int(id)
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	user, err := readUser(r)
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.db.Exec("UPDATE users SET name = ?, age = ? WHERE id = ?", user.Name, user.Age, id)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "не удалось обновить пользователя")
		return
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		sendError(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	user.ID = id
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}

	result, err := s.db.Exec("DELETE FROM users WHERE id = ?", id)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "не удалось удалить пользователя")
		return
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		sendError(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "пользователь удалён"})
}

func readID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		sendError(w, http.StatusBadRequest, "id должен быть положительным числом")
		return 0, false
	}
	return id, true
}
