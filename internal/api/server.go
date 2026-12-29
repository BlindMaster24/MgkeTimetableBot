package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/rs/zerolog"
	"time"

	"github.com/blindmaster24/MgkeTimetableBot/internal/apikey"
	"github.com/blindmaster24/MgkeTimetableBot/internal/build"
	"github.com/blindmaster24/MgkeTimetableBot/internal/cache"
	"github.com/blindmaster24/MgkeTimetableBot/internal/health"
	"github.com/blindmaster24/MgkeTimetableBot/internal/i18n"
	"github.com/gin-gonic/gin"
)

const (
	apiCaptureLimit = 512
	healthRoute     = "/api/health"
)

type Server struct {
	engine   *gin.Engine
	cache    *cache.RaspCache
	port     int
	health   *health.Tracker
	build    build.Info
	keys     *apikey.Store
	limiter  *apikey.Limiter
	loc      *i18n.Localizer
	public   map[string]bool
	publicMu sync.RWMutex
	webhook  func(ctx context.Context) any

	metricsPath    string
	metricsToken   string
	metricsSources MetricsSources

	logger ErrorLogger
}

// ErrorLogger is the little slice of the logging API the server needs, so the
// owner can pass its own logger wrapper instead of a zerolog value.
type ErrorLogger interface {
	Error() *zerolog.Event
}

func NewServer(cache *cache.RaspCache, port int, tracker *health.Tracker, info build.Info, keys *apikey.Store, loc *i18n.Localizer) *Server {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	s := &Server{
		engine:  engine,
		cache:   cache,
		port:    port,
		health:  tracker,
		build:   info,
		keys:    keys,
		limiter: apikey.NewLimiter(nil),
		loc:     loc,
		public:  map[string]bool{healthRoute: true},
	}

	engine.Use(s.observe(), s.authorize())
	s.routes()
	return s
}

type captureWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
	keep bool
}

func (w *captureWriter) WriteHeader(code int) {
	w.keep = code >= 500
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(data []byte) (int, error) {
	if w.keep && w.body.Len() < apiCaptureLimit {
		clip := data
		if room := apiCaptureLimit - w.body.Len(); len(clip) > room {
			clip = clip[:room]
		}
		w.body.Write(clip)
	}
	return w.ResponseWriter.Write(data)
}

// SetLogger makes the server report failed requests. A nil logger keeps the
// API silent, which is what the embedders without a logger expect.
func (s *Server) SetLogger(logger ErrorLogger) {
	s.logger = logger
}

func (s *Server) observe() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		writer := &captureWriter{ResponseWriter: c.Writer}
		c.Writer = writer

		defer func() {
			if value := recover(); value != nil {
				s.recordAPI(c, writer, start, http.StatusInternalServerError, fmt.Sprint(value))
				s.logFailure(c, http.StatusInternalServerError, fmt.Sprint(value))
				panic(value)
			}
			status := writer.Status()
			s.recordAPI(c, writer, start, status, writer.body.String())
			if status >= http.StatusInternalServerError {
				s.logFailure(c, status, writer.body.String())
			}
		}()

		c.Next()
	}
}

func (s *Server) logFailure(c *gin.Context, status int, detail string) {
	if s.logger == nil {
		return
	}
	s.logger.Error().
		Str("method", c.Request.Method).
		Str("path", apiPath(c)).
		Int("status", status).
		Str("detail", strings.TrimSpace(detail)).
		Msg("api request failed")
}

func (s *Server) authorize() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := apiPath(c)
		if s.isPublic(path) || !strings.HasPrefix(path, "/api") {
			c.Next()
			return
		}

		if s.keys == nil || !s.keys.Enabled() {
			s.unauthorized(c)
			return
		}

		key, err := s.keys.ByToken(requestToken(c))
		if err != nil {
			s.unauthorized(c)
			return
		}

		if !s.limiter.Allow(key.ID, key.LimitPerSec) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": s.message("api_limit_exceeded")})
			return
		}

		s.keys.Touch(key.ID, time.Now())
		c.Next()
	}
}

func (s *Server) isPublic(path string) bool {
	s.publicMu.RLock()
	defer s.publicMu.RUnlock()
	return s.public[path]
}

func (s *Server) markPublic(path string) {
	s.publicMu.Lock()
	defer s.publicMu.Unlock()
	s.public[path] = true
}

func (s *Server) unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": s.message("api_unauthorized")})
}

func (s *Server) message(key string) string {
	if s.loc == nil {
		return key
	}
	return s.loc.T("ru", key, nil)
}

func requestToken(c *gin.Context) string {
	parts := strings.Split(c.GetHeader("Authorization"), " ")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

func (s *Server) recordAPI(c *gin.Context, writer *captureWriter, start time.Time, status int, message string) {
	if s.health == nil {
		return
	}
	path := apiPath(c)
	s.health.RecordAPI(health.APIRequest{
		Method:    c.Request.Method,
		Path:      path,
		Status:    status,
		Duration:  time.Since(start),
		Message:   message,
		SelfProbe: path == healthRoute && status == http.StatusServiceUnavailable,
	})
}

func apiPath(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return c.Request.URL.Path
}

func (s *Server) routes() {
	s.engine.GET("/api/info", s.handleInfo)
	s.engine.GET("/api/groups", s.handleGroups)
	s.engine.GET("/api/teachers", s.handleTeachers)
	s.engine.GET("/api/group/:name", s.handleGroupByName)
	s.engine.GET("/api/teacher/:name", s.handleTeacherByName)
	s.engine.GET("/api/parser-health", s.handleParserHealth)
	s.engine.GET(healthRoute, s.handleHealth)
}

func (s *Server) HandleGoogleOAuth(path string, handler http.HandlerFunc) {
	if path == "" || handler == nil {
		return
	}
	s.markPublic(path)
	s.engine.GET(path, gin.WrapH(handler))
}

func (s *Server) Run() error {
	// Explicit timeouts: gin's Run leaves them unset, so a slow client
	// could hold connections open indefinitely.
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(s.port),
		Handler:           s.engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return server.ListenAndServe()
}

func (s *Server) Handler() http.Handler {
	return s.engine
}

func (s *Server) SetWebhookStatus(status func(ctx context.Context) any) {
	s.webhook = status
}

func (s *Server) handleInfo(c *gin.Context) {
	info := gin.H{
		"name":        "MgkeTimetableBot API",
		"version":     "2.0",
		"build":       s.build,
		"groups":      s.cache.GetGroupsMeta(),
		"teachers":    s.cache.GetTeachersMeta(),
		"team":        s.cache.GetTeamMeta(),
		"lastSuccess": s.cache.LastSuccess(),
	}

	if s.webhook != nil {
		info["webhook"] = s.webhook(c.Request.Context())
	}

	c.JSON(http.StatusOK, info)
}

func (s *Server) handleGroups(c *gin.Context) {
	groups := s.cache.GetGroups()
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	c.JSON(http.StatusOK, gin.H{"groups": sortNames(keys)})
}

func (s *Server) handleTeachers(c *gin.Context) {
	teachers := s.cache.GetTeachers()
	keys := make([]string, 0, len(teachers))
	for k := range teachers {
		keys = append(keys, k)
	}
	c.JSON(http.StatusOK, gin.H{"teachers": sortNames(keys)})
}

func (s *Server) handleGroupByName(c *gin.Context) {
	name := c.Param("name")
	groups := s.cache.GetGroups()
	data, ok := groups[name]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "group not found"})
		return
	}
	s.cache.RecordHit()
	entry, _ := data.(map[string]any)
	meta := s.cache.GetGroupsMeta()
	c.JSON(http.StatusOK, gin.H{
		"days":        decorateDays(entry, s.weekdayName),
		"update":      meta.Update,
		"changed":     meta.Changed,
		"lastSuccess": s.cache.LastSuccess(),
	})
}

func (s *Server) handleTeacherByName(c *gin.Context) {
	name := c.Param("name")
	teachers := s.cache.GetTeachers()
	data, ok := teachers[name]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
		return
	}
	s.cache.RecordHit()
	entry, _ := data.(map[string]any)
	meta := s.cache.GetTeachersMeta()
	c.JSON(http.StatusOK, gin.H{
		"days":        decorateDays(entry, s.weekdayName),
		"update":      meta.Update,
		"changed":     meta.Changed,
		"lastSuccess": s.cache.LastSuccess(),
	})
}

func (s *Server) handleParserHealth(c *gin.Context) {
	stats := s.cache.Stats()
	groups := s.cache.GetGroupsMeta()
	teachers := s.cache.GetTeachersMeta()
	lastSuccessUpdate := int64(0)
	if stats.SuccessUpdate {
		lastSuccessUpdate = groups.Update
		if lastSuccessUpdate == 0 {
			lastSuccessUpdate = teachers.Update
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":                stats.SuccessUpdate,
		"lastSuccessUpdate": lastSuccessUpdate,
		"groups":            gin.H{"update": groups.Update, "changed": groups.Changed, "hash": groups.Hash},
		"teachers":          gin.H{"update": teachers.Update, "changed": teachers.Changed, "hash": teachers.Hash},
		"metrics":           gin.H{"student": nil, "teacher": nil},
		"cache": gin.H{
			"hits":          stats.Hits,
			"misses":        stats.Misses,
			"groupsCount":   stats.GroupsCount,
			"teachersCount": stats.TeachersCount,
		},
	})
}

func (s *Server) handleHealth(c *gin.Context) {
	if s.health == nil {
		c.JSON(http.StatusOK, gin.H{"status": "unknown"})
		return
	}

	snapshot := s.health.Snapshot()
	snapshot.Build = &s.build
	status := http.StatusOK
	if len(snapshot.Alerts) > 0 {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, snapshot)
}
