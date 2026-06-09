package http

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/auth"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

type adminUsersPageData struct {
	Title   string
	User    *models.User
	Users   []*models.User
	Flash   string
	Error   string
	HasSMTP bool
}

func (s *Server) handleAdminUsersGET(w http.ResponseWriter, r *http.Request) {
	users, err := s.users.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "admin_users.html", adminUsersPageData{
		Title:   "Utilisateurs",
		User:    userFromCtx(r),
		Users:   users,
		Flash:   r.URL.Query().Get("flash"),
		Error:   r.URL.Query().Get("error"),
		HasSMTP: s.mail.Configured(),
	})
}

func (s *Server) handleAdminUserCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(strings.ToLower(r.PostForm.Get("email")))
	role := models.Role(r.PostForm.Get("role"))
	if email == "" || (role != models.RoleAdmin && role != models.RoleJudge) {
		http.Redirect(w, r, "/admin/users?error="+urlEncode("Email ou rôle invalide"), http.StatusSeeOther)
		return
	}
	tempPwd, err := auth.RandomTempPassword()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	hash, err := auth.HashPassword(tempPwd)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	user, err := s.users.Create(email, hash, role, true)
	if err != nil {
		http.Redirect(w, r, "/admin/users?error="+urlEncode(err.Error()), http.StatusSeeOther)
		return
	}
	flash := "Utilisateur créé."
	if s.mail.Configured() {
		if err := s.mail.SendWelcome(email, tempPwd, s.cfg.BaseURL); err != nil {
			flash = "Utilisateur créé, mais envoi du mail impossible : " + err.Error() + " — MDP temp : " + tempPwd
		} else {
			flash += " Le mot de passe initial a été envoyé par email."
		}
	} else {
		flash += " SMTP non configuré, mot de passe initial : " + tempPwd
	}
	s.audit(r, userFromCtx(r), "user_created", email, "role="+string(role))
	_ = user
	http.Redirect(w, r, "/admin/users?flash="+urlEncode(flash), http.StatusSeeOther)
}

func (s *Server) handleAdminUserUpdate(w http.ResponseWriter, r *http.Request) {
	id := parseInt64Param(r, "id")
	if id == 0 {
		http.NotFound(w, r)
		return
	}
	target, err := s.users.GetByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	role := models.Role(r.PostForm.Get("role"))
	isActive := r.PostForm.Get("is_active") == "1"
	if role != models.RoleAdmin && role != models.RoleJudge {
		http.Redirect(w, r, "/admin/users?error="+urlEncode("Rôle invalide"), http.StatusSeeOther)
		return
	}
	// Empêcher de retirer le dernier admin actif.
	if target.Role == models.RoleAdmin && (role != models.RoleAdmin || !isActive) {
		count, _ := s.users.CountActiveAdmins()
		if count <= 1 {
			http.Redirect(w, r, "/admin/users?error="+urlEncode("Impossible : c'est le dernier administrateur actif"), http.StatusSeeOther)
			return
		}
	}
	if err := s.users.UpdateRoleAndStatus(id, role, isActive); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !isActive {
		_ = s.sessions.DeleteByUser(id)
	}
	s.audit(r, userFromCtx(r), "user_updated", target.Email, "role="+string(role)+" active="+boolStr(isActive))
	http.Redirect(w, r, "/admin/users?flash="+urlEncode("Utilisateur mis à jour"), http.StatusSeeOther)
}

func (s *Server) handleAdminUserDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64Param(r, "id")
	target, err := s.users.GetByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if target.Role == models.RoleAdmin {
		count, _ := s.users.CountActiveAdmins()
		if count <= 1 {
			http.Redirect(w, r, "/admin/users?error="+urlEncode("Impossible : c'est le dernier administrateur actif"), http.StatusSeeOther)
			return
		}
	}
	if err := s.users.Delete(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, userFromCtx(r), "user_deleted", target.Email, "")
	http.Redirect(w, r, "/admin/users?flash="+urlEncode("Utilisateur supprimé"), http.StatusSeeOther)
}

func (s *Server) handleAdminUserResetPwd(w http.ResponseWriter, r *http.Request) {
	id := parseInt64Param(r, "id")
	target, err := s.users.GetByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tempPwd, err := auth.RandomTempPassword()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	hash, err := auth.HashPassword(tempPwd)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.users.UpdatePassword(id, hash, true); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = s.sessions.DeleteByUser(id)
	flash := "Mot de passe réinitialisé."
	if s.mail.Configured() {
		if err := s.mail.SendPasswordReset(target.Email, tempPwd, s.cfg.BaseURL); err != nil {
			flash += " Envoi mail impossible : " + err.Error() + " — MDP : " + tempPwd
		} else {
			flash += " Mail envoyé."
		}
	} else {
		flash += " MDP : " + tempPwd
	}
	s.audit(r, userFromCtx(r), "user_password_reset", target.Email, "")
	http.Redirect(w, r, "/admin/users?flash="+urlEncode(flash), http.StatusSeeOther)
}

func (s *Server) handleAdminUserMFAReset(w http.ResponseWriter, r *http.Request) {
	id := parseInt64Param(r, "id")
	target, err := s.users.GetByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.users.ResetMFA(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = s.sessions.DeleteByUser(id)
	s.audit(r, userFromCtx(r), "user_mfa_reset", target.Email, "")
	http.Redirect(w, r, "/admin/users?flash="+urlEncode("2FA réinitialisée — l'utilisateur devra reconfigurer"), http.StatusSeeOther)
}

type adminAuditPageData struct {
	Title   string
	User    *models.User
	Entries []*models.AuditEntry
	Users   map[int64]*models.User
}

func (s *Server) handleAdminAuditGET(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 200
	if v, err := strconv.Atoi(limitStr); err == nil && v > 0 {
		limit = v
	}
	entries, err := s.auditStore.List(limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	users, err := s.users.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	idx := map[int64]*models.User{}
	for _, u := range users {
		idx[u.ID] = u
	}
	s.renderPage(w, "admin_audit.html", adminAuditPageData{
		Title:   "Journal d'audit",
		User:    userFromCtx(r),
		Entries: entries,
		Users:   idx,
	})
}

func parseInt64Param(r *http.Request, name string) int64 {
	v, _ := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return v
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
