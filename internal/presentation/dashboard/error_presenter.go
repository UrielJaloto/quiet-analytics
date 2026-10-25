package dashboard

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

const messageNotFound = "not found"

var hiddenResources = []error{site.ErrSiteNotFound, team.ErrTeamNotFound, team.ErrAdminRequired}

func (d *Dashboard) presentError(writer http.ResponseWriter, request *http.Request, err error) {
	for _, hidden := range hiddenResources {
		if errors.Is(err, hidden) {
			d.render(writer, request, http.StatusNotFound, errorPage, messageNotFound)
			return
		}
	}
	d.log.Error("dashboard request", slog.String("error", err.Error()))
	d.render(writer, request, http.StatusInternalServerError, errorPage, internalError)
}
