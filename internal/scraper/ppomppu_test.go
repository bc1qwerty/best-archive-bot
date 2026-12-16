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

// 본문이 빈 응답은 차단(일반 오류)이지 레이아웃 변경이 아니다.
func TestPpomppuBlankResponseIsNotLayoutError(t *testing.T) {
	config.RequestDelayMin, config.RequestDelayMax = 0, 0
	srv := serveFixture(t, []byte(""))
	s := NewPpomppuScraper()
	s.baseURL = srv.URL
	posts, err := s.FetchBestPosts(srv.Client())
	if err == nil || len(posts) != 0 {
		t.Fatalf("posts=%d err=%v, want 오류", len(posts), err)
	}
	var layout *LayoutError
	if errors.As(err, &layout) {
		t.Fatalf("빈 응답이 LayoutError 로 올라갔다: %v", err)
	}
}
