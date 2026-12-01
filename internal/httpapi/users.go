package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить пользователей")
		return
	}
	out := make([]userDTO, 0, len(users))
	for _, u := range users {
		out = append(out, s.userDTO(r.Context(), u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Role == "" {
		body.Role = "viewer"
	}
	fields := map[string]string{}
	if len(body.Username) < 3 || len(body.Username) > 64 {
		fields["username"] = "Имя пользователя: от 3 до 64 символов"
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		fields["password"] = err.Error()
	}
	if body.Role != "admin" && body.Role != "viewer" {
		fields["role"] = "Роль должна быть admin или viewer"
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля", fields)
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		s.storeError(w, err, "Не удалось создать пароль")
		return
	}
	u, err := s.store.CreateUser(r.Context(), body.Username, hash, body.Role)
	if err != nil {
		if errors.Is(err, store.ErrUserExists) {
			writeErr(w, http.StatusConflict, "exists", "Такое имя уже занято")
			return
		}
		s.storeError(w, err, "Не удалось создать пользователя")
		return
	}
	s.audit(r, "ui_user.created", u.Username, `{"role":"`+u.Role+`"}`)
	writeJSON(w, http.StatusCreated, s.userDTO(r.Context(), u))
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		s.storeError(w, err, "Пользователь не найден")
		return
	}
	var body struct {
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	role := target.Role
	if body.Role != nil {
		role = *body.Role
	}
	if role != "admin" && role != "viewer" {
		writeErr(w, http.StatusBadRequest, "validation", "Роль должна быть admin или viewer")
		return
	}
	disabled := target.Disabled
	if body.Disabled != nil {
		disabled = *body.Disabled
	}
	if target.Role == "admin" && (role != "admin" || disabled) {
		n, err := s.store.CountAdmins(r.Context())
		if err != nil {
			s.storeError(w, err, "Не удалось проверить администраторов")
			return
		}
		if n <= 1 {
			writeErr(w, http.StatusConflict, "last_admin", "Нельзя отключить или понизить последнего администратора")
			return
		}
	}
	if err := s.store.UpdateUser(r.Context(), id, role, disabled); err != nil {
		s.storeError(w, err, "Не удалось обновить пользователя")
		return
	}
	updated, _ := s.store.GetUserByID(r.Context(), id)
	s.audit(r, "ui_user.updated", target.Username, "")
	writeJSON(w, http.StatusOK, s.userDTO(r.Context(), updated))
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		s.storeError(w, err, "Пользователь не найден")
		return
	}
	if target.ID == userFrom(r.Context()).ID {
		writeErr(w, http.StatusConflict, "self_delete", "Нельзя удалить собственную учётную запись")
		return
	}
	if target.Role == "admin" {
		n, err := s.store.CountAdmins(r.Context())
		if err != nil {
			s.storeError(w, err, "Не удалось проверить администраторов")
			return
		}
		if n <= 1 {
			writeErr(w, http.StatusConflict, "last_admin", "Нельзя удалить последнего администратора")
			return
		}
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		s.storeError(w, err, "Не удалось удалить пользователя")
		return
	}
	_ = s.store.DeleteTOTP(r.Context(), id)
	s.audit(r, "ui_user.deleted", target.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		s.storeError(w, err, "Пользователь не найден")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте пароль", map[string]string{"password": err.Error()})
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		s.storeError(w, err, "Не удалось создать пароль")
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), id, hash); err != nil {
		s.storeError(w, err, "Не удалось обновить пароль")
		return
	}
	_ = s.store.DeleteUserSessions(r.Context(), id, "")
	s.audit(r, "ui_user.password_reset", target.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
