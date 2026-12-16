package scraper

import (
	"errors"
	"strings"
	"testing"

	"github.com/bc1qwerty/best-archive-bot/internal/config"
)

// 0행 회차는 여전히 LayoutError 이되, 무슨 페이지가 왔는지 문구에 남아야 한다.
func TestPpomppuZeroRowsCarriesPageHint(t *testing.T) {
	config.RequestDelayMin, config.RequestDelayMax = 0, 0
	srv := serveFixture(t, []byte("<html><head><title>Just a moment...</title></head><body><table></table></body></html>"))
	s := NewPpomppuScraper()
	s.baseURL = srv.URL
	_, err := s.FetchBestPosts(srv.Client())
	var layout *LayoutError
	if !errors.As(err, &layout) {
		t.Fatalf("err=%v, want LayoutError", err)
	}
	for _, want := range []string{"목록 셀렉터 0행", "«Just a moment...»", "tr.baseList 0개", "table 1개"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("문구에 %q 가 없다: %v", want, err)
		}
	}
}
