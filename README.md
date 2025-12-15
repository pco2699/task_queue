# TaskQueue

A minimalist task queue management system built with Go, htmx, and SQLite. Focus on one thing at a time and complete tasks sequentially.

## Features

- **Queue-based task management** - Treat your task list as a queue, not a list
- **Clean, focused UI** - Current task is highly visible, next tasks are clearly shown
- **Quick task operations** - Complete, skip, add, and delete tasks with htmx
- **User authentication** - Secure login and registration
- **Task tracking** - View completed tasks and statistics
- **Time estimates** - Optional time estimates for tasks
- **SQLite database** - Single file database, no separate daemon required

## Tech Stack

- **Backend**: Go 1.21+ with Chi router
- **Frontend**: htmx + hyperscript + TailwindCSS
- **Database**: SQLite with pure Go driver (modernc.org/sqlite)
- **Deployment**: Docker + Dokku ready

## Quick Start

### Development

1. Install dependencies:
```bash
go mod download
```

2. Run the application:
```bash
go run main.go
```

3. Open your browser to `http://localhost:5000`

### Environment Variables

- `DATABASE_PATH` - Path to SQLite database file (default: `./tasks.db`)
- `SESSION_SECRET` - Secret key for session cookies (required in production)
- `PORT` - Server port (default: `5000`)

## Docker Deployment

### Build and run with Docker:

```bash
docker build -t taskqueue .
docker run -p 5000:5000 \
  -e SESSION_SECRET=your-secret-key \
  -v $(pwd)/data:/data \
  taskqueue
```

## Dokku Deployment

### On your Dokku server:

```bash
# Create app
dokku apps:create taskqueue

# Create persistent storage for SQLite
dokku storage:ensure-directory taskqueue
dokku storage:mount taskqueue /var/lib/dokku/data/storage/taskqueue:/data

# Set environment variables
dokku config:set taskqueue SESSION_SECRET=$(openssl rand -base64 32)
dokku config:set taskqueue DATABASE_PATH=/data/tasks.db

# Enable HTTPS (optional)
dokku letsencrypt:enable taskqueue
```

### Deploy from local machine:

```bash
git remote add dokku dokku@your-server:taskqueue
git push dokku main
```

## Project Structure

```
taskqueue/
├── main.go                 # Entry point
├── go.mod
├── go.sum
├── Dockerfile
├── handlers/
│   ├── auth.go            # Authentication handlers
│   ├── tasks.go           # Task handlers
│   └── middleware.go      # Auth middleware
├── models/
│   ├── user.go            # User model
│   └── task.go            # Task model
├── db/
│   ├── db.go              # Database connection
│   └── migrations/
│       └── 001_init.sql   # Initial schema
└── templates/
    ├── base.html
    ├── login.html
    ├── register.html
    ├── index.html
    └── partials/
        └── task_queue.html
```

## Database Schema

The application uses two main tables:

- `users` - User accounts with bcrypt password hashing
- `tasks` - Tasks with position-based queue ordering

See `db/migrations/001_init.sql` for the complete schema.

## Usage

1. **Register/Login** - Create an account or sign in
2. **Add tasks** - Enter task title and optional time estimate
3. **Complete current task** - Click "Complete" when done
4. **Skip task** - Move current task to end of queue if blocked
5. **View progress** - See completed tasks and statistics

## License

MIT
