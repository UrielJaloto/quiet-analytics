package statsapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

const (
	messageInvalidKey = "missing or invalid api key"
	messageInternal   = "internal error"
)

var clientErrors = []struct {
	err     error
	status  int
	message string
}{
	{report.ErrInvalidPeriod, http.StatusBadRequest, "invalid period"},
	{report.ErrInvalidFilter, http.StatusBadRequest, "invalid filter"},
	{report.ErrInvalidMetric, http.StatusBadRequest, "invalid metric"},
	{report.ErrInvalidProperty, http.StatusBadRequest, "invalid property"},
	{report.ErrInvalidPagination, http.StatusBadRequest, "invalid limit or page"},
	{site.ErrSiteNotFound, http.StatusNotFound, "site not found"},
}

func presentError(writer http.ResponseWriter, log *slog.Logger, err error) {
	for _, known := range clientErrors {
		if errors.Is(err, known.err) {
			writeError(writer, known.status, known.message)
			return
		}
	}
	writeUnexpected(writer, log, err)
}

func writeUnexpected(writer http.ResponseWriter, log *slog.Logger, err error) {
	log.Error("stats api", slog.String("error", err.Error()))
	writeError(writer, http.StatusInternalServerError, messageInternal)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	encoded, _ := json.Marshal(map[string]string{"error": message})
	writeJSON(writer, status, encoded)
}

func writeJSON(writer http.ResponseWriter, status int, body []byte) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	writer.Write(body)
}
