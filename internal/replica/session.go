package replica

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// SessionState is the life of a session of the application (HU-REP-01 to 06).
type SessionState string

// Session states.
const (
	// StateWaiting is a session in the queue because the maximum is reached (CA-REP-05.1).
	StateWaiting SessionState = "waiting"
	// StatePreparing is a session whose database and container are being made (CA-REP-01.2).
	StatePreparing SessionState = "preparing"
	// StateReady is a session that serves the application.
	StateReady SessionState = "ready"
	// StateFailed is a session whose preparation failed.
	StateFailed SessionState = "failed"
	// StateClosed is a session that was closed or reset.
	StateClosed SessionState = "closed"
	// StateExpired is a session closed for inactivity; the next one shows a notice (CA-REP-06.2).
	StateExpired SessionState = "expired"
)

// ErrUnknownRole reports a role that is not among the published roles.
var ErrUnknownRole = errors.New("replica: unknown role")

// RoleLogin is a role of the replica with the test user that logs in with it (ADR-012).
type RoleLogin struct {
	Name     string `json:"name"`
	Login    string `json:"login,omitempty"`
	Password string `json:"password,omitempty"`
}

// AppSession is the view of a session that the HTTP handlers use.
type AppSession struct {
	ID string
	// Key names the resources of this session (Key); a reset gets a new key, so a late cleanup of the
	// old resources never touches the new ones.
	Key      string
	Role     string
	State    SessionState
	Upstream string
	// Position is the place in the queue of a waiting session, from 1.
	Position int
	// Notice is set when the previous session of the client was closed for inactivity.
	Notice bool
	// Cookies are the cookies of the login of the application, still to be given to the browser.
	Cookies []*http.Cookie
	// Prepare is how long the preparation took (CA-REP-01.3).
	Prepare time.Duration
	Err     string
}

// Backend makes and removes the resources of a session: its database clone and its container.
type Backend interface {
	// Prepare makes the resources of the session named key and returns the URL of its application
	// once it answers.
	Prepare(ctx context.Context, key string) (string, error)
	// Destroy removes every resource of the session named key; missing resources are not an error.
	Destroy(ctx context.Context, key string) error
}

// Authenticator logs a role in to the application at upstream and returns the cookies of its session.
type Authenticator interface {
	Login(ctx context.Context, upstream string, role RoleLogin) ([]*http.Cookie, error)
}

// ManagerConfig configures a session Manager.
type ManagerConfig struct {
	// MaxSessions bounds the sessions that are preparing or ready; 0 means no limit.
	MaxSessions int
	// IdleTimeout closes a ready session without requests for that long; 0 never closes.
	IdleTimeout time.Duration
	// Roles are the published roles with their test users; the first is the default unless DefaultRole.
	Roles       []RoleLogin
	DefaultRole string
	// Workers is how many sessions are prepared at once; 0 means 2. Preparing runs apart from the
	// requests of the sessions already open, so they do not slow down (CA-REP-05.2).
	Workers int
}

// Manager opens, resets and closes the sessions of the application.
type Manager struct {
	cfg     ManagerConfig
	backend Backend
	auth    Authenticator
	store   *Access
	clock   Clock
	logger  *slog.Logger
	// OnClose is called with the ID of each closed session, such as to forget the conversation of the
	// agent (HU-AGE-09).
	OnClose func(id string)

	mu       sync.Mutex
	gen      int
	sessions map[string]*appSession
	queue    []string
	work     chan string
}

type appSession struct {
	AppSession
	lastSeen time.Time
}

// NewManager returns a manager; Run must be running for sessions to be prepared.
func NewManager(cfg ManagerConfig, backend Backend, auth Authenticator, store *Access, clock Clock,
	logger *slog.Logger) (*Manager, error) {
	if backend == nil || auth == nil || store == nil {
		return nil, fmt.Errorf("%w: sessions need a backend, an authenticator and the state", ErrInvalidOptions)
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 2
	}
	if cfg.DefaultRole == "" && len(cfg.Roles) > 0 {
		cfg.DefaultRole = cfg.Roles[0].Name
	}
	if clock == nil {
		clock = SystemClock{}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Manager{cfg: cfg, backend: backend, auth: auth, store: store, clock: clock, logger: logger,
		sessions: map[string]*appSession{}, work: make(chan string, 1024)}, nil
}

// Key returns the name of the resources of generation gen of a session: SessionPrefix, a hash of its ID
// (the ID of the cookie is not a valid container or database name) and the generation.
func Key(id string, gen int) string {
	sum := sha256.Sum256([]byte(id))
	return SessionPrefix + hex.EncodeToString(sum[:8]) + "g" + strconv.Itoa(gen)
}

// Roles returns the published roles, without their credentials.
func (m *Manager) Roles() []string {
	names := make([]string, 0, len(m.cfg.Roles))
	for _, r := range m.cfg.Roles {
		names = append(names, r.Name)
	}
	return names
}

// RoleOf returns the role of the session id; empty when it has none.
func (m *Manager) RoleOf(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil {
		return s.Role
	}
	return ""
}

// Run prepares the queued sessions and closes the idle ones until ctx is done; every holds the period
// of the idle check. Sessions left by a previous run are closed first.
func (m *Manager) Run(ctx context.Context, every time.Duration) error {
	if err := m.cleanup(ctx); err != nil {
		return err
	}
	var wg sync.WaitGroup
	for range m.cfg.Workers {
		wg.Go(func() { m.worker(ctx) })
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-tick.C:
			m.Reap(ctx)
		}
	}
}

func (m *Manager) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-m.work:
			m.prepare(ctx, id)
		}
	}
}

// Ensure returns the session of id, opening it when it does not exist or was closed (CA-REP-01.1).
// A ready session counts the request as activity.
func (m *Manager) Ensure(ctx context.Context, id string) AppSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil || s.State == StateClosed || s.State == StateExpired {
		notice := s != nil && s.State == StateExpired
		if s == nil {
			notice = m.store.wasExpired(ctx, id)
		}
		role := m.cfg.DefaultRole
		if s != nil && s.Role != "" {
			role = s.Role
		}
		m.gen++
		s = &appSession{AppSession: AppSession{ID: id, Key: Key(id, m.gen), Role: role, Notice: notice}}
		m.sessions[id] = s
		m.admit(ctx, s)
	}
	if s.State == StateReady {
		s.lastSeen = m.clock.Now()
	}
	return m.view(s)
}

// view copies a session for a handler, with its place in the queue.
func (m *Manager) view(s *appSession) AppSession {
	v := s.AppSession
	v.Cookies = slices.Clone(s.Cookies)
	if s.State == StateWaiting {
		v.Position = slices.Index(m.queue, s.ID) + 1
	}
	return v
}

// TakeCookies returns the cookies of the login still to be given to the browser and forgets them.
func (m *Manager) TakeCookies(id string) []*http.Cookie {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil || s.State != StateReady {
		return nil
	}
	c := s.Cookies
	s.Cookies = nil
	return c
}

// admit starts the preparation of s, or queues it when the maximum is reached. m.mu is held.
func (m *Manager) admit(ctx context.Context, s *appSession) {
	if m.cfg.MaxSessions > 0 && m.active() >= m.cfg.MaxSessions {
		s.State = StateWaiting
		m.queue = append(m.queue, s.ID)
		m.store.saveSession(ctx, s.AppSession, m.clock.Now())
		return
	}
	s.State = StatePreparing
	m.store.saveSession(ctx, s.AppSession, m.clock.Now())
	m.work <- s.ID
}

// active counts the sessions that hold resources. m.mu is held.
func (m *Manager) active() int {
	n := 0
	for _, s := range m.sessions {
		if s.State == StatePreparing || s.State == StateReady {
			n++
		}
	}
	return n
}

// admitNext moves the first queued sessions in while there is room. m.mu is held.
func (m *Manager) admitNext(ctx context.Context) {
	for len(m.queue) > 0 && (m.cfg.MaxSessions == 0 || m.active() < m.cfg.MaxSessions) {
		id := m.queue[0]
		m.queue = m.queue[1:]
		if s := m.sessions[id]; s != nil && s.State == StateWaiting {
			m.admit(ctx, s)
		}
	}
}

// prepare makes the database and the container of a session and logs its role in.
func (m *Manager) prepare(ctx context.Context, id string) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil || s.State != StatePreparing {
		m.mu.Unlock()
		return
	}
	role, key := s.Role, s.Key
	m.mu.Unlock()
	start := m.clock.Now()
	upstream, cookies, err := m.open(ctx, key, role)
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.State != StatePreparing {
		// Closed while preparing: the resources are not used.
		go func() { _ = m.backend.Destroy(context.WithoutCancel(ctx), key) }()
		return
	}
	if err != nil {
		m.logger.WarnContext(ctx, "session preparation failed", "session", key, "error", err)
		s.State, s.Err = StateFailed, err.Error()
		m.store.saveSession(ctx, s.AppSession, m.clock.Now())
		go func() { _ = m.backend.Destroy(context.WithoutCancel(ctx), key) }()
		m.admitNext(ctx)
		return
	}
	s.State, s.Upstream, s.Cookies = StateReady, upstream, cookies
	s.Prepare = m.clock.Now().Sub(start)
	s.lastSeen = m.clock.Now()
	m.store.saveSession(ctx, s.AppSession, m.clock.Now())
	m.logger.InfoContext(ctx, "session ready", "session", key, "prepare_ms", s.Prepare.Milliseconds())
}

func (m *Manager) open(ctx context.Context, key, role string) (string, []*http.Cookie, error) {
	upstream, err := m.backend.Prepare(ctx, key)
	if err != nil {
		return "", nil, err
	}
	login, ok := m.role(role)
	if !ok || login.Login == "" {
		return upstream, nil, nil
	}
	cookies, err := m.auth.Login(ctx, upstream, login)
	if err != nil {
		// A login the replica cannot do (one built by JavaScript) leaves the session without login: the
		// visitor still sees the application and can log in by hand (ADR-012).
		m.logger.WarnContext(ctx, "session starts without login", "session", key, "role", role, "error", err)
		return upstream, nil, nil
	}
	return upstream, cookies, nil
}

func (m *Manager) role(name string) (RoleLogin, bool) {
	i := slices.IndexFunc(m.cfg.Roles, func(r RoleLogin) bool { return r.Name == name })
	if i < 0 {
		return RoleLogin{}, false
	}
	return m.cfg.Roles[i], true
}

// Close closes a session with state (StateClosed or StateExpired), removes its resources and lets the
// next queued session in (CA-REP-06.3).
func (m *Manager) Close(ctx context.Context, id string, state SessionState) error {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil {
		m.mu.Unlock()
		return nil
	}
	held := s.State == StateReady || s.State == StateFailed
	if s.State == StateWaiting {
		m.queue = slices.DeleteFunc(m.queue, func(q string) bool { return q == id })
	}
	s.State, s.Upstream, s.Cookies = state, "", nil
	m.store.saveSession(ctx, s.AppSession, m.clock.Now())
	m.admitNext(ctx)
	key := s.Key
	m.mu.Unlock()
	if m.OnClose != nil {
		m.OnClose(id)
	}
	if !held {
		return nil
	}
	if err := m.backend.Destroy(ctx, key); err != nil {
		return fmt.Errorf("replica: close session: %w", err)
	}
	return nil
}

// Reset closes the session and opens a new one from the template, with the same role (CA-REP-03.1).
// A session still waiting or preparing is left as it is.
func (m *Manager) Reset(ctx context.Context, id string) (AppSession, error) {
	m.mu.Lock()
	s := m.sessions[id]
	busy := s != nil && (s.State == StateWaiting || s.State == StatePreparing)
	m.mu.Unlock()
	if busy {
		return m.Ensure(ctx, id), nil
	}
	if err := m.Close(ctx, id, StateClosed); err != nil {
		return AppSession{}, err
	}
	return m.Ensure(ctx, id), nil
}

// SetRole logs the session in again with role and returns the cookies of the new login (CA-REP-04.2).
func (m *Manager) SetRole(ctx context.Context, id, role string) ([]*http.Cookie, error) {
	login, ok := m.role(role)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownRole, role)
	}
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil || s.State != StateReady {
		m.mu.Unlock()
		return nil, ErrNoSession
	}
	upstream := s.Upstream
	m.mu.Unlock()
	var cookies []*http.Cookie
	if login.Login != "" {
		c, err := m.auth.Login(ctx, upstream, login)
		if err != nil {
			return nil, fmt.Errorf("replica: login as %s: %w", role, err)
		}
		cookies = c
	}
	m.mu.Lock()
	s.Role = role
	m.store.saveSession(ctx, s.AppSession, m.clock.Now())
	m.mu.Unlock()
	return cookies, nil
}

// Reap closes the ready sessions idle for IdleTimeout and those whose token was revoked
// (CA-REP-06.1, CA-REP-10.2).
func (m *Manager) Reap(ctx context.Context) {
	now := m.clock.Now()
	revoked := m.store.closedAccessSessions(ctx)
	m.mu.Lock()
	var idle, gone []string
	for id, s := range m.sessions {
		switch {
		case s.State == StateClosed || s.State == StateExpired:
		case revoked[id]:
			gone = append(gone, id)
		case s.State == StateReady && m.cfg.IdleTimeout > 0 && now.Sub(s.lastSeen) >= m.cfg.IdleTimeout:
			idle = append(idle, id)
		}
	}
	m.mu.Unlock()
	for _, id := range idle {
		if err := m.Close(ctx, id, StateExpired); err != nil {
			m.logger.WarnContext(ctx, "close idle session", "error", err)
		}
	}
	for _, id := range gone {
		if err := m.Close(ctx, id, StateClosed); err != nil {
			m.logger.WarnContext(ctx, "close revoked session", "error", err)
		}
	}
}

// cleanup removes the resources of the sessions a previous run left open and marks them expired, so
// their clients get a new session with the notice.
func (m *Manager) cleanup(ctx context.Context) error {
	left, err := m.store.openAppSessions(ctx)
	if err != nil {
		return err
	}
	for id, key := range left {
		if err := m.backend.Destroy(ctx, key); err != nil {
			m.logger.WarnContext(ctx, "remove old session", "session", key, "error", err)
		}
		m.store.saveSession(ctx, AppSession{ID: id, Key: key, State: StateExpired}, m.clock.Now())
	}
	return nil
}

// Shutdown closes every session, when the server stops.
func (m *Manager) Shutdown(ctx context.Context) {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Close(ctx, id, StateExpired)
	}
}
