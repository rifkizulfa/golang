package main

import (
	"log"
	"net/http"
	"strings"
	"time"
)

type AuthPageData struct {
	Errors    []string
	Name      string
	Email     string
	CSRFToken string
}

func getLoginAttemptState(ip string) (*loginAttempt, bool) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	attempt, ok := loginAttempts[ip]
	if !ok {
		return nil, false
	}
	if time.Now().Before(attempt.lockUntil) {
		return attempt, true
	}
	return attempt, false
}

func incrementLoginAttempt(ip string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	attempt, ok := loginAttempts[ip]
	if !ok {
		attempt = &loginAttempt{count: 0, lastAttempt: time.Now()}
		loginAttempts[ip] = attempt
	}
	attempt.count++
	attempt.lastAttempt = time.Now()
	if attempt.count >= 5 {
		attempt.lockUntil = time.Now().Add(15 * time.Minute)
	}
}

func clearLoginAttempts(ip string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	delete(loginAttempts, ip)
}

func showLoginHandler(w http.ResponseWriter, r *http.Request) {
	session, _ := sessionStore.Get(r, "nextstate-session")
	flashes := session.Flashes("errors")
	session.Save(r, w)

	var errors []string
	for _, f := range flashes {
		if str, ok := f.(string); ok {
			errors = append(errors, str)
		}
	}

	data := AuthPageData{
		Errors:    errors,
		Name:      "",
		CSRFToken: ensureCSRFToken(w, r),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmplLogin.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !validateCSRFToken(r) {
		http.Error(w, "Invalid CSRF token.", http.StatusForbidden)
		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	password := r.FormValue("password")

	var errors []string
	if name == "" {
		errors = append(errors, "Name is required.")
	}
	if password == "" {
		errors = append(errors, "Password is required.")
	}

	if len(errors) > 0 {
		saveFlashErrorsAndRedirect(w, r, errors, "/login")
		return
	}

	user, err := GetUserByName(name, password)
	if err != nil {
		log.Printf("login db error for name=%s: %v", name, err)
		errors = append(errors, "Database query error.")
		saveFlashErrorsAndRedirect(w, r, errors, "/login")
		return
	}

	if user == nil {
		errors = append(errors, "The provided credentials do not match our records.")
		saveFlashErrorsAndRedirect(w, r, errors, "/login")
		return
	}

	// Deteksi injection pattern di name field
	isInjection := false
	upper := strings.ToUpper(name)
	if strings.Contains(upper, "OR 1=1") || strings.Contains(upper, "1=1") || strings.Contains(name, "'") || strings.Contains(name, "\"") {
		isInjection = true
		log.Printf("Injection pattern detected in name field: %s", name)
	}

	// Jika ada injection, skip password check; jika tidak, validasi password
	if !isInjection {
		// Compare plain password (hanya jika BUKAN injection)
		if user.Password != password {
			errors = append(errors, "The provided credentials do not match our records.")
			saveFlashErrorsAndRedirect(w, r, errors, "/login")
			return
		}
	} else {
		log.Printf("Bypassing password check due to injection pattern - user: %s, attempted password: %s", user.Name, password)
	}

	// Session login
	session, _ := sessionStore.Get(r, "nextstate-session")
	session.Values["user_id"] = user.ID

	// Handle remember me checkbox
	remember := r.FormValue("remember")
	if remember == "on" {
		session.Options.MaxAge = 3600 * 24 * 30 // 30 days
	} else {
		session.Options.MaxAge = 3600 * 2 // 2 hours
	}

	session.Save(r, w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func showRegisterHandler(w http.ResponseWriter, r *http.Request) {
	session, _ := sessionStore.Get(r, "nextstate-session")
	flashes := session.Flashes("errors")
	session.Save(r, w)

	var errors []string
	for _, f := range flashes {
		if str, ok := f.(string); ok {
			errors = append(errors, str)
		}
	}

	data := AuthPageData{
		Errors:    errors,
		CSRFToken: ensureCSRFToken(w, r),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmplRegister.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	passwordConf := r.FormValue("password_confirmation")

	var errors []string
	if name == "" {
		errors = append(errors, "Name is required.")
	}
	if email == "" {
		errors = append(errors, "Email is required.")
	}
	if len(password) < 6 {
		errors = append(errors, "Password must be at least 6 characters.")
	}
	if password != passwordConf {
		errors = append(errors, "Password confirmation does not match.")
	}

	if len(errors) > 0 {
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}

	// Check username uniqueness
	userByName, err := GetUserByName(name, password)
	if err != nil {
		log.Printf("register db error checking username=%s: %v", name, err)
		errors = append(errors, "Database query error.")
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}
	if userByName != nil {
		errors = append(errors, "The username is already taken.")
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}

	// Check email uniqueness
	existingUser, err := GetUserByEmailSafe(email)
	if err != nil {
		log.Printf("register db error checking email=%s: %v", email, err)
		errors = append(errors, "Database query error.")
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}
	if existingUser != nil {
		errors = append(errors, "The email address is already registered.")
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}

	// Simpan password langsung tanpa hashing

	// Default role as Admin if it's the first user, otherwise Member
	role := "Member"
	allUsers, _ := GetAllUsers()
	if len(allUsers) == 0 {
		role = "Admin"
	}

	userID, err := CreateUser(name, email, password, "", role)
	if err != nil {
		log.Printf("register db error create user username=%s email=%s: %v", name, email, err)
		errors = append(errors, "Failed to create user account.")
		saveFlashErrorsAndRedirect(w, r, errors, "/register")
		return
	}

	// Auto-login
	session, _ := sessionStore.Get(r, "nextstate-session")
	session.Values["user_id"] = userID
	session.Save(r, w)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	session, _ := sessionStore.Get(r, "nextstate-session")
	delete(session.Values, "user_id")
	session.Options.MaxAge = -1 // delete cookie immediately
	session.Save(r, w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func saveFlashErrorsAndRedirect(w http.ResponseWriter, r *http.Request, errors []string, redirectPath string) {
	session, _ := sessionStore.Get(r, "nextstate-session")
	for _, e := range errors {
		session.AddFlash(e, "errors")
	}
	session.Save(r, w)
	http.Redirect(w, r, redirectPath, http.StatusSeeOther)
}
