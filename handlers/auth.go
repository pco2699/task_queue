package handlers

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"taskqueue/models"

	"github.com/gorilla/sessions"
)

var store *sessions.CookieStore

// InitSessions initializes the session store
func InitSessions() {
	secret := os.Getenv("SESSION_SECRET")
	if secret == "" {
		secret = "dev-secret-key-change-in-production"
		log.Println("WARNING: Using default session secret. Set SESSION_SECRET env var in production!")
	}
	store = sessions.NewCookieStore([]byte(secret))
}

// ShowLoginPage displays the login page
func ShowLoginPage(w http.ResponseWriter, r *http.Request) {
	// Check if already logged in
	session, _ := store.Get(r, "session")
	if userID, ok := session.Values["user_id"].(int); ok && userID != 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	tmpl, err := template.New("base.html").Funcs(templateFuncs()).ParseFiles("templates/base.html", "templates/login.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Error": r.URL.Query().Get("error"),
	}

	if err := tmpl.ExecuteTemplate(w, "base.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// HandleLogin processes login form submission
func HandleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	// Get user
	user, err := models.GetUserByUsername(username)
	if err != nil {
		log.Printf("Error getting user: %v", err)
		http.Redirect(w, r, "/login?error=invalid", http.StatusSeeOther)
		return
	}

	if user == nil || !user.ValidatePassword(password) {
		http.Redirect(w, r, "/login?error=invalid", http.StatusSeeOther)
		return
	}

	// Create session
	session, _ := store.Get(r, "session")
	session.Values["user_id"] = user.ID
	if err := session.Save(r, w); err != nil {
		http.Error(w, "Failed to save session", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ShowRegisterPage displays the registration page
func ShowRegisterPage(w http.ResponseWriter, r *http.Request) {
	// Check if already logged in
	session, _ := store.Get(r, "session")
	if userID, ok := session.Values["user_id"].(int); ok && userID != 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	tmpl, err := template.New("base.html").Funcs(templateFuncs()).ParseFiles("templates/base.html", "templates/register.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Error": r.URL.Query().Get("error"),
	}

	if err := tmpl.ExecuteTemplate(w, "base.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// HandleRegister processes registration form submission
func HandleRegister(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	if username == "" || password == "" {
		http.Redirect(w, r, "/register?error=empty", http.StatusSeeOther)
		return
	}

	// Check if user exists
	existingUser, err := models.GetUserByUsername(username)
	if err != nil {
		log.Printf("Error checking user: %v", err)
		http.Redirect(w, r, "/register?error=server", http.StatusSeeOther)
		return
	}

	if existingUser != nil {
		http.Redirect(w, r, "/register?error=exists", http.StatusSeeOther)
		return
	}

	// Create user
	user, err := models.CreateUser(username, password)
	if err != nil {
		log.Printf("Error creating user: %v", err)
		http.Redirect(w, r, "/register?error=server", http.StatusSeeOther)
		return
	}

	// Create session
	session, _ := store.Get(r, "session")
	session.Values["user_id"] = user.ID
	if err := session.Save(r, w); err != nil {
		http.Error(w, "Failed to save session", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// HandleLogout logs out the user
func HandleLogout(w http.ResponseWriter, r *http.Request) {
	session, _ := store.Get(r, "session")
	session.Values["user_id"] = 0
	session.Options.MaxAge = -1
	if err := session.Save(r, w); err != nil {
		http.Error(w, "Failed to logout", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
