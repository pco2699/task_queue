package main

import (
	"log"
	"net/http"
	"os"
	"taskqueue/db"
	"taskqueue/handlers"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	// Initialize database
	if err := db.InitDB(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Initialize sessions
	handlers.InitSessions()

	// Create router
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Public routes
	r.Get("/login", handlers.ShowLoginPage)
	r.Post("/login", handlers.HandleLogin)
	r.Get("/register", handlers.ShowRegisterPage)
	r.Post("/register", handlers.HandleRegister)
	r.Post("/logout", handlers.HandleLogout)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(handlers.AuthMiddleware)

		// Main page
		r.Get("/", handlers.ShowIndexPage)

		// Completed tasks page
		r.Get("/completed", handlers.ShowCompletedPage)

		// Task operations
		r.Post("/tasks", handlers.AddTask)
		r.Delete("/tasks/{id}", handlers.DeleteTask)
		r.Post("/tasks/{id}/complete", handlers.CompleteTask)
		r.Post("/tasks/{id}/block", handlers.BlockTask)
		r.Post("/tasks/{id}/unblock", handlers.UnblockTask)
		r.Patch("/tasks/{id}", handlers.UpdateTask)
		r.Post("/tasks/reorder", handlers.ReorderTasks)

		// Subqueue routes
		r.Get("/tasks/{id}/subqueue", handlers.ShowSubqueue)
		r.Post("/tasks/{id}/subtasks", handlers.AddSubtask)
		r.Post("/tasks/{id}/decompose", handlers.ShowDecomposeModal)
		r.Post("/tasks/{id}/decompose/create", handlers.CreateSubtasksFromDecompose)

		// Subtask operations
		r.Post("/subtasks/{id}/complete", handlers.CompleteSubtask)
		r.Post("/subtasks/{id}/block", handlers.BlockSubtask)
		r.Post("/subtasks/{id}/unblock", handlers.UnblockSubtask)
		r.Delete("/subtasks/{id}", handlers.DeleteSubtask)
	})

	// Get port from environment or use default
	port := os.Getenv("PORT")
	if port == "" {
		port = "5000"
	}

	log.Printf("Starting server on port %s...", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
