package handlers

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"taskqueue/components"
	"taskqueue/models"

	"github.com/go-chi/chi/v5"
)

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

	// Populate HasSubtasks field for main queue tasks
	if err := models.PopulateHasSubtasks(tasks); err != nil {
		log.Printf("Error populating HasSubtasks: %v", err)
	}

	blockedTasks, err := models.GetBlockedTasks(userID)
	if err != nil {
		log.Printf("Error getting blocked tasks: %v", err)
	}

	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}

	totalCompleted, err := models.GetTotalCompletedCount(userID)
	if err != nil {
		log.Printf("Error getting total completed: %v", err)
	}

	components.IndexPage(tasks, blockedTasks, completedToday, totalCompleted).Render(r.Context(), w)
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

	// Return updated queues
	renderQueuesContainer(w, r, userID)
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

	// Return updated queues with completed today OOB swap
	renderQueuesContainerWithCompletedToday(w, r, userID)
}

// BlockTask moves a task to the blocked queue
func BlockTask(w http.ResponseWriter, r *http.Request) {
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

	if err := models.BlockTask(taskID); err != nil {
		log.Printf("Error blocking task: %v", err)
		http.Error(w, "Failed to block task", http.StatusInternalServerError)
		return
	}

	// Return updated queues
	renderQueuesContainer(w, r, userID)
}

// UnblockTask moves a task from blocked back to current
func UnblockTask(w http.ResponseWriter, r *http.Request) {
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

	if err := models.UnblockTask(taskID, userID); err != nil {
		log.Printf("Error unblocking task: %v", err)
		http.Error(w, "Failed to unblock task", http.StatusInternalServerError)
		return
	}

	// Return updated queues
	renderQueuesContainer(w, r, userID)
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

	// Return updated queues
	renderQueuesContainer(w, r, userID)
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

	// Return updated queues
	renderQueuesContainer(w, r, userID)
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

	// Return updated queues
	renderQueuesContainer(w, r, userID)
}

// renderQueuesContainer renders the task queue and blocked queue
func renderQueuesContainer(w http.ResponseWriter, r *http.Request, userID int) {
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

	// Populate HasSubtasks field for main queue tasks
	if err := models.PopulateHasSubtasks(tasks); err != nil {
		log.Printf("Error populating HasSubtasks: %v", err)
	}

	blockedTasks, err := models.GetBlockedTasks(userID)
	if err != nil {
		log.Printf("Error getting blocked tasks: %v", err)
	}

	components.QueuesContainer(tasks, blockedTasks, nil).Render(r.Context(), w)
}

// renderQueuesContainerWithCompletedToday renders the queues and completed today with OOB swap
func renderQueuesContainerWithCompletedToday(w http.ResponseWriter, r *http.Request, userID int) {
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

	// Populate HasSubtasks field for main queue tasks
	if err := models.PopulateHasSubtasks(tasks); err != nil {
		log.Printf("Error populating HasSubtasks: %v", err)
	}

	blockedTasks, err := models.GetBlockedTasks(userID)
	if err != nil {
		log.Printf("Error getting blocked tasks: %v", err)
	}

	// Get completed today
	completedToday, err := models.GetCompletedTasksToday(userID)
	if err != nil {
		log.Printf("Error getting completed tasks: %v", err)
	}
	allCompletedTasks, err := models.GetAllCompletedTasks(userID)
	if err != nil {
		log.Printf("Error getting all completed tasks: %v", err)
	}

	// Render queues container
	components.QueuesContainer(tasks, blockedTasks, nil).Render(r.Context(), w)

	// Render completed today OOB swap
	components.CompletedToday(completedToday).Render(r.Context(), w)

	components.TotalCompleted(len(allCompletedTasks)).Render(r.Context(), w)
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

	components.CompletedPage(completedToday, allCompleted, totalCompleted).Render(r.Context(), w)
}

// ============== Subqueue Handlers ==============

// ShowSubqueue displays the subqueue view for a parent task
func ShowSubqueue(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	parentID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify parent task belongs to user and is not itself a subtask
	parentTask, err := models.GetTaskByID(parentID)
	if err != nil || parentTask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	// Ensure this is not a subtask (no nested subqueues)
	if parentTask.ParentTaskID.Valid {
		http.Error(w, "Cannot view subqueue of a subtask", http.StatusBadRequest)
		return
	}

	subtasks, err := models.GetSubtasks(parentID)
	if err != nil {
		log.Printf("Error getting subtasks: %v", err)
		http.Error(w, "Failed to load subtasks", http.StatusInternalServerError)
		return
	}

	// Start the first subtask if not already started
	if len(subtasks) > 0 && !subtasks[0].StartedAt.Valid {
		if err := models.StartTask(subtasks[0].ID); err != nil {
			log.Printf("Error starting subtask: %v", err)
		}
		subtasks, _ = models.GetSubtasks(parentID)
	}

	blockedSubtasks, err := models.GetBlockedSubtasks(parentID)
	if err != nil {
		log.Printf("Error getting blocked subtasks: %v", err)
	}

	components.SubqueuePage(parentTask, subtasks, blockedSubtasks).Render(r.Context(), w)
}

// AddSubtask adds a subtask to a parent task
func AddSubtask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	parentID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	// Verify parent task belongs to user
	parentTask, err := models.GetTaskByID(parentID)
	if err != nil || parentTask.UserID != userID {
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

	position, err := models.GetNextSubtaskPosition(parentID)
	if err != nil {
		log.Printf("Error getting next subtask position: %v", err)
		http.Error(w, "Failed to add subtask", http.StatusInternalServerError)
		return
	}

	_, err = models.CreateSubtask(userID, parentID, title, estimatedMinutes, position)
	if err != nil {
		log.Printf("Error creating subtask: %v", err)
		http.Error(w, "Failed to add subtask", http.StatusInternalServerError)
		return
	}

	renderSubqueueContainer(w, r, parentID)
}

// ShowDecomposeModal returns the decompose modal HTML
func ShowDecomposeModal(w http.ResponseWriter, r *http.Request) {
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

	task, err := models.GetTaskByID(taskID)
	if err != nil || task.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	components.DecomposeModal(task).Render(r.Context(), w)
}

// CreateSubtasksFromDecompose creates multiple subtasks from the decompose modal
func CreateSubtasksFromDecompose(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	parentID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	parentTask, err := models.GetTaskByID(parentID)
	if err != nil || parentTask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	// Parse subtask titles from textarea (one per line)
	subtasksText := r.FormValue("subtasks_text")
	lines := strings.Split(subtasksText, "\n")

	position := 0
	for _, line := range lines {
		title := strings.TrimSpace(line)
		if title != "" {
			_, err := models.CreateSubtask(userID, parentID, title, nil, position)
			if err != nil {
				log.Printf("Error creating subtask: %v", err)
				continue
			}
			position++
		}
	}

	// Redirect to subqueue view
	w.Header().Set("HX-Redirect", "/tasks/"+strconv.Itoa(parentID)+"/subqueue")
}

// CompleteSubtask completes a subtask and checks if parent should auto-complete
func CompleteSubtask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	subtaskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	subtask, err := models.GetTaskByID(subtaskID)
	if err != nil || subtask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	// Ensure this is actually a subtask
	if !subtask.ParentTaskID.Valid {
		http.Error(w, "Task is not a subtask", http.StatusBadRequest)
		return
	}

	parentCompleted, parentID, err := models.CompleteSubtaskAndCheckParent(subtaskID)
	if err != nil {
		log.Printf("Error completing subtask: %v", err)
		http.Error(w, "Failed to complete subtask", http.StatusInternalServerError)
		return
	}

	if parentCompleted {
		// Parent was auto-completed, redirect to main queue
		w.Header().Set("HX-Redirect", "/")
		return
	}

	// Stay in subqueue view
	renderSubqueueContainer(w, r, parentID)
}

// BlockSubtask blocks a subtask
func BlockSubtask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	subtaskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	subtask, err := models.GetTaskByID(subtaskID)
	if err != nil || subtask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if !subtask.ParentTaskID.Valid {
		http.Error(w, "Task is not a subtask", http.StatusBadRequest)
		return
	}

	if err := models.BlockTask(subtaskID); err != nil {
		log.Printf("Error blocking subtask: %v", err)
		http.Error(w, "Failed to block subtask", http.StatusInternalServerError)
		return
	}

	renderSubqueueContainer(w, r, int(subtask.ParentTaskID.Int64))
}

// UnblockSubtask unblocks a subtask
func UnblockSubtask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	subtaskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	subtask, err := models.GetTaskByID(subtaskID)
	if err != nil || subtask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if !subtask.ParentTaskID.Valid {
		http.Error(w, "Task is not a subtask", http.StatusBadRequest)
		return
	}

	parentID := int(subtask.ParentTaskID.Int64)
	if err := models.UnblockSubtask(subtaskID, parentID); err != nil {
		log.Printf("Error unblocking subtask: %v", err)
		http.Error(w, "Failed to unblock subtask", http.StatusInternalServerError)
		return
	}

	renderSubqueueContainer(w, r, parentID)
}

// DeleteSubtask deletes a subtask
func DeleteSubtask(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	subtaskID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid task ID", http.StatusBadRequest)
		return
	}

	subtask, err := models.GetTaskByID(subtaskID)
	if err != nil || subtask.UserID != userID {
		http.Error(w, "Task not found", http.StatusNotFound)
		return
	}

	if !subtask.ParentTaskID.Valid {
		http.Error(w, "Task is not a subtask", http.StatusBadRequest)
		return
	}

	parentID := int(subtask.ParentTaskID.Int64)
	if err := models.DeleteTask(subtaskID); err != nil {
		log.Printf("Error deleting subtask: %v", err)
		http.Error(w, "Failed to delete subtask", http.StatusInternalServerError)
		return
	}

	renderSubqueueContainer(w, r, parentID)
}

// renderSubqueueContainer renders the subqueue container
func renderSubqueueContainer(w http.ResponseWriter, r *http.Request, parentID int) {
	subtasks, err := models.GetSubtasks(parentID)
	if err != nil {
		log.Printf("Error getting subtasks: %v", err)
		http.Error(w, "Failed to load subtasks", http.StatusInternalServerError)
		return
	}

	// Start the first subtask if not already started
	if len(subtasks) > 0 && !subtasks[0].StartedAt.Valid {
		if err := models.StartTask(subtasks[0].ID); err != nil {
			log.Printf("Error starting subtask: %v", err)
		}
		subtasks, _ = models.GetSubtasks(parentID)
	}

	blockedSubtasks, err := models.GetBlockedSubtasks(parentID)
	if err != nil {
		log.Printf("Error getting blocked subtasks: %v", err)
	}

	components.QueuesContainer(subtasks, blockedSubtasks, &parentID).Render(r.Context(), w)
}
