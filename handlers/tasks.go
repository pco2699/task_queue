package handlers

import (
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"taskqueue/models"
	"time"

	"github.com/go-chi/chi/v5"
)

var pst *time.Location

func init() {
	var err error
	pst, err = time.LoadLocation("America/Los_Angeles")
	if err != nil {
		pst = time.UTC
	}
}

// templateFuncs returns custom template functions
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"div": func(a, b int64) int64 {
			if b == 0 {
				return 0
			}
			return a / b
		},
		"sub": func(a, b int) int {
			return a - b
		},
		"formatEstimate": func(minutes int64) string {
			if minutes < 60 {
				return strconv.FormatInt(minutes, 10) + " min"
			}
			hours := minutes / 60
			if minutes%60 == 0 {
				return strconv.FormatInt(hours, 10) + " hour"
			}
			return strconv.FormatInt(hours, 10) + "h " + strconv.FormatInt(minutes%60, 10) + "m"
		},
		"formatTime": func(t time.Time) string {
			return t.In(pst).Format("3:04 PM")
		},
		"formatDateTime": func(t time.Time) string {
			return t.In(pst).Format("Jan 2, 2006 at 3:04 PM MST")
		},
	}
}

// ShowIndexPage displays the main task queue page
func ShowIndexPage(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	tasks, err := models.GetQueuedTasks(userID)
	if err != nil {
		log.Printf("Error getting tasks: %v", err)
		http.Error(w, "Failed to load tasks", http.StatusInternalServerError)
		return
	}

	// Start the first task if not already started
	if len(tasks) > 0 && !tasks[0].StartedAt.Valid {
		if err := models.StartTask(tasks[0].ID); err != nil {
			log.Printf("Error starting task: %v", err)
		}
		// Refresh to get the updated started_at time
		tasks, _ = models.GetQueuedTasks(userID)
	}

	// Compose task queue HTML
	taskQueueHTML, err := composeTaskQueueHTML(tasks)
	if err != nil {
		log.Printf("Error composing task queue: %v", err)
		http.Error(w, "Failed to render tasks", http.StatusInternalServerError)
		return
	}

	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}

	totalCompleted, err := models.GetTotalCompletedCount(userID)
	if err != nil {
		log.Printf("Error getting total completed: %v", err)
	}

	tmpl, err := template.New("base.html").Funcs(templateFuncs()).ParseFiles("templates/base.html", "templates/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"TaskQueueHTML":  taskQueueHTML,
		"CompletedToday": completedToday,
		"TotalCompleted": totalCompleted,
		"CompletedCount": len(completedToday),
	}

	if err := tmpl.ExecuteTemplate(w, "base.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// AddTask handles adding a new task
func AddTask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Verify user exists
	user, err := models.GetUserByID(userID)
	if err != nil || user == nil {
		log.Printf("Invalid user ID from session: %d", userID)
		http.Error(w, "Invalid user session. Please log in again.", http.StatusUnauthorized)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		http.Error(w, "Title is required", http.StatusBadRequest)
		return
	}

	var estimatedMinutes *int
	if estStr := r.FormValue("estimated_minutes"); estStr != "" {
		est, err := strconv.Atoi(estStr)
		if err == nil {
			estimatedMinutes = &est
		}
	}

	// Get next position
	position, err := models.GetNextPosition(userID)
	if err != nil {
		log.Printf("Error getting next position: %v", err)
		http.Error(w, "Failed to add task", http.StatusInternalServerError)
		return
	}

	// Create task
	_, err = models.CreateTask(userID, title, estimatedMinutes, position)
	if err != nil {
		log.Printf("Error creating task: %v", err)
		http.Error(w, "Failed to add task", http.StatusInternalServerError)
		return
	}

	// Return updated task queue
	renderTaskQueue(w, r, userID)
}

// CompleteTask marks a task as completed
func CompleteTask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	taskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify task belongs to user
	task, err := models.GetTaskByID(taskID)
	if err != nil || task.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if err := models.CompleteTask(taskID); err != nil {
		log.Printf("Error completing task: %v", err)
		http.Error(w, "Failed to complete task", http.StatusInternalServerError)
		return
	}

	// Return updated task queue with completed today OOB swap
	renderTaskQueueWithCompletedToday(w, r, userID)
}

// SkipTask moves a task to the end of the queue
func SkipTask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	taskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify task belongs to user
	task, err := models.GetTaskByID(taskID)
	if err != nil || task.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if err := models.SkipTask(taskID, userID); err != nil {
		log.Printf("Error skipping task: %v", err)
		http.Error(w, "Failed to skip task", http.StatusInternalServerError)
		return
	}

	// Return updated task queue
	renderTaskQueue(w, r, userID)
}

// ReorderTasks handles drag & drop reordering
func ReorderTasks(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	// Get task IDs from form
	taskIDStrings := r.Form["task_ids[]"]
	var taskIDs []int
	for _, idStr := range taskIDStrings {
		id, err := strconv.Atoi(idStr)
		if err == nil {
			taskIDs = append(taskIDs, id)
		}
	}

	if err := models.UpdateTaskPositions(taskIDs); err != nil {
		log.Printf("Error reordering tasks: %v", err)
		http.Error(w, "Failed to reorder tasks", http.StatusInternalServerError)
		return
	}

	// Return updated task queue
	renderTaskQueue(w, r, userID)
}

// UpdateTask updates a task's details
func UpdateTask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	taskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify task belongs to user
	task, err := models.GetTaskByID(taskID)
	if err != nil || task.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		http.Error(w, "Title is required", http.StatusBadRequest)
		return
	}

	var estimatedMinutes *int
	if estStr := r.FormValue("estimated_minutes"); estStr != "" {
		est, err := strconv.Atoi(estStr)
		if err == nil {
			estimatedMinutes = &est
		}
	}

	if err := models.UpdateTask(taskID, title, estimatedMinutes); err != nil {
		log.Printf("Error updating task: %v", err)
		http.Error(w, "Failed to update task", http.StatusInternalServerError)
		return
	}

	// Return updated task queue
	renderTaskQueue(w, r, userID)
}

// DeleteTask deletes a task
func DeleteTask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	taskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify task belongs to user
	task, err := models.GetTaskByID(taskID)
	if err != nil || task.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if err := models.DeleteTask(taskID); err != nil {
		log.Printf("Error deleting task: %v", err)
		http.Error(w, "Failed to delete task", http.StatusInternalServerError)
		return
	}

	// Return updated task queue
	renderTaskQueue(w, r, userID)
}

// renderTaskQueue renders the task queue partial
func renderTaskQueue(w http.ResponseWriter, r *http.Request, userID int) {
	tasks, err := models.GetQueuedTasks(userID)
	if err != nil {
		log.Printf("Error getting tasks: %v", err)
		http.Error(w, "Failed to load tasks", http.StatusInternalServerError)
		return
	}

	// Start the first task if not already started
	if len(tasks) > 0 && !tasks[0].StartedAt.Valid {
		if err := models.StartTask(tasks[0].ID); err != nil {
			log.Printf("Error starting task: %v", err)
		}
		// Refresh to get the updated started_at time
		tasks, _ = models.GetQueuedTasks(userID)
	}

	// Compose HTML
	composedHTML, err := composeTaskQueueHTML(tasks)
	if err != nil {
		log.Printf("Error composing task queue: %v", err)
		http.Error(w, "Failed to render", http.StatusInternalServerError)
		return
	}

	// Render wrapper template
	tmpl, err := template.New("task_queue.html").ParseFiles("templates/partials/task_queue.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"RenderedHTML": composedHTML,
	}

	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// renderTaskQueueWithCompletedToday renders the task queue and completed today with OOB swap
func renderTaskQueueWithCompletedToday(w http.ResponseWriter, r *http.Request, userID int) {
	tasks, err := models.GetQueuedTasks(userID)
	if err != nil {
		log.Printf("Error getting tasks: %v", err)
		http.Error(w, "Failed to load tasks", http.StatusInternalServerError)
		return
	}

	// Start the first task if not already started
	if len(tasks) > 0 && !tasks[0].StartedAt.Valid {
		if err := models.StartTask(tasks[0].ID); err != nil {
			log.Printf("Error starting task: %v", err)
		}
		// Refresh to get the updated started_at time
		tasks, _ = models.GetQueuedTasks(userID)
	}

	// Compose task queue HTML
	composedHTML, err := composeTaskQueueHTML(tasks)
	if err != nil {
		log.Printf("Error composing task queue: %v", err)
		http.Error(w, "Failed to render", http.StatusInternalServerError)
		return
	}

	// Get completed today
	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}

	// Render task queue
	tmpl, err := template.New("task_queue.html").ParseFiles("templates/partials/task_queue.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"RenderedHTML": composedHTML,
	}

	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Render completed today OOB swap
	completedTmpl, err := template.New("completed_today.html").ParseFiles("templates/partials/completed_today.html")
	if err != nil {
		log.Printf("Error parsing completed today template: %v", err)
		return
	}

	completedData := map[string]interface{}{
		"CompletedToday": completedToday,
		"CompletedCount": len(completedToday),
	}

	if err := completedTmpl.Execute(w, completedData); err != nil {
		log.Printf("Error executing completed today template: %v", err)
	}
}

// Helper function to format estimated time
func FormatEstimatedTime(minutes int) string {
	if minutes == 0 {
		return ""
	}
	if minutes < 60 {
		return strconv.Itoa(minutes) + " min"
	}
	hours := minutes / 60
	if minutes%60 == 0 {
		return strconv.Itoa(hours) + " hour"
	}
	return strconv.Itoa(hours) + "h " + strconv.Itoa(minutes%60) + "m"
}

// Helper function to check if task was started recently
func IsStartedRecently(startedAt time.Time) bool {
	return time.Since(startedAt) < 5*time.Minute
}

// ShowCompletedPage displays all completed tasks
func ShowCompletedPage(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks today: %v", err)
	}

	allCompleted, err := models.GetAllCompletedTasks(userID)
	if err != nil {
		log.Printf("Error getting all completed tasks: %v", err)
	}

	totalCompleted, err := models.GetTotalCompletedCount(userID)
	if err != nil {
		log.Printf("Error getting total completed: %v", err)
	}

	tmpl, err := template.New("base.html").Funcs(templateFuncs()).ParseFiles("templates/base.html", "templates/completed.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"CompletedToday":      completedToday,
		"AllCompleted":        allCompleted,
		"TotalCompleted":      totalCompleted,
		"CompletedTodayCount": len(completedToday),
	}

	if err := tmpl.ExecuteTemplate(w, "base.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
