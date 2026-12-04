package router

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// handleAdminBackup sends a consistent copy of the database. It holds every
// stored secret in encrypted form, so the password is asked again.
func (s *Server) handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	var payload struct {
		Password string `json:"password"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	ip, ok := s.confirmPassword(w, r, payload.Password)
	if !ok {
		return
	}
	s.adminAuth.RecordSuccess(ip)

	fail := func(err error) {
		slog.Error("admin: backup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "backup_failed", "could not create the backup")
	}
	dir, err := os.MkdirTemp("", "gorizon-backup-*")
	if err != nil {
		fail(err)
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("admin: remove backup copy", "error", err)
		}
	}()
	target := filepath.Join(dir, "gorizon.db")
	if _, err := s.writeDB().ExecContext(r.Context(), `VACUUM INTO ?`, target); err != nil {
		fail(err)
		return
	}
	file, err := os.Open(target)
	if err != nil {
		fail(err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		fail(err)
		return
	}
	name := "gorizon-" + s.now().UTC().Format("2006-01-02-1504") + ".db"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	if _, err := io.Copy(w, file); err != nil {
		slog.Warn("admin: backup download interrupted", "error", err)
	}
}
