package http

import (
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ipLimiter borne en mémoire le rythme des requêtes par IP. Chaque entrée est
// nettoyée après idleEvict d'inactivité pour éviter une croissance illimitée
// (utile sur les bots qui changent d'IP fréquemment).
type ipLimiter struct {
	rps     rate.Limit
	burst   int
	mu      sync.Mutex
	entries map[string]*limiterEntry
}

type limiterEntry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

const ipLimiterIdleEvict = 30 * time.Minute

// newIPLimiter construit un limiter à `perMinute` requêtes/min en régime
// permanent, avec une capacité de burst `burst`. Si perMinute <= 0, renvoie nil
// (rate-limiting désactivé — utile en tests et dev local).
func newIPLimiter(perMinute, burst int) *ipLimiter {
	if perMinute <= 0 {
		return nil
	}
	if burst < 1 {
		burst = 1
	}
	return &ipLimiter{
		rps:     rate.Limit(float64(perMinute) / 60.0),
		burst:   burst,
		entries: make(map[string]*limiterEntry),
	}
}

// allow renvoie true si la requête de cette IP peut passer ; false sinon.
func (l *ipLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[ip]
	if !ok {
		e = &limiterEntry{lim: rate.NewLimiter(l.rps, l.burst)}
		l.entries[ip] = e
	}
	e.lastSeen = now
	// Eviction opportuniste : si > 256 entrées, balaye les vieilles.
	if len(l.entries) > 256 {
		for k, v := range l.entries {
			if now.Sub(v.lastSeen) > ipLimiterIdleEvict {
				delete(l.entries, k)
			}
		}
	}
	return e.lim.Allow()
}

// rateLimitLogin protège POST /login et /login/2fa contre le brute-force par
// IP (§16.10). Les GET ne sont pas limités (affichage du formulaire).
func (s *Server) rateLimitLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r)
		if !s.loginLimiter.allow(ip) {
			s.audit(r, nil, "login_rate_limited", ip, r.URL.Path)
			w.Header().Set("Retry-After", "60")
			http.Error(w, "Trop de tentatives. Réessayez dans une minute.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
