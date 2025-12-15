# TaskQueue - Task Queue Management System MVP Specification

## Concept
Treat your task list as a queue, not a list. Focus on one thing at a time and complete tasks sequentially.

---

## Core Features

### 1. Task Queue Display

**UI Layout:**
```
┌─────────────────────────────┐
│ 🎯 Current Task            │ ← Highly visible (large, colored)
│  "Write API specification" │
│  Est: 30min | Started: 2:30│
│  [Complete] [Skip]         │
└─────────────────────────────┘

┌─────────────────────────────┐
│ Next                       │ ← Medium emphasis
│  "Write Dockerfile"        │
│  Est: 1 hour               │
│  [↑] [↓] [Edit]           │
└─────────────────────────────┘

┌─────────────────────────────┐
│ After That                 │
│  "Implement auth"          │
│  Est: 2 hours              │
│  [↑] [↓] [Edit]           │
└─────────────────────────────┘

▼ 3 more tasks (click to expand)
```

### 2. Add Task
- Title (required)
- Estimated time (optional: 15min/30min/1h/2h/4h/1day)
- Insert position: End of queue or "next" position

### 3. Task Operations
- **Complete**: Remove from queue → Move to completed list → Next task automatically becomes current
- **Skip**: Move to end of queue (for blocked tasks)
- **Reorder**: Drag & drop or ↑↓ buttons

### 4. Completion History
- Today's completed tasks
- Simple stats: X completed today, Y total completed

---

## Tech Stack

### Backend
- **Go 1.21+**
  - `net/http` standard library (or Chi router)
  - `html/template` template engine
  - `modernc.org/sqlite` SQLite driver (pure Go, no CGO)
  - `golang.org/x/crypto/bcrypt` password hashing
  - Session management: `gorilla/sessions`

### Frontend
- **htmx** - Dynamic UI with plain HTML
- **hyperscript** - Client-side interactions and behaviors
- **TailwindCSS** - Styling (CDN version is fine)
- **SortableJS** - Drag & drop

### Database
- **SQLite 3**
  - Driver: `modernc.org/sqlite` (pure Go, no CGO required)
  - Single file database
  - No separate daemon required
  - Perfect for single-user MVP

### Deployment
- **Dokku**
  - Heroku-style git push deployment
  - Go single binary makes it easy

---

## Data Model

```sql
-- users
CREATE TABLE users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT UNIQUE NOT NULL,
  password_hash TEXT NOT NULL,
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- tasks
CREATE TABLE tasks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  title TEXT NOT NULL,
  estimated_minutes INTEGER,
  position INTEGER NOT NULL, -- Queue position (0 is first)
  status TEXT DEFAULT 'queued', -- queued/completed/skipped
  started_at DATETIME,
  completed_at DATETIME,
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX idx_tasks_user_position ON tasks(user_id, position) WHERE status = 'queued';
CREATE INDEX idx_tasks_completed ON tasks(user_id, completed_at) WHERE status = 'completed';
```

---

## Routing Design

```go
// Public routes
GET  /login                  // Login page
POST /login                  // Login handler
GET  /register               // Registration page
POST /register               // Registration handler
POST /logout                 // Logout handler

// Authenticated routes
GET  /                       // Main page (task queue display)
POST /tasks                  // Add task (htmx POST → returns new task HTML)
DELETE /tasks/:id            // Delete task

// htmx endpoints (return HTML fragments)
POST   /tasks/:id/complete   // Complete → returns updated queue HTML
POST   /tasks/:id/skip       // Skip → returns updated queue HTML
POST   /tasks/reorder        // Reorder → returns updated queue HTML
PATCH  /tasks/:id            // Edit task → returns updated task HTML

GET    /tasks/completed      // Completed history partial
GET    /tasks/stats          // Stats partial
```

---

## htmx Implementation Examples

### Complete Task Button
```html
<button 
  hx-post="/tasks/{{ .ID }}/complete"
  hx-target="#task-queue"
  hx-swap="outerHTML"
  class="bg-green-500 text-white px-4 py-2 rounded">
  Complete
</button>
```

### Add Task Form
```html
<form 
  hx-post="/tasks"
  hx-target="#task-queue"
  hx-swap="outerHTML"
  _="on htmx:afterRequest reset() me">
  <input type="text" name="title" required placeholder="Task name">
  <select name="estimated_minutes">
    <option value="">No estimate</option>
    <option value="15">15 min</option>
    <option value="30">30 min</option>
    <option value="60">1 hour</option>
    <option value="120">2 hours</option>
  </select>
  <button type="submit">Add</button>
</form>
```

### Drag & Drop (SortableJS + htmx)
```html
<div id="task-queue" class="sortable">
  {{ range .Tasks }}
    <div class="task-item" data-id="{{ .ID }}">...</div>
  {{ end }}
</div>

<script>
new Sortable(document.getElementById('task-queue'), {
  onEnd: function(evt) {
    const ids = Array.from(evt.to.children).map(el => el.dataset.id);
    htmx.ajax('POST', '/tasks/reorder', {
      values: { task_ids: ids },
      target: '#task-queue',
      swap: 'outerHTML'
    });
  }
});
</script>
```

### Base Template (templates/base.html)
```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>TaskQueue</title>
  
  <!-- TailwindCSS -->
  <script src="https://cdn.tailwindcss.com"></script>
  
  <!-- htmx -->
  <script src="https://unpkg.com/htmx.org@1.9.10"></script>
  
  <!-- hyperscript -->
  <script src="https://unpkg.com/hyperscript.org@0.9.12"></script>
  
  <!-- SortableJS -->
  <script src="https://cdn.jsdelivr.net/npm/sortablejs@1.15.0/Sortable.min.js"></script>
</head>
<body class="bg-gray-50">
  {{ template "content" . }}
</body>
</html>
```

---

## Project Structure

```
taskqueue/
├── main.go                 # Entry point
├── go.mod
├── go.sum
├── Dockerfile
├── handlers/
│   ├── auth.go            # Auth handlers
│   ├── tasks.go           # Task handlers
│   └── middleware.go      # Auth middleware
├── models/
│   ├── user.go
│   └── task.go
├── db/
│   ├── db.go              # DB connection
│   └── migrations/        # Migration SQL
│       └── 001_init.sql
└── templates/
    ├── base.html          # Base layout
    ├── login.html
    ├── register.html
    ├── index.html         # Main page
    └── partials/
        ├── task_queue.html     # Full queue
        ├── current_task.html   # Current task
        ├── task_item.html      # Individual task
        ├── completed.html      # Completed history
        └── stats.html          # Statistics
```

---

## Dockerfile

```dockerfile
FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o taskqueue .

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/taskqueue .
COPY --from=builder /app/templates ./templates

# Create data directory for SQLite
RUN mkdir -p /data

EXPOSE 5000
CMD ["./taskqueue"]
```

---

## Environment Variables

```bash
DATABASE_PATH=/data/tasks.db  # SQLite database file path
SESSION_SECRET=random-secret-key-here
PORT=5000  # Automatically set by Dokku
```

---

## Dokku Deployment Steps

### Setup on VPS
```bash
# On Dokku server
dokku apps:create taskqueue

# Create persistent storage for SQLite database
dokku storage:ensure-directory taskqueue
dokku storage:mount taskqueue /var/lib/dokku/data/storage/taskqueue:/data

# Set environment variables
dokku config:set taskqueue SESSION_SECRET=$(openssl rand -base64 32)
dokku config:set taskqueue DATABASE_PATH=/data/tasks.db

# Enable HTTPS (optional)
dokku letsencrypt:enable taskqueue
```

### Deploy from Local
```bash
git init
git add .
git commit -m "Initial commit"
git remote add dokku dokku@your-vps-ip:taskqueue
git push dokku main
```

Dokku will automatically:
1. Detect Dockerfile
2. Build the image
3. Inject environment variables
4. Start the container
5. Mount persistent storage for SQLite

### Backup SQLite Database
```bash
# Simple file copy
scp dokku@your-vps:/var/lib/dokku/data/storage/taskqueue/tasks.db ./backup-$(date +%Y%m%d).db
```

---

## UX Enhancements

### 1. Context Switch Prevention
Server-side check with htmx confirm attribute:
```go
// Warn if trying to skip within 5 minutes of starting a task
if task.StartedAt.Valid && time.Since(task.StartedAt.Time) < 5*time.Minute {
    // Return button with hx-confirm attribute
    return `<button hx-confirm="You just started this task. Skip anyway?" 
                    hx-post="/tasks/` + task.ID + `/skip">Skip</button>`
}
```

Or use hyperscript for client-side warning:
```html
<button 
  _="on click 
     if @data-started-recently 
       if not confirm('You just started this. Skip anyway?') 
         halt
     end"
  hx-post="/tasks/{{ .ID }}/skip"
  data-started-recently="{{ .StartedRecently }}">
  Skip
</button>
```

### 2. Completion Celebration
- Checkmark fade-in animation with CSS transitions
- Sound effect with hyperscript:
  ```html
  <button 
    _="on htmx:afterRequest 
       if detail.successful 
         call new Audio('/sounds/complete.mp3').play()"
    hx-post="/tasks/{{ .ID }}/complete">
    Complete
  </button>
  ```
- `🎉 5 completed!` message every 5 completions

### 3. Keyboard Shortcuts
Using hyperscript for clean declarative shortcuts:

```html
<!-- Space to complete current task -->
<button 
  _="on keyup[key=='Space'] from body trigger click"
  hx-post="/tasks/{{ .CurrentTask.ID }}/complete">
  Complete
</button>

<!-- 's' to skip current task -->
<button 
  _="on keyup[key=='s'] from body trigger click"
  hx-post="/tasks/{{ .CurrentTask.ID }}/skip">
  Skip
</button>

<!-- 'n' to focus on new task input -->
<input 
  id="new-task-input"
  _="on keyup[key=='n'] from body focus() me"
  type="text" 
  name="title" 
  placeholder="Task name">
```

---

## Out of Scope for MVP (Future Considerations)

- ❌ Tags/Categories
- ❌ Subtasks
- ❌ Calendar integration
- ❌ Sharing features
- ❌ Mobile app (PWA is possible)
- ❌ Notifications
- ❌ Recurring tasks

---

## Development Priorities

### Phase 1: Basic Features (1-2 days)
1. ✅ Authentication (register/login)
2. ✅ Add/display tasks
3. ✅ Complete tasks

### Phase 2: Core Experience (1 day)
4. ✅ Skip functionality
5. ✅ Reordering (drag & drop)
6. ✅ Highlight "current task"

### Phase 3: Polish (1 day)
7. ✅ Completion history
8. ✅ Statistics display
9. ✅ Edit/delete tasks

### Phase 4: Deployment (half day)
10. ✅ Dockerfile and deployment config
11. ✅ Production testing

---

## References

- **htmx**: https://htmx.org/
- **hyperscript**: https://hyperscript.org/
- **Go Chi Router**: https://github.com/go-chi/chi
- **modernc.org/sqlite**: https://gitlab.com/cznic/sqlite
- **Dokku**: https://dokku.com/
- **SortableJS**: https://sortablejs.github.io/Sortable/

---

## Summary

Benefits of Go + htmx + hyperscript + SQLite:
- 📦 Single binary for easy deployment (pure Go, no CGO!)
- ⚡ Fast server-side rendering
- 🎯 No JavaScript framework complexity
- 🔧 Flexible UI with templates
- 💾 Zero-config database (just a file!)
- ⌨️ Clean declarative interactions with hyperscript
- 🚀 Perfect for MVP - ship fast, iterate later

Start with something that works, then improve based on real usage!
