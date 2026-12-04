package router

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"gorizon-router/internal/configfile"
	"gorizon-router/internal/store"
)

const maxImportBody = 16 << 20

// handleAdminExport returns the configuration encrypted with the admin
// password, which is asked again even inside a session.
func (s *Server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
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
		slog.Error("admin: export failed", "error", err)
		writeError(w, http.StatusInternalServerError, "export_failed", "could not export the configuration")
	}
	config, err := store.ExportConfiguration(r.Context(), s.db)
	if err != nil {
		fail(err)
		return
	}
	plain, err := json.Marshal(config)
	if err != nil {
		fail(err)
		return
	}
	file, err := configfile.Seal(payload.Password, plain)
	if err != nil {
		fail(err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="gorizon-config-`+s.now().UTC().Format("2006-01-02")+`.json"`)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, file)
}

// handleAdminImport loads an export into an empty server. It needs this
// server's admin password and the password the file was exported with.
func (s *Server) handleAdminImport(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	var payload struct {
		Password     string          `json:"password"`
		FilePassword string          `json:"file_password"`
		File         configfile.File `json:"file"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxImportBody)).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_import_file", "the file is not a configuration export")
		return
	}
	ip, ok := s.confirmPassword(w, r, payload.Password)
	if !ok {
		return
	}
	s.adminAuth.RecordSuccess(ip)

	plain, err := configfile.Open(payload.FilePassword, payload.File)
	switch {
	case errors.Is(err, configfile.ErrFormat):
		writeError(w, http.StatusBadRequest, "invalid_import_file", "the file is not a configuration export")
		return
	case err != nil:
		writeError(w, http.StatusForbidden, "invalid_file_password", "wrong file password or damaged file")
		return
	}
	config, err := store.DecodeConfiguration(plain)
	if err == nil {
		err = store.ImportConfiguration(r.Context(), s.writeDB(), config)
	}
	switch {
	case errors.Is(err, store.ErrImportNotEmpty):
		writeError(w, http.StatusConflict, "import_not_empty", err.Error())
		return
	case errors.Is(err, store.ErrImportInvalid):
		writeError(w, http.StatusBadRequest, "invalid_import_content", err.Error())
		return
	case err != nil:
		slog.Error("admin: import failed", "error", err)
		writeError(w, http.StatusInternalServerError, "import_failed", "could not import the configuration")
		return
	}
	if !s.reloadAfterWrite(w, r) || !s.reloadProxiesAfterWrite(w, r, 0) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": len(config.Tables["providers"]), "client_keys": len(config.Tables["client_keys"]),
	})
}
