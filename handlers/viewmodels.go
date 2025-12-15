package handlers

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"taskqueue/models"
)

// TaskViewModel represents a single task for display
type TaskViewModel struct {
	ID              int
	Title           string
	EstimateDisplay string
	StartedDisplay  string
}

// RemainingViewModel represents the remaining tasks count
type RemainingViewModel struct {
	RemainingText string
}

// prepareTaskViewModel converts a task model to a view model
func prepareTaskViewModel(task *models.Task) *TaskViewModel {
	vm := &TaskViewModel{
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

// renderTaskComponent renders a single task component
func renderTaskComponent(templateName string, data interface{}) (string, error) {
	tmpl, err := template.New(templateName).Funcs(templateFuncs()).ParseFiles("templates/partials/" + templateName)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// composeTaskQueueHTML composes the task queue HTML from components
func composeTaskQueueHTML(tasks []*models.Task) (template.HTML, error) {
	var htmlParts []string

	// Handle empty state
	if len(tasks) == 0 {
		emptyHTML, err := renderTaskComponent("task_empty.html", nil)
		if err != nil {
			return "", err
		}
		htmlParts = append(htmlParts, emptyHTML)
	} else {
		// Render current task
		if len(tasks) > 0 {
			currentVM := prepareTaskViewModel(tasks[0])
			currentHTML, err := renderTaskComponent("task_current.html", currentVM)
			if err != nil {
				return "", err
			}
			htmlParts = append(htmlParts, currentHTML)
		}

		// Render next task
		if len(tasks) > 1 {
			nextVM := prepareTaskViewModel(tasks[1])
			nextHTML, err := renderTaskComponent("task_next.html", nextVM)
			if err != nil {
				return "", err
			}
			htmlParts = append(htmlParts, nextHTML)
		}

		// Render after that task
		if len(tasks) > 2 {
			afterThatVM := prepareTaskViewModel(tasks[2])
			afterThatHTML, err := renderTaskComponent("task_after_that.html", afterThatVM)
			if err != nil {
				return "", err
			}
			htmlParts = append(htmlParts, afterThatHTML)
		}

		// Render remaining count
		if len(tasks) > 3 {
			remainingCount := len(tasks) - 3
			remainingText := fmt.Sprintf("%d more task", remainingCount)
			if remainingCount > 1 {
				remainingText += "s"
			}
			remainingText += " in queue"

			remainingVM := &RemainingViewModel{RemainingText: remainingText}
			remainingHTML, err := renderTaskComponent("task_remaining.html", remainingVM)
			if err != nil {
				return "", err
			}
			htmlParts = append(htmlParts, remainingHTML)
		}
	}

	return template.HTML(strings.Join(htmlParts, "\n")), nil
}
