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

type formMessages []struct {
	err     error
	message string
}

func (m formMessages) find(err error) (string, bool) {
	for _, known := range m {
		if errors.Is(err, known.err) {
			return known.message, true
		}
	}
	return "", false
}

func (d *Dashboard) presentFormError(writer http.ResponseWriter, request *http.Request, page string, data any, messages formMessages, err error) {
	message, known := messages.find(err)
	if !known {
		d.presentError(writer, request, err)
		return
	}
	d.renderMessage(writer, request, http.StatusUnprocessableEntity, page, data, message)
}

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
