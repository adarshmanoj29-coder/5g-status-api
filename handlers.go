package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"time"
)

var (
	imsiRe = regexp.MustCompile(`^[0-9]{15}$`)
	keyRe  = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
)

// NewRouter wires the HTTP endpoints to a Store.
func NewRouter(store Store) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": "unreachable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "reachable"})
	})

	mux.HandleFunc("GET /subscribers", func(w http.ResponseWriter, r *http.Request) {
		subs, err := store.List(r.Context())
		if err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": len(subs), "subscribers": subs})
	})

	mux.HandleFunc("GET /subscribers/{imsi}", func(w http.ResponseWriter, r *http.Request) {
		imsi := r.PathValue("imsi")
		if !imsiRe.MatchString(imsi) {
			writeError(w, http.StatusBadRequest, "imsi must be exactly 15 digits")
			return
		}
		sub, err := store.Get(r.Context(), imsi)
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sub)
	})

	mux.HandleFunc("POST /subscribers", func(w http.ResponseWriter, r *http.Request) {
		var in NewSubscriber
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		if msg := validate(&in); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		err := store.Add(r.Context(), in)
		if errors.Is(err, ErrExists) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		w.Header().Set("Location", "/subscribers/"+in.IMSI)
		writeJSON(w, http.StatusCreated, map[string]string{"imsi": in.IMSI, "status": "created"})
	})

	return logRequests(mux)
}

// validate checks the request and fills in defaults. Returns "" if valid.
func validate(in *NewSubscriber) string {
	switch {
	case !imsiRe.MatchString(in.IMSI):
		return "imsi must be exactly 15 digits"
	case !keyRe.MatchString(in.K):
		return "k must be 32 hex characters"
	case !keyRe.MatchString(in.OPc):
		return "opc must be 32 hex characters"
	}
	if in.DNN == "" {
		in.DNN = "internet"
	}
	if in.SST == 0 {
		in.SST = 1
	}
	if in.SST < 1 || in.SST > 255 {
		return "sst must be between 1 and 255"
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
