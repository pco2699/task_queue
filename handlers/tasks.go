package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"taskqueue/components"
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

// prepareTaskViewModel converts a task model to a view model
func prepareTaskViewModel(task *models.Task) components.TaskViewModel {
	vm := components.TaskViewModel{
		ID:    task.ID,
		Title: task.Title,
	}

	// Format estimate display
	if task.EstimatedMinutes.Valid {
		minutes := task.EstimatedMinutes.Int64
		if minutes < 60 {
			vm.EstimateDisplay = fmt.Sprintf("Est: %d min", minutes)
		} else {
			vm.EstimateDisplay = fmt.Sprintf("Est: %d hour", minutes/60)
		}
	}

	// Format started display
	if task.StartedAt.Valid {
		vm.StartedDisplay = fmt.Sprintf("Started: %s", task.StartedAt.Time.In(pst).Format("3:04 PM"))
	}

	return vm
}

// prepareTaskViewModels converts task models to view models
func prepareTaskViewModels(tasks []*models.Task) []components.TaskViewModel {
	vms := make([]components.TaskViewModel, len(tasks))
	for i, task := range tasks {
		vms[i] = prepareTaskViewModel(task)
	}
	return vms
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

	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}

	totalCompleted, err := models.GetTotalCompletedCount(userID)
	if err != nil {
		log.Printf("Error getting total completed: %v", err)
	}

	taskVMs := prepareTaskViewModels(tasks)
	components.IndexPage(taskVMs, completedToday, totalCompleted).Render(r.Context(), w)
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

	taskVMs := prepareTaskViewModels(tasks)
	components.TaskQueue(taskVMs).Render(r.Context(), w)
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

	// Get completed today
	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}

	// Render task queue
	taskVMs := prepareTaskViewModels(tasks)
	components.TaskQueue(taskVMs).Render(r.Context(), w)

	// Render completed today OOB swap
	components.CompletedToday(completedToday).Render(r.Context(), w)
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

	components.CompletedPage(completedToday, allCompleted, totalCompleted, pst).Render(r.Context(), w)
}
