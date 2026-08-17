package report

import (
	"errors"
	"testing"
)

func TestParsePage_Cases(t *testing.T) {
	cases := []struct {
		limit, number string
		want          Pagination
		wantErr       error
	}{
		{limit: "", number: "", want: Pagination{Limit: 10, Number: 1}},
		{limit: "100", number: "2", want: Pagination{Limit: 100, Number: 2}},
		{limit: "1", number: "100000", want: Pagination{Limit: 1, Number: 100000}},
		{limit: "0", number: "1", wantErr: ErrInvalidPagination},
		{limit: "101", number: "1", wantErr: ErrInvalidPagination},
		{limit: "10", number: "0", wantErr: ErrInvalidPagination},
		{limit: "x", number: "1", wantErr: ErrInvalidPagination},
		{limit: "10", number: "-1", wantErr: ErrInvalidPagination},
		{limit: "10", number: "100001", wantErr: ErrInvalidPagination},
	}
	for _, testCase := range cases {
		got, err := ParsePage(testCase.limit, testCase.number)

		if got != testCase.want || !errors.Is(err, testCase.wantErr) {
			t.Errorf("ParsePage(%q, %q) = %+v, %v; want %+v, %v", testCase.limit, testCase.number, got, err, testCase.want, testCase.wantErr)
		}
	}
}

func TestPage_Offset(t *testing.T) {
	cases := []struct {
		page Pagination
		want int
	}{
		{page: Pagination{Limit: 10, Number: 1}, want: 0},
		{page: Pagination{Limit: 25, Number: 3}, want: 50},
	}
	for _, testCase := range cases {
		if got := testCase.page.Offset(); got != testCase.want {
			t.Errorf("Offset(%+v) = %d, want %d", testCase.page, got, testCase.want)
		}
	}
}

func TestErrInvalidPagination_Message(t *testing.T) {
	if got := ErrInvalidPagination.Error(); got != "invalid limit or page" {
		t.Errorf("message = %q", got)
	}
}
