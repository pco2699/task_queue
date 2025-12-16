package models

import (
	"database/sql"
	"fmt"
	"taskqueue/db"
	"time"
)

var pst *time.Location

func init() {
	var err error
	pst, err = time.LoadLocation("America/Los_Angeles")
	if err != nil {
		// Fallback to UTC if PST can't be loaded
		pst = time.UTC
	}
}

type Task struct {
	ID               int
	UserID           int
	Title            string
	EstimatedMinutes sql.NullInt64
	Position         int
	Status           string
	StartedAt        sql.NullTime
	CompletedAt      sql.NullTime
	CreatedAt        time.Time
	ParentTaskID     sql.NullInt64 // NULL for main queue tasks, set for subtasks
	HasSubtasks      bool          // Computed field - true if task has subtasks
}

// EstimateDisplay returns a formatted estimate string for display
func (t *Task) EstimateDisplay() string {
	if !t.EstimatedMinutes.Valid {
		return ""
	}
	minutes := t.EstimatedMinutes.Int64
	if minutes < 60 {
		return fmt.Sprintf("Est: %d min", minutes)
	}
	return fmt.Sprintf("Est: %d hour", minutes/60)
}

// StartedDisplay returns a formatted started time string for display
func (t *Task) StartedDisplay() string {
	if !t.StartedAt.Valid {
		return ""
	}
	return fmt.Sprintf("Started: %s", t.StartedAt.Time.In(pst).Format("3:04 PM"))
}

// CreateTask creates a new task
func CreateTask(userID int, title string, estimatedMinutes *int, position int) (*Task, error) {
	var estMin sql.NullInt64
	if estimatedMinutes != nil {
		estMin = sql.NullInt64{Int64: int64(*estimatedMinutes), Valid: true}
	}

	result, err := db.DB.Exec(
		"INSERT INTO tasks (user_id, title, estimated_minutes, position, status) VALUES (?, ?, ?, ?, 'queued')",
		userID, title, estMin, position,
	)
	if err != nil {
		return nil, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &Task{
		ID:               int(id),
		UserID:           userID,
		Title:            title,
		EstimatedMinutes: estMin,
		Position:         position,
		Status:           "queued",
		CreatedAt:        time.Now(),
	}, nil
}

// GetQueuedTasks retrieves all queued main tasks (not subtasks) for a user ordered by position
func GetQueuedTasks(userID int) ([]*Task, error) {
	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE user_id = ? AND status = 'queued' AND parent_task_id IS NULL ORDER BY position",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// GetCompletedTasksToday retrieves completed tasks for today (PST)
func GetCompletedTasksToday(userID int) ([]*Task, error) {
	// Get today's date in PST
	now := time.Now().In(pst)
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, pst)
	endOfDay := startOfDay.Add(24 * time.Hour)

	// Convert to UTC for database comparison (SQLite stores in UTC)
	startUTC := startOfDay.UTC()
	endUTC := endOfDay.UTC()

	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE user_id = ? AND status = 'completed' AND completed_at >= ? AND completed_at < ? ORDER BY completed_at DESC",
		userID, startUTC.Format("2006-01-02 15:04:05"), endUTC.Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// GetAllCompletedTasks retrieves all completed tasks for a user
func GetAllCompletedTasks(userID int) ([]*Task, error) {
	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE user_id = ? AND status = 'completed' ORDER BY completed_at DESC LIMIT 100",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// GetTaskByID retrieves a task by ID
func GetTaskByID(id int) (*Task, error) {
	task := &Task{}
	err := db.DB.QueryRow(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE id = ?",
		id,
	).Scan(
		&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
		&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
	)
	if err != nil {
		return nil, err
	}

	return task, nil
}

// CompleteTask marks a task as completed
func CompleteTask(id int) error {
	_, err := db.DB.Exec(
		"UPDATE tasks SET status = 'completed', completed_at = CURRENT_TIMESTAMP WHERE id = ?",
		id,
	)
	return err
}

// BlockTask moves a task to the blocked status
func BlockTask(id int) error {
	_, err := db.DB.Exec(
		"UPDATE tasks SET status = 'blocked', started_at = NULL WHERE id = ?",
		id,
	)
	return err
}

// UnblockTask moves a blocked task back to the front of the queue
func UnblockTask(id, userID int) error {
	// Shift all queued tasks positions up by 1
	_, err := db.DB.Exec(
		"UPDATE tasks SET position = position + 1 WHERE user_id = ? AND status = 'queued'",
		userID,
	)
	if err != nil {
		return err
	}

	// Set the unblocked task to position 0 and status queued
	_, err = db.DB.Exec(
		"UPDATE tasks SET status = 'queued', position = 0 WHERE id = ?",
		id,
	)
	return err
}

// GetBlockedTasks retrieves all blocked main tasks (not subtasks) for a user
func GetBlockedTasks(userID int) ([]*Task, error) {
	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE user_id = ? AND status = 'blocked' AND parent_task_id IS NULL ORDER BY created_at DESC",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// UpdateTaskPositions updates positions for multiple tasks
func UpdateTaskPositions(taskIDs []int) error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for i, taskID := range taskIDs {
		_, err := tx.Exec("UPDATE tasks SET position = ? WHERE id = ?", i, taskID)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// StartTask marks when a task is started
func StartTask(id int) error {
	_, err := db.DB.Exec(
		"UPDATE tasks SET started_at = CURRENT_TIMESTAMP WHERE id = ? AND started_at IS NULL",
		id,
	)
	return err
}

// UpdateTask updates a task's title and estimated minutes
func UpdateTask(id int, title string, estimatedMinutes *int) error {
	var estMin sql.NullInt64
	if estimatedMinutes != nil {
		estMin = sql.NullInt64{Int64: int64(*estimatedMinutes), Valid: true}
	}

	_, err := db.DB.Exec(
		"UPDATE tasks SET title = ?, estimated_minutes = ? WHERE id = ?",
		title, estMin, id,
	)
	return err
}

// DeleteTask deletes a task
func DeleteTask(id int) error {
	_, err := db.DB.Exec("DELETE FROM tasks WHERE id = ?", id)
	return err
}

// GetTotalCompletedCount returns total completed tasks for a user
func GetTotalCompletedCount(userID int) (int, error) {
	var count int
	err := db.DB.QueryRow(
		"SELECT COUNT(*) FROM tasks WHERE user_id = ? AND status = 'completed'",
		userID,
	).Scan(&count)
	return count, err
}

// GetNextPosition returns the next available position for a user's main queue
func GetNextPosition(userID int) (int, error) {
	var maxPos sql.NullInt64
	err := db.DB.QueryRow(
		"SELECT MAX(position) FROM tasks WHERE user_id = ? AND status = 'queued' AND parent_task_id IS NULL",
		userID,
	).Scan(&maxPos)
	if err != nil {
		return 0, err
	}

	if !maxPos.Valid {
		return 0, nil
	}
	return int(maxPos.Int64) + 1, nil
}

// ============== Subtask Functions ==============

// CreateSubtask creates a new subtask under a parent task
func CreateSubtask(userID int, parentTaskID int, title string, estimatedMinutes *int, position int) (*Task, error) {
	var estMin sql.NullInt64
	if estimatedMinutes != nil {
		estMin = sql.NullInt64{Int64: int64(*estimatedMinutes), Valid: true}
	}

	result, err := db.DB.Exec(
		"INSERT INTO tasks (user_id, title, estimated_minutes, position, status, parent_task_id) VALUES (?, ?, ?, ?, 'queued', ?)",
		userID, title, estMin, position, parentTaskID,
	)
	if err != nil {
		return nil, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &Task{
		ID:               int(id),
		UserID:           userID,
		Title:            title,
		EstimatedMinutes: estMin,
		Position:         position,
		Status:           "queued",
		ParentTaskID:     sql.NullInt64{Int64: int64(parentTaskID), Valid: true},
		CreatedAt:        time.Now(),
	}, nil
}

// GetSubtasks retrieves all queued subtasks for a parent task ordered by position
func GetSubtasks(parentTaskID int) ([]*Task, error) {
	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE parent_task_id = ? AND status = 'queued' ORDER BY position",
		parentTaskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// GetBlockedSubtasks retrieves all blocked subtasks for a parent task
func GetBlockedSubtasks(parentTaskID int) ([]*Task, error) {
	rows, err := db.DB.Query(
		"SELECT id, user_id, title, estimated_minutes, position, status, started_at, completed_at, created_at, parent_task_id FROM tasks WHERE parent_task_id = ? AND status = 'blocked' ORDER BY created_at DESC",
		parentTaskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		task := &Task{}
		err := rows.Scan(
			&task.ID, &task.UserID, &task.Title, &task.EstimatedMinutes,
			&task.Position, &task.Status, &task.StartedAt, &task.CompletedAt, &task.CreatedAt, &task.ParentTaskID,
		)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}

// HasSubtasks checks if a task has any non-completed subtasks
func HasSubtasks(taskID int) (bool, error) {
	var count int
	err := db.DB.QueryRow(
		"SELECT COUNT(*) FROM tasks WHERE parent_task_id = ? AND status != 'completed'",
		taskID,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// AreAllSubtasksCompleted checks if all subtasks of a parent task are completed
func AreAllSubtasksCompleted(parentTaskID int) (bool, error) {
	var count int
	err := db.DB.QueryRow(
		"SELECT COUNT(*) FROM tasks WHERE parent_task_id = ? AND status != 'completed'",
		parentTaskID,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

// GetNextSubtaskPosition returns the next available position for a subtask in a parent's subqueue
func GetNextSubtaskPosition(parentTaskID int) (int, error) {
	var maxPos sql.NullInt64
	err := db.DB.QueryRow(
		"SELECT MAX(position) FROM tasks WHERE parent_task_id = ? AND status = 'queued'",
		parentTaskID,
	).Scan(&maxPos)
	if err != nil {
		return 0, err
	}

	if !maxPos.Valid {
		return 0, nil
	}
	return int(maxPos.Int64) + 1, nil
}

// PopulateHasSubtasks populates the HasSubtasks field for a slice of tasks
func PopulateHasSubtasks(tasks []*Task) error {
	for _, task := range tasks {
		hasSubtasks, err := HasSubtasks(task.ID)
		if err != nil {
			return err
		}
		task.HasSubtasks = hasSubtasks
	}
	return nil
}

// UnblockSubtask moves a blocked subtask back to the front of its subqueue
func UnblockSubtask(id, parentTaskID int) error {
	// Shift all queued subtasks positions up by 1
	_, err := db.DB.Exec(
		"UPDATE tasks SET position = position + 1 WHERE parent_task_id = ? AND status = 'queued'",
		parentTaskID,
	)
	if err != nil {
		return err
	}

	// Set the unblocked subtask to position 0 and status queued
	_, err = db.DB.Exec(
		"UPDATE tasks SET status = 'queued', position = 0 WHERE id = ?",
		id,
	)
	return err
}

// CompleteSubtaskAndCheckParent completes a subtask and checks if the parent task should auto-complete
// Returns whether the parent was also completed
func CompleteSubtaskAndCheckParent(subtaskID int) (parentCompleted bool, parentID int, err error) {
	// Get the subtask to find its parent
	task, err := GetTaskByID(subtaskID)
	if err != nil {
		return false, 0, err
	}

	if !task.ParentTaskID.Valid {
		return false, 0, fmt.Errorf("task %d is not a subtask", subtaskID)
	}

	parentID = int(task.ParentTaskID.Int64)

	// Complete the subtask
	err = CompleteTask(subtaskID)
	if err != nil {
		return false, parentID, err
	}

	// Check if all subtasks are completed
	allDone, err := AreAllSubtasksCompleted(parentID)
	if err != nil {
		return false, parentID, err
	}

	if allDone {
		// Auto-complete the parent task
		err = CompleteTask(parentID)
		if err != nil {
			return false, parentID, err
		}
		return true, parentID, nil
	}

	return false, parentID, nil
}
