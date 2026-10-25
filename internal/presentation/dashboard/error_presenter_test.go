package dashboard

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

func TestErrorPresenter_Mapping(t *testing.T) {
	dashboard, _ := probeDashboard(signedInDependencies())
	cases := []struct {
		err     error
		status  int
		message string
	}{
		{site.ErrSiteNotFound, 404, "not found"},
		{fmt.Errorf("find: %w", team.ErrTeamNotFound), 404, "not found"},
		{team.ErrAdminRequired, 404, "not found"},
		{errors.New("database secret detail"), 500, "something went wrong"},
	}
	for _, testCase := range cases {
		response := httptest.NewRecorder()

		dashboard.presentError(response, httptest.NewRequest("GET", "/", nil), testCase.err)

		if response.Code != testCase.status || !strings.Contains(response.Body.String(), testCase.message) || strings.Contains(response.Body.String(), "secret") {
			t.Errorf("%v: %d, want %d %q", testCase.err, response.Code, testCase.status, testCase.message)
		}
	}
}
