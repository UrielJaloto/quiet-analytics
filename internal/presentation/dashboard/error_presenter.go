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

func (m formMessages) findMessage(err error) (string, bool) {
	for _, known := range m {
		if errors.Is(err, known.err) {
			return known.message, true
		}
	}
	return "", false
}

type formFailure struct {
	page     string
	data     any
	messages formMessages
	err      error
}

func (d *Dashboard) presentFormError(writer http.ResponseWriter, request *http.Request, failure formFailure) {
	message, known := failure.messages.findMessage(failure.err)
	if !known {
		d.presentError(writer, request, failure.err)
		return
	}
	d.render(writer, request, page{name: failure.page, status: http.StatusUnprocessableEntity, data: failure.data, message: message})
}

func (d *Dashboard) presentError(writer http.ResponseWriter, request *http.Request, err error) {
	for _, hidden := range hiddenResources {
		if errors.Is(err, hidden) {
			d.render(writer, request, page{name: errorPage, status: http.StatusNotFound, data: messageNotFound})
			return
		}
	}
	d.log.Error("dashboard request", slog.String("error", err.Error()))
	d.render(writer, request, page{name: errorPage, status: http.StatusInternalServerError, data: internalError})
}
