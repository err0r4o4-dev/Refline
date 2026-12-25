package task

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
)

func TestParseArchivedFilter(t *testing.T) {
	actor, workspace, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	parse := func(query string) (ListFilter, string, error) {
		return parseFilter(httptest.NewRequest("GET", "/?"+query, nil), actor, workspace)
	}
	for query, want := range map[string]bool{"": false, "archived=false": false, "archived=true": true} {
		if filter, _, err := parse(query); err != nil || filter.Archived != want {
			t.Errorf("%q: archived %v, %v", query, filter.Archived, err)
		}
	}
	for _, query := range []string{"archived=", "archived=1", "archived=TRUE"} {
		if _, _, err := parse(query); !errors.Is(err, apperr.ErrInvalid) {
			t.Errorf("accepted %q: %v", query, err)
		}
	}

	_, active, _ := parse("")
	_, scope, _ := parse("archived=true")
	const micros = "1766700000123456"
	cursor := func(value string) string { return "&cursor=" + url.QueryEscape(value) }
	filter, _, err := parse("archived=true" + cursor(scope+"."+micros+"_"+id.String()))
	if err != nil || !filter.AfterArchived.Valid || !filter.AfterArchived.Time.Equal(time.UnixMicro(1766700000123456)) || filter.AfterID.Bytes != id {
		t.Fatalf("archived cursor: %+v, %v", filter, err)
	}
	for _, value := range []string{
		scope + "." + id.String(), scope + ".abc_" + id.String(), scope + ".-1_" + id.String(), scope + "." + micros + "_x",
		scope + "._" + id.String(), active + "." + micros + "_" + id.String(),
	} {
		if _, _, err := parse("archived=true" + cursor(value)); !errors.Is(err, apperr.ErrInvalid) {
			t.Errorf("accepted cursor %q: %v", value, err)
		}
	}
	if _, _, err := parse(cursor(scope + "." + micros + "_" + id.String())); !errors.Is(err, apperr.ErrInvalid) {
		t.Errorf("active list accepted an archived cursor: %v", err)
	}
	if filter, _, err := parse(cursor(active + "." + id.String())); err != nil || filter.AfterID.Bytes != id || filter.AfterArchived.Valid {
		t.Errorf("active cursor changed: %+v, %v", filter, err)
	}
}
