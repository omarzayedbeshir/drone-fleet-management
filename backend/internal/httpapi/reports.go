package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/reports"
)

func registerReports(mux *http.ServeMux, a *authHandler, s *reports.Store) {
	mux.HandleFunc("GET /api/v1/reports/{kind}/{format}", a.authenticated(func(w http.ResponseWriter, r *http.Request) {
		kind, format := r.PathValue("kind"), r.PathValue("format")
		if r.URL.RawQuery != "" || format != "csv" && format != "pdf" && format != "json" {
			writeError(w, 400, "Invalid report format or query")
			return
		}
		t, err := s.Read(r.Context(), currentUser(r), kind)
		if err != nil {
			switch {
			case errors.Is(err, reports.ErrKind):
				writeError(w, 400, err.Error())
			case errors.Is(err, reports.ErrTooLarge):
				writeError(w, 422, err.Error())
			case errors.Is(err, reports.ErrForbidden):
				writeError(w, 403, err.Error())
			default:
				slog.Error("Report read failed", "error", err)
				writeError(w, 503, "Reporting is temporarily unavailable")
			}
			return
		}
		if format == "json" {
			if t.Rows == nil {
				t.Rows = [][]string{}
			}
			writeJSON(w, 200, t)
			return
		}
		var data []byte
		if format == "csv" {
			data, err = reports.CSV(t)
			if err != nil {
				writeError(w, 500, "Report could not be generated")
				return
			}
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		} else {
			data = reports.PDF(t)
			w.Header().Set("Content-Type", "application/pdf")
		}
		w.Header().Set("Content-Disposition", `attachment; filename="aerosync-`+kind+`.`+format+`"`)
		_, _ = w.Write(data)
	}, auth.FleetManager))
}
