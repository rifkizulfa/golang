package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
	"github.com/joho/godotenv"
)

var sessionStore *sessions.CookieStore
var (
	tmplLogin      *template.Template
	tmplRegister   *template.Template
	tmplHomeView   *template.Template
	tmplCreateProj *template.Template
	tmplShowProj   *template.Template
	tmplTeamView   *template.Template
)

// Context keys
type contextKey string

const userContextKey contextKey = "user"

func initTemplates() {
	// Parse individual files. Go's html/template lets us compile helper functions if needed.
	funcMap := template.FuncMap{
		"tolower": strings.ToLower,
		"replace": func(s, old, new string) string {
			return strings.ReplaceAll(s, old, new)
		},
		"implode": func(sep string, items []string) string {
			return strings.Join(items, sep)
		},
		"avatar": func(name string) string {
			if len(name) == 0 {
				return "?"
			}
			return strings.ToUpper(string(name[0]))
		},
		"json": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
	}

	tmplLogin = template.Must(template.New("login.html").Funcs(funcMap).ParseFiles("templates/login.html"))
	tmplRegister = template.Must(template.New("register.html").Funcs(funcMap).ParseFiles("templates/register.html"))

	tmplHomeView = template.Must(template.New("layout").Funcs(funcMap).ParseFiles("templates/layout.html", "templates/home.html"))
	tmplCreateProj = template.Must(template.New("layout").Funcs(funcMap).ParseFiles("templates/layout.html", "templates/create_project.html"))
	tmplShowProj = template.Must(template.New("layout").Funcs(funcMap).ParseFiles("templates/layout.html", "templates/show_project.html"))
	tmplTeamView = template.Must(template.New("layout").Funcs(funcMap).ParseFiles("templates/layout.html", "templates/team.html"))
}

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Database connection DSN
	dbUser := os.Getenv("DB_USERNAME")
	dbPass := os.Getenv("DB_PASSWORD")
	dbHost := os.Getenv("DB_HOST")
	dbPort := os.Getenv("DB_PORT")
	dbName := os.Getenv("DB_DATABASE")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true", dbUser, dbPass, dbHost, dbPort, dbName)
	if err := InitDB(dsn); err != nil {
		log.Fatalf("Database initialization failed: %v", err)
	}
	defer DB.Close()

	// Sessions store initialization
	sessionKey := os.Getenv("SESSION_KEY")
	if sessionKey == "" {
		sessionKey = "default-nextstate-session-key"
	}
	sessionStore = sessions.NewCookieStore([]byte(sessionKey))
	sessionStore.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   3600 * 24 * 7, // 7 days
		HttpOnly: true,
	}

	// Initialize template configurations
	initTemplates()

	// Initialize Gorilla Mux Router
	r := mux.NewRouter()

	// Middlewares
	r.Use(loggingMiddleware)

	// Static files handling
	r.PathPrefix("/css/").Handler(http.StripPrefix("/", http.FileServer(http.Dir("./public"))))
	// Upload attachments serving
	r.PathPrefix("/storage/").Handler(http.StripPrefix("/storage/", http.FileServer(http.Dir("./public/storage"))))

	// Guest routes (redirect to home if authenticated)
	guestRouter := r.NewRoute().Subrouter()
	guestRouter.Use(guestMiddleware)
	guestRouter.HandleFunc("/login", showLoginHandler).Methods("GET")
	guestRouter.HandleFunc("/login", loginHandler).Methods("POST")
	guestRouter.HandleFunc("/register", showRegisterHandler).Methods("GET")
	guestRouter.HandleFunc("/register", registerHandler).Methods("POST")

	// Authenticated routes
	authRouter := r.NewRoute().Subrouter()
	authRouter.Use(authMiddleware)

	// Home
	authRouter.HandleFunc("/", homeHandler).Methods("GET")

	// Projects
	authRouter.HandleFunc("/projects/create", projectCreateHandler).Methods("GET")
	authRouter.HandleFunc("/projects", projectStoreHandler).Methods("POST")
	authRouter.HandleFunc("/projects/{id}", projectShowHandler).Methods("GET")
	authRouter.HandleFunc("/projects/{id}", projectDestroyHandler).Methods("DELETE")

	// Tasks
	authRouter.HandleFunc("/projects/{project}/tasks", taskStoreHandler).Methods("POST")
	authRouter.HandleFunc("/tasks/{id}", taskUpdateHandler).Methods("PUT")
	authRouter.HandleFunc("/tasks/{id}", taskDestroyHandler).Methods("DELETE")

	// Team
	authRouter.HandleFunc("/team", teamIndexHandler).Methods("GET")
	authRouter.HandleFunc("/team", teamStoreHandler).Methods("POST")
	authRouter.HandleFunc("/team/{id}", teamUpdateHandler).Methods("PUT")
	authRouter.HandleFunc("/team/{id}", teamDestroyHandler).Methods("DELETE")

	// Logout
	authRouter.HandleFunc("/logout", logoutHandler).Methods("POST")

	// Setup Server
	addr := ":" + port
	fmt.Printf("NextState Go server running at http://localhost%s...\n", addr)

	// Wrap router with methodOverrideMiddleware so that it rewrites PUT/DELETE before routing
	err := http.ListenAndServe(addr, methodOverrideMiddleware(r))
	if err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

// Global Middlewares

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[%s] %s %s - %v",
			start.Format("2006-01-02 15:04:05"),
			r.Method,
			r.URL.Path,
			time.Since(start),
		)
	})
}

func methodOverrideMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// Parse multipart form up to 32MB to extract form values
			r.ParseMultipartForm(32 << 20)
			if method := r.FormValue("_method"); method != "" {
				methodUpper := strings.ToUpper(method)
				if methodUpper == "PUT" || methodUpper == "DELETE" || methodUpper == "PATCH" {
					r.Method = methodUpper
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, _ := sessionStore.Get(r, "nextstate-session")
		uidVal := session.Values["user_id"]
		if uidVal == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		var userID int64
		switch v := uidVal.(type) {
		case int64:
			userID = v
		case int:
			userID = int64(v)
		case string:
			id, _ := strconv.ParseInt(v, 10, 64)
			userID = id
		default:
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		user, err := GetUserByID(userID)
		if err != nil || user == nil {
			// Invalidate session
			session.Options.MaxAge = -1
			session.Save(r, w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Inject user into context
		ctx := context.WithValue(r.Context(), userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func guestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, _ := sessionStore.Get(r, "nextstate-session")
		if session.Values["user_id"] != nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
