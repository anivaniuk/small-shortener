package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
)

type ShortenRequest struct {
	URL string `json:"url"`
}

type ShortenResponse struct {
	ShortURL string `json:"shortUrl"`
	Code     string `json:"code"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type Handler struct {
	storage Storage
	baseURL string
}

func NewHandler(storage Storage, baseURL string) *Handler {
	return &Handler{
		storage: storage,
		baseURL: strings.TrimSuffix(baseURL, "/"),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	switch {
	case path == "/" && r.Method == http.MethodGet:
		h.handleHealth(w, r)
	case path == "/shorten" && r.Method == http.MethodPost:
		h.handleShorten(w, r)
	case r.Method == http.MethodGet && len(path) > 1:
		code := strings.TrimPrefix(path, "/")
		h.handleRedirect(w, r, code)
	default:
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, http.StatusOK, HealthResponse{
		Status:  "ok",
		Message: "URL Shortener Service",
	})
}

func (h *Handler) handleShorten(w http.ResponseWriter, r *http.Request) {
	var req ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if req.URL == "" {
		h.writeError(w, http.StatusBadRequest, "URL is required")
		return
	}

	// Validate URL format
	parsedURL, err := url.ParseRequestURI(req.URL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		h.writeError(w, http.StatusBadRequest, "Invalid URL format")
		return
	}

	code, err := h.storage.CreateShortURL(req.URL)
	if err != nil {
		log.Printf("ERROR: POST /shorten - storage error: %v, url=%s", err, req.URL)
		h.writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	// Check if this was an existing URL (return 200) or new (return 201)
	// For simplicity, we always return 201 for new creations
	h.writeJSON(w, http.StatusCreated, ShortenResponse{
		ShortURL: h.baseURL + "/" + code,
		Code:     code,
	})
}

func (h *Handler) handleRedirect(w http.ResponseWriter, r *http.Request, code string) {
	originalURL, err := h.storage.GetByCode(code)
	if err != nil {
		if errors.Is(err, ErrURLNotFound) {
			h.writeError(w, http.StatusNotFound, "Short URL not found")
			return
		}
		log.Printf("ERROR: GET /%s - storage error: %v", code, err)
		h.writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	http.Redirect(w, r, originalURL, http.StatusMovedPermanently)
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	h.writeJSON(w, status, ErrorResponse{Error: message})
}
