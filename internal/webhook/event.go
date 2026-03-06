package webhook

import "time"

const (
	// SchemaVersion identifies the webhook payload schema version.
	SchemaVersion = "1.0"
)

// EventName identifies a webhook event type.
type EventName string

const (
	EventServiceStarted         EventName = "service.started"
	EventServiceStopping        EventName = "service.stopping"
	EventServiceStopped         EventName = "service.stopped"
	EventUsersReloaded          EventName = "users.reloaded"
	EventServiceHeartbeat       EventName = "service.heartbeat"
	EventRecordingStarted       EventName = "recording.started"
	EventRecordingStartFailed   EventName = "recording.start_failed"
	EventRecordingStopRequested EventName = "recording.stop_requested"
	EventRecordingExited        EventName = "recording.exited"
	EventRecordingCompleted     EventName = "recording.completed"
	EventRecordingFailed        EventName = "recording.failed"
	EventPostprocessStarted     EventName = "postprocess.started"
	EventPostprocessCompleted   EventName = "postprocess.completed"
	EventPostprocessFailed      EventName = "postprocess.failed"
)

// Event is the input model callers pass to the sender.
type Event struct {
	Name        EventName
	EventID     string
	OccurredAt  time.Time
	Correlation Correlation
	Data        any
}

// Source describes the emitting service instance.
type Source struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Host    string `json:"host"`
}

// Correlation ties related lifecycle events together.
type Correlation struct {
	RecordingID string `json:"recording_id,omitempty"`
	StreamID    string `json:"stream_id,omitempty"`
	UserLogin   string `json:"user_login,omitempty"`
}

// Envelope is the serialized webhook body.
type Envelope struct {
	SchemaVersion string      `json:"schema_version"`
	Event         string      `json:"event"`
	EventID       string      `json:"event_id"`
	OccurredAt    string      `json:"occurred_at"`
	Source        Source      `json:"source"`
	Correlation   Correlation `json:"correlation,omitempty"`
	Data          any         `json:"data,omitempty"`
}

// ErrorData carries structured errors for receiver-side handling.
type ErrorData struct {
	Kind      string `json:"kind"`
	Message   string `json:"message"`
	Retriable bool   `json:"retriable"`
}

// UserData carries user identity information.
type UserData struct {
	ID          string `json:"id,omitempty"`
	Login       string `json:"login,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

// StreamData carries stream metadata when available.
type StreamData struct {
	ID        string `json:"id,omitempty"`
	UserID    string `json:"user_id,omitempty"`
	UserLogin string `json:"user_login,omitempty"`
	UserName  string `json:"user_name,omitempty"`
	GameID    string `json:"game_id,omitempty"`
	GameName  string `json:"game_name,omitempty"`
	Title     string `json:"title,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
}

// RecordingData carries recording process metadata.
type RecordingData struct {
	ID         string `json:"id,omitempty"`
	StreamID   string `json:"stream_id,omitempty"`
	OutputPath string `json:"output_path,omitempty"`
	Quality    string `json:"quality,omitempty"`
	PID        int    `json:"pid,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
}

// ServiceStartedData is emitted when the service starts.
type ServiceStartedData struct {
	PollInterval       string `json:"poll_interval"`
	RecordDir          string `json:"record_dir"`
	PostprocessEnabled bool   `json:"postprocess_enabled"`
	TrackedUserCount   int    `json:"tracked_user_count"`
}

// ServiceStoppingData is emitted when shutdown begins.
type ServiceStoppingData struct {
	Reason               string `json:"reason"`
	ActiveRecordingCount int    `json:"active_recording_count"`
}

// ServiceStoppedData is emitted once shutdown finishes.
type ServiceStoppedData struct {
	RemainingActiveRecordings int    `json:"remaining_active_recordings"`
	DroppedEventCount         uint64 `json:"dropped_event_count"`
}

// UsersReloadedData describes the user file delta.
type UsersReloadedData struct {
	TotalUsers   int      `json:"total_users"`
	AddedUsers   []string `json:"added_users"`
	RemovedUsers []string `json:"removed_users"`
}

// RecordingStartedData describes a successful recording start.
type RecordingStartedData struct {
	Stage      string        `json:"stage"`
	IsTerminal bool          `json:"is_terminal"`
	User       UserData      `json:"user"`
	Stream     StreamData    `json:"stream"`
	Recording  RecordingData `json:"recording"`
}

// RecordingStartFailedData describes a failed recording start attempt.
type RecordingStartFailedData struct {
	Stage               string     `json:"stage"`
	IsTerminal          bool       `json:"is_terminal"`
	User                UserData   `json:"user"`
	Stream              StreamData `json:"stream"`
	AttemptedOutputPath string     `json:"attempted_output_path,omitempty"`
	Error               ErrorData  `json:"error"`
}

// RecordingStopRequestedData describes an explicit stop request.
type RecordingStopRequestedData struct {
	Stage       string `json:"stage"`
	IsTerminal  bool   `json:"is_terminal"`
	Reason      string `json:"reason"`
	UserLogin   string `json:"user_login"`
	RecordingID string `json:"recording_id"`
}

// ExitData describes process exit details.
type ExitData struct {
	Status   string `json:"status"`
	ExitCode int    `json:"exit_code"`
	Signal   string `json:"signal,omitempty"`
}

// RecordingExitedData captures streamlink process completion.
type RecordingExitedData struct {
	Stage           string     `json:"stage"`
	IsTerminal      bool       `json:"is_terminal"`
	UserLogin       string     `json:"user_login"`
	RecordingID     string     `json:"recording_id"`
	OutputPath      string     `json:"output_path"`
	DurationSeconds int64      `json:"duration_seconds"`
	Exit            ExitData   `json:"exit"`
	Error           *ErrorData `json:"error,omitempty"`
}

// PostprocessStartedData is emitted when ffmpeg remux starts.
type PostprocessStartedData struct {
	Stage       string `json:"stage"`
	IsTerminal  bool   `json:"is_terminal"`
	UserLogin   string `json:"user_login"`
	RecordingID string `json:"recording_id"`
	InputPath   string `json:"input_path"`
	Format      string `json:"format"`
}

// PostprocessCompletedData is emitted when remux succeeds.
type PostprocessCompletedData struct {
	Stage       string `json:"stage"`
	IsTerminal  bool   `json:"is_terminal"`
	UserLogin   string `json:"user_login"`
	RecordingID string `json:"recording_id"`
	InputPath   string `json:"input_path"`
	OutputPath  string `json:"output_path"`
	Format      string `json:"format"`
	Skipped     bool   `json:"skipped,omitempty"`
}

// PostprocessFailedData is emitted when remux fails.
type PostprocessFailedData struct {
	Stage       string    `json:"stage"`
	IsTerminal  bool      `json:"is_terminal"`
	UserLogin   string    `json:"user_login"`
	RecordingID string    `json:"recording_id"`
	InputPath   string    `json:"input_path"`
	Format      string    `json:"format"`
	Error       ErrorData `json:"error"`
}

// RecordingCompletedData is emitted for terminal success.
type RecordingCompletedData struct {
	Stage              string `json:"stage"`
	IsTerminal         bool   `json:"is_terminal"`
	UserLogin          string `json:"user_login"`
	RecordingID        string `json:"recording_id"`
	FinalOutputPath    string `json:"final_output_path"`
	DurationSeconds    int64  `json:"duration_seconds"`
	PostprocessEnabled bool   `json:"postprocess_enabled"`
}

// RecordingFailedData is emitted for terminal failure.
type RecordingFailedData struct {
	Stage              string    `json:"stage"`
	IsTerminal         bool      `json:"is_terminal"`
	UserLogin          string    `json:"user_login"`
	RecordingID        string    `json:"recording_id"`
	FinalOutputPath    string    `json:"final_output_path,omitempty"`
	DurationSeconds    int64     `json:"duration_seconds"`
	PostprocessEnabled bool      `json:"postprocess_enabled"`
	Error              ErrorData `json:"error"`
}

// HeartbeatEntry represents one active unit of work.
type HeartbeatEntry struct {
	UserLogin       string `json:"user_login"`
	RecordingID     string `json:"recording_id"`
	StreamID        string `json:"stream_id,omitempty"`
	OutputPath      string `json:"output_path"`
	PID             int    `json:"pid"`
	Status          string `json:"status"`
	StartedAt       string `json:"started_at,omitempty"`
	DurationSeconds int64  `json:"duration_seconds"`
}

// HeartbeatCounts summarizes active operations.
type HeartbeatCounts struct {
	Recording    int `json:"recording"`
	Postprocess  int `json:"postprocess"`
	TrackedUsers int `json:"tracked_users"`
}

// HeartbeatData is the periodic full-state snapshot.
type HeartbeatData struct {
	ActiveRecordings     []HeartbeatEntry `json:"active_recordings"`
	ActivePostprocessing []HeartbeatEntry `json:"active_postprocessing"`
	Counts               HeartbeatCounts  `json:"counts"`
	ServiceUptimeSeconds int64            `json:"service_uptime_seconds"`
	IsIdle               bool             `json:"is_idle"`
}
