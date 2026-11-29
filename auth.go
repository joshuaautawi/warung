package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net"
	"net/http"
	"os"
	"time"
	"unicode/utf8"
)

const defaultPassword = "password"
const sessionCookie = "warung_session"
const sessionDuration = 30 * 24 * time.Hour

type LoginPage struct {
	Shop, Error string
}

// An optional deployment password also allows the owner to reset a forgotten password.
// When changed, existing sessions are revoked; the plaintext is never persisted.
func configurePassword() error {
	password := os.Getenv("WARUNG_PASSWORD")
	current, err := passwordHash()
	if err != nil {
		return err
	}
	if password == "" {
		if current != "" {
			return nil
		}
		password = defaultPassword
	}
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return errors.New("WARUNG_PASSWORD minimal 8 karakter dan maksimal 72 byte")
	}
	if current != "" && bcrypt.CompareHashAndPassword([]byte(current), []byte(password)) == nil {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES('password_hash',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(hash)); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM auth_sessions"); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM auth_attempts"); err != nil {
		return err
	}
	return tx.Commit()
}
func passwordHash() (string, error) {
	var hash string
	err := db.QueryRow("SELECT value FROM settings WHERE key='password_hash'").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func authenticated(r *http.Request) (bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 64 {
		return false, nil
	}
	if _, err = hex.DecodeString(c.Value); err != nil {
		return false, nil
	}
	var expires int64
	err = db.QueryRow("SELECT expires_at FROM auth_sessions WHERE token_hash=?", tokenHash(c.Value)).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return expires > time.Now().Unix(), err
}
func secureCookie(r *http.Request) bool { return r.TLS != nil || os.Getenv("COOKIE_SECURE") == "true" }
func writeSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Expires: expires, MaxAge: maxAge, HttpOnly: true, Secure: secureCookie(r), SameSite: http.SameSiteStrictMode})
}
func loginPage(w http.ResponseWriter, r *http.Request) {
	valid, err := authenticated(r)
	if err != nil {
		fail(w, err)
		return
	}
	if valid {
		redirect(w, r, "/")
		return
	}
	showLogin(w, "", http.StatusOK)
}
func showLogin(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "login", LoginPage{Shop: shop(), Error: message}); err != nil {
		log.Printf("render login: %v", err)
	}
}
func login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		showLogin(w, "Form tidak valid. Silakan coba lagi.", http.StatusBadRequest)
		return
	}
	address, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		address = r.RemoteAddr
	}
	stamp := time.Now().Unix()
	// Fixed windows persist across restarts. Ignore forwarded addresses supplied by clients.
	_, err = db.Exec("DELETE FROM auth_attempts WHERE window_start<=?", stamp-15*60)
	if err != nil {
		fail(w, err)
		return
	}
	var attempts int
	err = db.QueryRow(`INSERT INTO auth_attempts(address,attempts,window_start) VALUES(?,1,?) ON CONFLICT(address) DO UPDATE SET attempts=attempts+1 RETURNING attempts`, address, stamp).Scan(&attempts)
	if err != nil {
		fail(w, err)
		return
	}
	if attempts > 10 {
		w.Header().Set("Retry-After", "900")
		showLogin(w, "Terlalu banyak percobaan. Coba lagi dalam 15 menit.", http.StatusTooManyRequests)
		return
	}
	password := r.FormValue("password")
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		showLogin(w, "Gunakan minimal 8 karakter dan hindari password yang terlalu panjang.", http.StatusUnprocessableEntity)
		return
	}
	hash, err := passwordHash()
	if err != nil {
		fail(w, err)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		showLogin(w, "Password belum cocok. Silakan coba lagi.", http.StatusUnauthorized)
		return
	}
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		fail(w, err)
		return
	}
	value := hex.EncodeToString(token)
	expires := time.Now().Add(sessionDuration)
	tx, err := db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var latest string
	if err = tx.QueryRow("SELECT value FROM settings WHERE key='password_hash'").Scan(&latest); err != nil {
		fail(w, err)
		return
	}
	if latest != hash {
		tx.Rollback()
		showLogin(w, "Password baru saja diubah. Silakan masuk lagi.", http.StatusUnauthorized)
		return
	}
	if _, err = tx.Exec("DELETE FROM auth_sessions WHERE expires_at<=?", stamp); err != nil {
		fail(w, err)
		return
	}
	if old, e := r.Cookie(sessionCookie); e == nil {
		if _, err = tx.Exec("DELETE FROM auth_sessions WHERE token_hash=?", tokenHash(old.Value)); err != nil {
			fail(w, err)
			return
		}
	}
	if _, err = tx.Exec("INSERT INTO auth_sessions VALUES(?,?)", tokenHash(value), expires.Unix()); err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.Exec("DELETE FROM auth_attempts WHERE address=?", address); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	writeSessionCookie(w, r, value, expires, int(sessionDuration.Seconds()))
	redirect(w, r, "/")
}
func logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if _, err = db.Exec("DELETE FROM auth_sessions WHERE token_hash=?", tokenHash(c.Value)); err != nil {
			fail(w, err)
			return
		}
	}
	writeSessionCookie(w, r, "", time.Unix(1, 0), -1)
	redirect(w, r, "/login")
}

func changePassword(w http.ResponseWriter, r *http.Request) {
	if !parse(w, r) {
		return
	}
	current := r.FormValue("current_password")
	password := r.FormValue("new_password")
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		invalid(w, "Password baru minimal 8 karakter. Hindari password yang terlalu panjang.")
		return
	}
	if password != r.FormValue("confirm_password") {
		invalid(w, "Konfirmasi password baru belum cocok.")
		return
	}
	hash, err := passwordHash()
	if err != nil {
		fail(w, err)
		return
	}
	if len(current) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		invalid(w, "Password saat ini belum cocok.")
		return
	}
	if current == password {
		invalid(w, "Pilih password baru yang berbeda dari password saat ini.")
		return
	}
	generated, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		fail(w, err)
		return
	}
	value := hex.EncodeToString(token)
	expires := time.Now().Add(sessionDuration)
	tx, err := db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE settings SET value=? WHERE key='password_hash' AND value=?", string(generated), hash)
	if err != nil {
		fail(w, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		fail(w, err)
		return
	}
	if affected != 1 {
		invalid(w, "Password sudah diubah di perangkat lain. Silakan masuk lagi.")
		return
	}
	if _, err = tx.Exec("DELETE FROM auth_sessions"); err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO auth_sessions VALUES(?,?)", tokenHash(value), expires.Unix()); err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.Exec("DELETE FROM auth_attempts"); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	writeSessionCookie(w, r, value, expires, int(sessionDuration.Seconds()))
	redirect(w, r, "/?password_updated=1")
}
