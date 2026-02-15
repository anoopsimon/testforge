package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"testforge/internal/directives"
	"testforge/internal/generate"
	"testforge/internal/openapi"
	"testforge/internal/override"
	"testforge/internal/store"
)

const (
	defaultUploadLimit = int64(5 << 20) // 5MB
)

type Config struct {
	Addr          string
	UploadLimit   int64
	ImportTimeout time.Duration
	SpecCacheTTL  time.Duration
	DBPath        string
	HistoryTTL    time.Duration
}

type Server struct {
	cfg          Config
	logger       *slog.Logger
	specMgr      *openapi.Manager
	store        store.Store
	templates    *template.Template
	urlImporter  *urlImporter
	httpServer   *http.Server
	ready        atomic.Bool
	reqTotal     *prometheus.CounterVec
	reqDuration  *prometheus.HistogramVec
	inFlightReqs prometheus.Gauge
}

type homeData struct {
	Error         string
	SetupRequired bool
	Specs         []store.Spec
}

type operationsData struct {
	SpecID                   string
	SpecName                 string
	Version                  string
	Operations               []openapi.Operation
	Error                    string
	Persisted                bool
	HasJSONOps               bool
	DisplayName              string
	ShowAll                  bool
	TotalOperations          int
	RequestPayloadOperations int
	JSONPayloadOperations    int
}

type generatePageData struct {
	Error                    string
	SpecID                   string
	Operation                openapi.Operation
	Count                    int
	Seed                     int64
	Strict                   bool
	Locale                   string
	Directives               []directives.Directive
	DirectivesJSON           string
	Overrides                []override.Override
	Result                   *generate.Result
	PersistenceEnabled       bool
	SavedJobID               string
	DirectiveDefinitions     []directives.Definition
	DirectiveDefinitionsJSON string
}

type historyData struct {
	Error string
	Jobs  []store.Job
}

type jobData struct {
	Error    string
	Job      store.Job
	Payloads []string
}

type generateRequest struct {
	SpecID      string                 `json:"specId"`
	OperationID string                 `json:"operationId"`
	Method      string                 `json:"method"`
	Path        string                 `json:"path"`
	ContentType string                 `json:"contentType"`
	Count       int                    `json:"count"`
	Seed        int64                  `json:"seed"`
	Strict      *bool                  `json:"strict"`
	Locale      string                 `json:"locale"`
	Save        bool                   `json:"save"`
	Directives  []directives.Directive `json:"directives"`
	Overrides   []override.Override    `json:"overrides"`
}

type generateResponse struct {
	Payloads []string      `json:"payloads"`
	Warnings []string      `json:"warnings"`
	Meta     generate.Meta `json:"meta"`
	JobID    string        `json:"jobId,omitempty"`
}

type importSpecRequest struct {
	Name string `json:"name"`
	Spec string `json:"spec"`
	URL  string `json:"url"`
}

type importSpecResponse struct {
	SpecID     string              `json:"specId"`
	Name       string              `json:"name"`
	Version    string              `json:"version"`
	Operations []openapi.Operation `json:"operations"`
}

func New(cfg Config, logger *slog.Logger) (*Server, error) {
	if cfg.Addr == "" {
		cfg.Addr = ":8089"
	}
	if cfg.UploadLimit <= 0 {
		cfg.UploadLimit = defaultUploadLimit
	}
	if cfg.ImportTimeout <= 0 {
		cfg.ImportTimeout = 5 * time.Second
	}
	if cfg.SpecCacheTTL <= 0 {
		cfg.SpecCacheTTL = 30 * time.Minute
	}
	if cfg.HistoryTTL <= 0 {
		cfg.HistoryTTL = 7 * 24 * time.Hour
	}
	if cfg.DBPath == "" {
		cfg.DBPath = "./data/testforge.db"
	}

	tmpl, err := template.ParseGlob(filepath.Join("web", "templates", "*.html"))
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	sqliteStore, err := store.NewSQLiteStore(cfg.DBPath, cfg.HistoryTTL)
	if err != nil {
		return nil, err
	}

	reqTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "testforge_http_requests_total",
		Help: "Total number of HTTP requests",
	}, []string{"method", "path", "status"})
	reqDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "testforge_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path"})
	inFlight := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "testforge_http_in_flight_requests",
		Help: "In-flight HTTP requests",
	})
	prometheus.MustRegister(reqTotal, reqDuration, inFlight)

	s := &Server{
		cfg:          cfg,
		logger:       logger,
		specMgr:      openapi.NewManager(cfg.SpecCacheTTL),
		store:        sqliteStore,
		templates:    tmpl,
		urlImporter:  newURLImporter(cfg.ImportTimeout, cfg.UploadLimit),
		reqTotal:     reqTotal,
		reqDuration:  reqDuration,
		inFlightReqs: inFlight,
	}
	return s, nil
}

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()

	mux.Handle("GET /metrics", promhttp.Handler())
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(filepath.Join("web", "static")))))
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)

	mux.HandleFunc("GET /", s.handleHome)
	mux.HandleFunc("POST /import/upload", s.handleImportUpload)
	mux.HandleFunc("POST /import/paste", s.handleImportPaste)
	mux.HandleFunc("POST /import/url", s.handleImportURL)
	mux.HandleFunc("GET /operations", s.handleOperations)
	mux.HandleFunc("GET /generate", s.handleGeneratePage)
	mux.HandleFunc("POST /generate", s.handleGeneratePageSubmit)
	mux.HandleFunc("GET /history", s.handleHistory)
	mux.HandleFunc("POST /history/delete", s.handleHistoryDelete)
	mux.HandleFunc("GET /history/job", s.handleHistoryJob)

	mux.HandleFunc("POST /api/v1/generate", s.handleAPIGenerate)
	mux.HandleFunc("GET /api/v1/directives", s.handleAPIDirectives)
	mux.HandleFunc("GET /api/v1/specs", s.handleAPIListSpecs)
	mux.HandleFunc("POST /api/v1/specs", s.handleAPIImportSpec)
	mux.HandleFunc("POST /api/v1/specs/import-url", s.handleAPIImportSpecURL)
	mux.HandleFunc("GET /api/v1/specs/{specId}/operations", s.handleAPISpecOperations)
	mux.HandleFunc("GET /api/v1/jobs", s.handleAPIListJobs)
	mux.HandleFunc("GET /api/v1/jobs/{jobId}", s.handleAPIGetJob)
	mux.HandleFunc("GET /api/v1/jobs/{jobId}/payloads", s.handleAPIGetJobPayloads)
	mux.HandleFunc("DELETE /api/v1/jobs/{jobId}", s.handleAPIDeleteJob)

	handler := s.withRequestID(s.withMetrics(s.withLogging(mux)))

	s.httpServer = &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if s.store.Enabled() {
		go s.runCleanup(ctx)
	}

	s.ready.Store(true)
	s.logger.Info("server starting", "addr", s.cfg.Addr, "persistence", s.store.Enabled())
	s.logStartupGuide(ctx)

	errCh := make(chan error, 1)
	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(shutdownCtx)
		_ = s.store.Close()
		return nil
	case err := <-errCh:
		_ = s.store.Close()
		return err
	}
}

func (s *Server) logStartupGuide(ctx context.Context) {
	baseURL := startupBaseURL(s.cfg.Addr)
	setupRequired := true

	startupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	specs, err := s.store.ListSpecs(startupCtx, 1)
	if err != nil {
		s.logger.Warn("startup setup check failed", "error", err)
	} else {
		setupRequired = len(specs) == 0
	}

	if setupRequired {
		s.logger.Info("testforge startup guide",
			"step1", "Open "+baseURL+"/ in a browser",
			"step2", "Import your first OpenAPI/Swagger spec (Upload, Paste, or URL)",
			"step3", "Select an operation and generate deterministic payloads",
			"apiImport", "POST "+baseURL+"/api/v1/specs",
			"apiGenerate", "POST "+baseURL+"/api/v1/generate",
			"apiDirectives", "GET "+baseURL+"/api/v1/directives",
		)
		return
	}

	s.logger.Info("testforge startup guide",
		"status", "Configured specs found",
		"ui", baseURL+"/",
		"history", baseURL+"/history",
		"operations", baseURL+"/api/v1/specs/{specId}/operations",
		"generate", baseURL+"/api/v1/generate",
	)
}

func startupBaseURL(addr string) string {
	host := strings.TrimSpace(addr)
	if host == "" {
		return "http://localhost:8089"
	}
	if strings.HasPrefix(host, ":") {
		return "http://localhost" + host
	}
	if strings.HasPrefix(host, "0.0.0.0:") {
		return "http://localhost:" + strings.TrimPrefix(host, "0.0.0.0:")
	}
	if strings.HasPrefix(host, "[::]:") {
		return "http://localhost:" + strings.TrimPrefix(host, "[::]:")
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return host
	}
	return "http://" + host
}

func (s *Server) runCleanup(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	_ = s.store.CleanupExpired(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.store.CleanupExpired(ctx); err != nil {
				s.logger.Error("cleanup failed", "error", err)
			}
		}
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if !s.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "starting"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	specs, err := s.store.ListSpecs(r.Context(), 200)
	if err != nil {
		s.renderTemplate(w, "home.html", homeData{
			Error:         fmt.Sprintf("failed to load configured specs: %v", err),
			SetupRequired: true,
		})
		return
	}
	s.renderTemplate(w, "home.html", homeData{
		SetupRequired: len(specs) == 0,
		Specs:         specs,
	})
}

func (s *Server) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.UploadLimit)
	if err := r.ParseMultipartForm(s.cfg.UploadLimit); err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: fmt.Sprintf("upload parse error: %v", err)})
		return
	}
	file, header, err := r.FormFile("specFile")
	if err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: "spec file is required"})
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, s.cfg.UploadLimit+1))
	if err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: fmt.Sprintf("read file failed: %v", err)})
		return
	}
	if int64(len(raw)) > s.cfg.UploadLimit {
		s.renderTemplate(w, "home.html", homeData{Error: "file exceeds 5MB"})
		return
	}

	s.handleImportedSpec(w, r, header.Filename, raw)
}

func (s *Server) handleImportPaste(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: fmt.Sprintf("parse form: %v", err)})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	raw := []byte(r.FormValue("specText"))
	if len(strings.TrimSpace(string(raw))) == 0 {
		s.renderTemplate(w, "home.html", homeData{Error: "spec text is required"})
		return
	}
	if int64(len(raw)) > s.cfg.UploadLimit {
		s.renderTemplate(w, "home.html", homeData{Error: "pasted spec exceeds 5MB"})
		return
	}
	if name == "" {
		name = "Pasted Spec"
	}
	s.handleImportedSpec(w, r, name, raw)
}

func (s *Server) handleImportURL(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: fmt.Sprintf("parse form: %v", err)})
		return
	}
	specURL := strings.TrimSpace(r.FormValue("specURL"))
	name := strings.TrimSpace(r.FormValue("name"))
	if specURL == "" {
		s.renderTemplate(w, "home.html", homeData{Error: "URL is required"})
		return
	}
	if name == "" {
		name = specURL
	}

	raw, err := s.urlImporter.Import(r.Context(), specURL)
	if err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: err.Error()})
		return
	}
	s.handleImportedSpec(w, r, name, raw)
}

func (s *Server) handleImportedSpec(w http.ResponseWriter, r *http.Request, name string, raw []byte) {
	spec, err := s.specMgr.PutFromBytes(name, raw)
	if err != nil {
		s.renderTemplate(w, "home.html", homeData{Error: err.Error()})
		return
	}
	if s.store.Enabled() {
		if err := s.store.SaveSpec(r.Context(), spec.ID, spec.Name, spec.Version, spec.Title, spec.Raw); err != nil {
			s.logger.Error("save spec failed", "error", err)
		}
	}
	http.Redirect(w, r, "/operations?specId="+url.QueryEscape(spec.ID), http.StatusSeeOther)
}

func (s *Server) handleOperations(w http.ResponseWriter, r *http.Request) {
	specID := strings.TrimSpace(r.URL.Query().Get("specId"))
	showAll := r.URL.Query().Get("showAll") == "1"
	if specID == "" {
		s.renderTemplate(w, "operations.html", operationsData{Error: "specId is required"})
		return
	}
	if err := s.ensureSpecLoaded(r.Context(), specID); err != nil {
		s.renderTemplate(w, "operations.html", operationsData{Error: err.Error()})
		return
	}
	spec, ok := s.specMgr.Get(specID)
	if !ok {
		s.renderTemplate(w, "operations.html", operationsData{Error: "spec not found or expired"})
		return
	}

	allOps := append([]openapi.Operation(nil), spec.Operations...)
	sort.Slice(allOps, func(i, j int) bool {
		if allOps[i].Path != allOps[j].Path {
			return allOps[i].Path < allOps[j].Path
		}
		if allOps[i].Method != allOps[j].Method {
			return allOps[i].Method < allOps[j].Method
		}
		return allOps[i].OperationID < allOps[j].OperationID
	})

	hasJSON := false
	requestPayloadCount := 0
	jsonPayloadCount := 0
	for _, op := range allOps {
		if len(op.ContentTypes) > 0 {
			requestPayloadCount++
		}
		if op.HasJSONBody {
			hasJSON = true
			jsonPayloadCount++
		}
	}

	opsToRender := make([]openapi.Operation, 0, len(allOps))
	if showAll {
		opsToRender = allOps
	} else {
		for _, op := range allOps {
			if op.HasJSONBody {
				opsToRender = append(opsToRender, op)
			}
		}
	}

	s.renderTemplate(w, "operations.html", operationsData{
		SpecID:                   spec.ID,
		SpecName:                 spec.Name,
		Version:                  spec.Version,
		Operations:               opsToRender,
		Persisted:                s.store.Enabled(),
		HasJSONOps:               hasJSON,
		DisplayName:              nonEmpty(spec.Title, spec.Name),
		ShowAll:                  showAll,
		TotalOperations:          len(allOps),
		RequestPayloadOperations: requestPayloadCount,
		JSONPayloadOperations:    jsonPayloadCount,
	})
}

func (s *Server) handleGeneratePage(w http.ResponseWriter, r *http.Request) {
	specID := r.URL.Query().Get("specId")
	opID := r.URL.Query().Get("operationId")
	method := r.URL.Query().Get("method")
	path := r.URL.Query().Get("path")

	if strings.TrimSpace(specID) != "" {
		if err := s.ensureSpecLoaded(r.Context(), specID); err != nil {
			s.renderTemplate(w, "generate.html", generatePageData{
				Error:                    err.Error(),
				Strict:                   true,
				Count:                    1,
				Locale:                   "en-AU",
				PersistenceEnabled:       s.store.Enabled(),
				DirectiveDefinitions:     directives.Definitions(),
				DirectivesJSON:           "[]",
				DirectiveDefinitionsJSON: directiveDefinitionsJSON(),
			})
			return
		}
	}

	spec, opMeta, _, err := s.specMgr.ResolveRequestSchema(specID, opID, method, path, "application/json")
	if err != nil {
		s.renderTemplate(w, "generate.html", generatePageData{
			Error:                    err.Error(),
			Strict:                   true,
			Count:                    1,
			Locale:                   "en-AU",
			PersistenceEnabled:       s.store.Enabled(),
			DirectiveDefinitions:     directives.Definitions(),
			DirectivesJSON:           "[]",
			DirectiveDefinitionsJSON: directiveDefinitionsJSON(),
		})
		return
	}

	data := generatePageData{
		SpecID:                   spec.ID,
		Operation:                *opMeta,
		Count:                    1,
		Seed:                     12345,
		Strict:                   true,
		Locale:                   "en-AU",
		PersistenceEnabled:       s.store.Enabled(),
		DirectiveDefinitions:     directives.Definitions(),
		DirectivesJSON:           "[]",
		DirectiveDefinitionsJSON: directiveDefinitionsJSON(),
	}
	s.renderTemplate(w, "generate.html", data)
}

func (s *Server) handleGeneratePageSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderTemplate(w, "generate.html", generatePageData{
			Error:                    err.Error(),
			Strict:                   true,
			Count:                    1,
			Locale:                   "en-AU",
			PersistenceEnabled:       s.store.Enabled(),
			DirectiveDefinitions:     directives.Definitions(),
			DirectivesJSON:           "[]",
			DirectiveDefinitionsJSON: directiveDefinitionsJSON(),
		})
		return
	}

	req, pageData, err := s.buildGenerateRequestFromForm(r)
	if err != nil {
		pageData.Error = err.Error()
		s.renderTemplate(w, "generate.html", pageData)
		return
	}

	res, opMeta, jobID, err := s.executeGenerate(r.Context(), req)
	if err != nil {
		pageData.Error = err.Error()
		s.renderTemplate(w, "generate.html", pageData)
		return
	}

	pageData.Operation = *opMeta
	pageData.Result = &res
	pageData.SavedJobID = jobID
	s.renderTemplate(w, "generate.html", pageData)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.ListJobs(r.Context(), 200)
	if err != nil {
		s.renderTemplate(w, "history.html", historyData{Error: err.Error()})
		return
	}
	s.renderTemplate(w, "history.html", historyData{Jobs: jobs})
}

func (s *Server) handleHistoryDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/history", http.StatusSeeOther)
		return
	}
	id := r.FormValue("jobId")
	if id != "" {
		_ = s.store.DeleteJob(r.Context(), id)
	}
	http.Redirect(w, r, "/history", http.StatusSeeOther)
}

func (s *Server) handleHistoryJob(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("jobId")
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		s.renderTemplate(w, "job.html", jobData{Error: err.Error()})
		return
	}
	payloads, err := s.store.GetPayloads(r.Context(), id)
	if err != nil {
		s.renderTemplate(w, "job.html", jobData{Error: err.Error()})
		return
	}
	s.renderTemplate(w, "job.html", jobData{Job: job, Payloads: payloads})
}

func (s *Server) handleAPIGenerate(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, s.cfg.UploadLimit))
	dec.UseNumber()
	var req generateRequest
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid json: %v", err)})
		return
	}
	res, _, jobID, err := s.executeGenerate(r.Context(), req)
	if err != nil {
		if openapi.IsCode(err, openapi.ErrCodeUnsupportedContent) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "UNSUPPORTED_CONTENT_TYPE"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, generateResponse{Payloads: res.Payloads, Warnings: res.Warnings, Meta: res.Meta, JobID: jobID})
}

func (s *Server) handleAPIDirectives(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"directives": directives.Definitions(),
	})
}

func (s *Server) handleAPIImportSpec(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, s.cfg.UploadLimit))
	var req importSpecRequest
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if strings.TrimSpace(req.Spec) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "spec is required"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "API Imported Spec"
	}

	spec, err := s.specMgr.PutFromBytes(name, []byte(req.Spec))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.store.Enabled() {
		if err := s.store.SaveSpec(r.Context(), spec.ID, spec.Name, spec.Version, spec.Title, spec.Raw); err != nil {
			s.logger.Error("save spec failed", "error", err)
		}
	}
	writeJSON(w, http.StatusCreated, importSpecResponse{
		SpecID:     spec.ID,
		Name:       spec.Name,
		Version:    spec.Version,
		Operations: spec.Operations,
	})
}

func (s *Server) handleAPIImportSpecURL(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, s.cfg.UploadLimit))
	var req importSpecRequest
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if strings.TrimSpace(req.URL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
		return
	}
	raw, err := s.urlImporter.Import(r.Context(), req.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = req.URL
	}
	spec, err := s.specMgr.PutFromBytes(name, raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.store.Enabled() {
		if err := s.store.SaveSpec(r.Context(), spec.ID, spec.Name, spec.Version, spec.Title, spec.Raw); err != nil {
			s.logger.Error("save spec failed", "error", err)
		}
	}
	writeJSON(w, http.StatusCreated, importSpecResponse{
		SpecID:     spec.ID,
		Name:       spec.Name,
		Version:    spec.Version,
		Operations: spec.Operations,
	})
}

func (s *Server) handleAPISpecOperations(w http.ResponseWriter, r *http.Request) {
	specID := r.PathValue("specId")
	if err := s.ensureSpecLoaded(r.Context(), specID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	spec, ok := s.specMgr.Get(specID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "spec not found or expired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"specId":     spec.ID,
		"name":       spec.Name,
		"version":    spec.Version,
		"operations": spec.Operations,
	})
}

func (s *Server) handleAPIListSpecs(w http.ResponseWriter, r *http.Request) {
	specs, err := s.store.ListSpecs(r.Context(), 200)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"specs": specs})
}

func (s *Server) handleAPIListJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.ListJobs(r.Context(), 200)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleAPIGetJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("jobId")
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleAPIGetJobPayloads(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("jobId")
	payloads, err := s.store.GetPayloads(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobId": id, "payloads": payloads})
}

func (s *Server) handleAPIDeleteJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("jobId")
	err := s.store.DeleteJob(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) executeGenerate(ctx context.Context, req generateRequest) (generate.Result, *openapi.Operation, string, error) {
	if strings.TrimSpace(req.SpecID) == "" {
		return generate.Result{}, nil, "", fmt.Errorf("specId is required")
	}
	if err := s.ensureSpecLoaded(ctx, req.SpecID); err != nil {
		return generate.Result{}, nil, "", err
	}
	if req.Count == 0 {
		req.Count = 1
	}
	if req.Count < 1 || req.Count > 100 {
		return generate.Result{}, nil, "", fmt.Errorf("count must be between 1 and 100")
	}
	strict := true
	if req.Strict != nil {
		strict = *req.Strict
	}
	if req.ContentType == "" {
		req.ContentType = "application/json"
	}

	spec, opMeta, schema, err := s.specMgr.ResolveRequestSchema(req.SpecID, req.OperationID, req.Method, req.Path, req.ContentType)
	if err != nil {
		return generate.Result{}, nil, "", err
	}

	res, err := generate.Generate(schema, generate.Options{
		Count:      req.Count,
		Seed:       req.Seed,
		Strict:     strict,
		Locale:     req.Locale,
		Directives: req.Directives,
		Overrides:  req.Overrides,
	})
	if err != nil {
		return generate.Result{}, nil, "", err
	}

	jobID := ""
	if req.Save && s.store.Enabled() {
		jobID = randomID()
		job := store.Job{
			ID:          jobID,
			SpecID:      spec.ID,
			OperationID: opMeta.OperationID,
			Method:      opMeta.Method,
			Path:        opMeta.Path,
			Count:       req.Count,
			Seed:        req.Seed,
			Strict:      strict,
			Warnings:    res.Warnings,
			CreatedAt:   res.Meta.GeneratedAt,
		}
		if err := s.store.SaveJob(ctx, job, res.Payloads); err != nil {
			s.logger.Error("save job failed", "error", err)
			res.Warnings = append(res.Warnings, "failed to persist generation history")
			jobID = ""
		}
	}
	return res, opMeta, jobID, nil
}

func (s *Server) buildGenerateRequestFromForm(r *http.Request) (generateRequest, generatePageData, error) {
	specID := r.FormValue("specId")
	opID := r.FormValue("operationId")
	method := r.FormValue("method")
	path := r.FormValue("path")
	count := parseIntDefault(r.FormValue("count"), 1)
	seed := parseInt64Default(r.FormValue("seed"), 12345)
	strict := r.FormValue("strict") == "on"
	locale := strings.TrimSpace(r.FormValue("locale"))
	if locale == "" {
		locale = "en-AU"
	}
	contentType := r.FormValue("contentType")
	if contentType == "" {
		contentType = "application/json"
	}
	save := r.FormValue("save") == "on"

	overrides := readOverridesFromForm(r)
	directivesRows := make([]directives.Directive, 0)
	if r.FormValue("useDirectives") == "on" {
		directivesRows = readDirectivesFromForm(r)
	}
	strictCopy := strict
	req := generateRequest{
		SpecID:      specID,
		OperationID: opID,
		Method:      method,
		Path:        path,
		Count:       count,
		Seed:        seed,
		Strict:      &strictCopy,
		Locale:      locale,
		ContentType: contentType,
		Save:        save,
		Directives:  directivesRows,
		Overrides:   overrides,
	}

	pageData := generatePageData{
		SpecID:                   specID,
		Count:                    count,
		Seed:                     seed,
		Strict:                   strict,
		Locale:                   locale,
		Directives:               directivesRows,
		DirectivesJSON:           directivesRowsJSON(directivesRows),
		Overrides:                overrides,
		PersistenceEnabled:       s.store.Enabled(),
		DirectiveDefinitions:     directives.Definitions(),
		DirectiveDefinitionsJSON: directiveDefinitionsJSON(),
		Operation: openapi.Operation{
			OperationID: opID,
			Method:      method,
			Path:        path,
		},
	}

	if specID == "" {
		return req, pageData, fmt.Errorf("specId is required")
	}
	if count < 1 || count > 100 {
		return req, pageData, fmt.Errorf("count must be between 1 and 100")
	}
	return req, pageData, nil
}

func readOverridesFromForm(r *http.Request) []override.Override {
	paths := r.Form["override_path"]
	types := r.Form["override_type"]
	values := r.Form["override_value"]
	maxLen := maxInt(len(paths), len(types), len(values))
	out := make([]override.Override, 0)
	for i := 0; i < maxLen; i++ {
		path := getAt(paths, i)
		typ := getAt(types, i)
		value := getAt(values, i)
		if strings.TrimSpace(path) == "" || strings.TrimSpace(typ) == "" {
			continue
		}
		out = append(out, override.Override{Path: path, Type: typ, Value: value})
	}
	return out
}

func readDirectivesFromForm(r *http.Request) []directives.Directive {
	paths := r.Form["directive_path"]
	kinds := r.Form["directive_kind"]
	paramsJSON := r.Form["directive_params_json"]
	maxLen := maxInt(len(paths), len(kinds), len(paramsJSON))
	out := make([]directives.Directive, 0)
	for i := 0; i < maxLen; i++ {
		path := strings.TrimSpace(getAt(paths, i))
		kind := strings.TrimSpace(getAt(kinds, i))
		rawParams := strings.TrimSpace(getAt(paramsJSON, i))
		if path == "" || kind == "" {
			continue
		}
		d := directives.Directive{Path: path, Kind: directives.Kind(kind)}
		if rawParams != "" {
			if err := json.Unmarshal([]byte(rawParams), &d); err != nil {
				continue
			}
			d.Path = path
			d.Kind = directives.Kind(kind)
		}
		out = append(out, d)
	}
	return out
}

func getAt(values []string, idx int) string {
	if idx < 0 || idx >= len(values) {
		return ""
	}
	return values[idx]
}

func maxInt(vs ...int) int {
	max := 0
	for _, v := range vs {
		if v > max {
			max = v
		}
	}
	return max
}

func parseIntDefault(s string, d int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return d
	}
	return v
}

func parseInt64Default(s string, d int64) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return d
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func (s *Server) renderTemplate(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := randomID()
		w.Header().Set("X-Request-Id", reqID)
		ctx := context.WithValue(r.Context(), requestIDKey{}, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		s.logger.Info("request",
			"requestId", requestIDFromContext(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.status,
			"duration", time.Since(start).String(),
		)
	})
}

func (s *Server) withMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		s.inFlightReqs.Inc()
		defer s.inFlightReqs.Dec()

		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)

		s.reqTotal.WithLabelValues(r.Method, r.URL.Path, strconv.Itoa(rw.status)).Inc()
		s.reqDuration.WithLabelValues(r.Method, r.URL.Path).Observe(time.Since(start).Seconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	r.status = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

type requestIDKey struct{}

func requestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(requestIDKey{}).(string)
	return v
}

func randomID() string {
	buf := make([]byte, 8)
	_, err := rand.Read(buf)
	if err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func directiveDefinitionsJSON() string {
	b, err := json.Marshal(directives.Definitions())
	if err != nil {
		return "[]"
	}
	return string(b)
}

func directivesRowsJSON(rows []directives.Directive) string {
	b, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func (s *Server) ensureSpecLoaded(ctx context.Context, specID string) error {
	if strings.TrimSpace(specID) == "" {
		return fmt.Errorf("specId is required")
	}
	if _, ok := s.specMgr.Get(specID); ok {
		return nil
	}

	meta, raw, err := s.store.GetSpecRaw(ctx, specID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("spec not found: %s", specID)
		}
		return fmt.Errorf("load spec failed: %w", err)
	}
	loaded, err := s.specMgr.PutFromBytes(nonEmpty(meta.Name, meta.Title), raw)
	if err != nil {
		return fmt.Errorf("restore spec failed: %w", err)
	}
	if loaded.ID != specID {
		return fmt.Errorf("spec id mismatch during restore: requested=%s restored=%s", specID, loaded.ID)
	}
	return nil
}

func LoadConfigFromEnv() Config {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8089"
	}
	if !strings.HasPrefix(port, ":") {
		port = ":" + port
	}
	dbPath := strings.TrimSpace(os.Getenv("TESTFORGE_DB_PATH"))
	if dbPath == "" {
		dbPath = "./data/testforge.db"
	}
	return Config{
		Addr:          port,
		UploadLimit:   defaultUploadLimit,
		ImportTimeout: 5 * time.Second,
		SpecCacheTTL:  30 * time.Minute,
		DBPath:        dbPath,
		HistoryTTL:    7 * 24 * time.Hour,
	}
}
