package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPaginateActivity(t *testing.T) {
	items := []activityItem{
		{ID: "4", At: time.Unix(4, 0)},
		{ID: "3", At: time.Unix(3, 0)},
		{ID: "2", At: time.Unix(2, 0)},
		{ID: "1", At: time.Unix(1, 0)},
	}
	page := paginateActivity(items, activityQuery{Offset: 1, Limit: 2}, len(items))
	if len(page.Items) != 2 || page.Items[0].ID != "3" || page.Items[1].ID != "2" {
		t.Fatalf("paginateActivity() items = %#v", page.Items)
	}
	if !page.Pagination.HasMore || page.Pagination.Offset != 1 || page.Pagination.Limit != 2 || page.Pagination.Total != 4 {
		t.Fatalf("paginateActivity() pagination = %#v", page.Pagination)
	}

	last := paginateActivity(items, activityQuery{Offset: 3, Limit: 2}, len(items))
	if len(last.Items) != 1 || last.Items[0].ID != "1" || last.Pagination.HasMore {
		t.Fatalf("paginateActivity() last page = %#v", last)
	}
}

func TestActivityRejectsInvalidFilter(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/events?kind=unknown", nil)
	response := httptest.NewRecorder()
	server := &Server{}

	server.activity(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("activity() status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestActivityCount(t *testing.T) {
	if got := activityCount(1, "change"); got != "1 change" {
		t.Fatalf("activityCount(1) = %q", got)
	}
	if got := activityCount(2, "item"); got != "2 items" {
		t.Fatalf("activityCount(2) = %q", got)
	}
}
