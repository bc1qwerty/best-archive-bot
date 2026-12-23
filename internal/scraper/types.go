package scraper

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/bc1qwerty/best-archive-bot/internal/config"
)

// Post represents a single community post.
type Post struct {
	Title         string
	URL           string
	Community     string // English key (e.g. "dcinside")
	CommunityName string // Korean name (e.g. "DC인사이드")
	Votes         int
	Views         int
	Comments      int
}

// Scraper defines the interface all community scrapers must implement.
type Scraper interface {
	Name() string
	FetchBestPosts(client *http.Client) ([]Post, error)
}

// baseScraper provides common fields and helpers shared by all scrapers.
type baseScraper struct {
	community     string
	communityName string
	baseURL       string
	encoding      string
	dataRequired  bool // if true, posts with 0/0/0 stats are filtered out
}

// normalizeTitle unescapes HTML entities then collapses every run of
// whitespace -- newlines, tabs, indentation, and NBSP from layout markup --
// into a single space. Scrapers read titles via goquery Selection.Text(),
// which concatenates nested text nodes verbatim; sites whose title anchor
// wraps nested markup (e.g. ruliweb's "flex" anchor, humoruniv) would
// otherwise keep embedded newlines and indentation inside the title.
func normalizeTitle(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// makePost creates a Post with a whitespace-normalized, html-unescaped title.
func (b *baseScraper) makePost(title, url string, votes, views, comments int) Post {
	return Post{
		Title:         normalizeTitle(title),
		URL:           url,
		Community:     b.community,
		CommunityName: b.communityName,
		Votes:         votes,
		Views:         views,
		Comments:      comments,
	}
}

var firstIntRe = regexp.MustCompile(`\d[\d,]*`)

// firstInt 는 text 의 첫 숫자를 읽는다(천 단위 쉼표 허용). 없으면 0.
// «(35)», «[23/2]», «조회 15,481» 처럼 괄호·접두어가 붙은 칸을 그대로 넘기면 된다.
func firstInt(text string) int {
	v, _ := strconv.Atoi(strings.ReplaceAll(firstIntRe.FindString(text), ",", ""))
	return v
}

// thresholds 는 인기 판정 기준이다. 0 인 지표는 판정에 쓰지 않는다.
type thresholds struct{ votes, views, comments int }

// communityThresholds 는 커뮤니티별 기준이다. 없으면 config 의 전역 기준을 쓴다.
//
// 목록마다 지표의 자릿수와 회전 속도가 달라 전역 기준 하나로는 하루 건수가
// 0.2~218건으로 갈렸다(허브 실측 2026-10-23~11-05). 커뮤니티당 하루 15~30건을
// 목표로 그날 목록 스냅샷의 통과율에 비례해 잡은 값이다. 배포 뒤 허브 건수로 다시 맞춘다.
// 11/8 재조정: 11/7(토) 실측 뽐뿌 32·네이트판 11·82cook 9·인벤 8 을 보고 그 넷만 옮겼다.
// 12/22 재조정(👤 «글이 너무 범람하면 피로하다»): 하루 510건(12/15~21 평균)을 220건 안팎으로. 한 곳에서
// 하루 20건(DC 25건)을 넘지 않게, 넘던 아홉 곳만 올렸다. 배수는 12/22 오전 목록 스냅샷에서 통과 수가
// 그 비율로 줄어드는 값(스냅샷 통과가 5건 아래인 뽐뿌·보배드림은 건수 비의 2/3 제곱). 옆 숫자는 조정 전 하루 평균.
// 12/23 2차: 첫 하루(12/22 10:30~12/23 10:30) 허브 실측 319건. 20건(DC 25건)을 넘은 여섯 곳만 다시 올렸다.
// 화살표 뒤가 그 하루 건수와 이번 배수(12/23 오전 스냅샷 통과 수 기준, 통과 5건 아래는 건수 비의 2/3 제곱).
// 키는 baseScraper.community(TestThresholdKeys 가 대조한다).
var communityThresholds = map[string]thresholds{
	"dcinside":   {votes: 270, views: 51000, comments: 410}, // 121, 2배 → 55, 1.7배
	"ruliweb":    {votes: 200, views: 80000, comments: 300}, // 89, 2배
	"theqoo":     {views: 64000, comments: 960},             // 52, 2배 → 41, 1.6배. 추천 칸이 없다
	"etoland":    {votes: 60, views: 9000, comments: 90},    // 41, 1.5배
	"clien":      {votes: 40, views: 7800, comments: 100},   // 40, 1.4배 → 35, 1.4배
	"inven":      {votes: 175, views: 35000, comments: 210}, // 39, 2배 → 38, 1.75배
	"ppomppu":    {votes: 140, views: 46000, comments: 125}, // 36, 1.4배
	"bobaedream": {votes: 175, views: 32000, comments: 130}, // 29, 1.2배 → 32, 1.35배
	"natepann":   {votes: 24, views: 12000, comments: 24},   // 27, 1.1배 → 27, 1.1배
	"mlbpark":    {votes: 40, views: 10000},                 // 18, 그대로. 목록이 23행이라 더 늘지 않는다
	"cook82":     {views: 7000},                             // 18, 그대로
	"humoruniv":  {votes: 300},                              // 0.3, 주간 베스트라 목록이 거의 안 바뀐다. 전부 통과 수준
	// 12/22 다시 켬(맥에서는 열린다). 목록이 «오늘의 추천·댓글·조회 상위 5개씩» 15행뿐이라 그 안에서도 위쪽만.
	"dvdprime": {votes: 30, views: 6000, comments: 45},
}

func (b *baseScraper) base() *baseScraper { return b }

func (b *baseScraper) thresholds() thresholds {
	if t, ok := communityThresholds[b.community]; ok {
		return t
	}
	return thresholds{config.MinVotes, config.MinViews, config.MinComments}
}

// shouldInclude checks popularity thresholds. ANY one metric passing is enough.
func (b *baseScraper) shouldInclude(p Post) bool {
	hasVotes := p.Votes > 0
	hasViews := p.Views > 0
	hasComments := p.Comments > 0

	if !hasVotes && !hasViews && !hasComments {
		if b.dataRequired {
			return false // individual page crawl failed
		}
		return true // data not provided → exempt
	}
	t := b.thresholds()
	if t.votes > 0 && hasVotes && p.Votes >= t.votes {
		return true
	}
	if t.views > 0 && hasViews && p.Views >= t.views {
		return true
	}
	if t.comments > 0 && hasComments && p.Comments >= t.comments {
		return true
	}
	return false
}

// noticePrefixes are bracketed admin tags that mark board notices rather
// than user posts. Real community/gallery tags (e.g. [싱갤], [유머]) never
// use these words, so matching them is safe.
var noticePrefixes = []string{
	"[공지]", "【공지】", "[안내]", "[필독]", "[이벤트]", "[운영]", "[알림]",
}

// isNoticeTitle reports whether a title looks like a board notice/announcement
// rather than a real post. It is intentionally conservative, bracketed admin
// tags plus a couple of unambiguous phrases, so it does not drop genuine
// popular posts. Per-scraper DOM markers (dcinside num, clien/theqoo classes)
// remain the primary defense; this is a cross-community safety net.
func isNoticeTitle(title string) bool {
	compact := strings.ReplaceAll(title, " ", "")
	for _, p := range noticePrefixes {
		if strings.HasPrefix(compact, p) {
			return true
		}
	}
	if strings.Contains(compact, "갤러리이용안내") || strings.Contains(compact, "운영원칙") {
		return true
	}
	return false
}

// isAllDigits reports whether s is non-empty and consists only of ASCII
// digits. Used to keep only real numbered posts on list pages whose notice
// / survey / ad rows carry a non-numeric marker in the number column.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// filterPosts applies URL validation, notice/popularity filters, and the
// max-posts limit.
func (b *baseScraper) filterPosts(posts []Post) []Post {
	var result []Post
	for _, p := range posts {
		if !strings.HasPrefix(p.URL, "http") {
			continue
		}
		if isNoticeTitle(p.Title) {
			continue
		}
		if !b.shouldInclude(p) {
			continue
		}
		result = append(result, p)
		if len(result) >= config.MaxPostsPerCommunity {
			break
		}
	}
	return result
}

// finish validates the raw (pre-filter) scrape, then applies filterPosts.
// These boards always carry posts, so zero rows before any filtering means
// the list selector no longer matches, a layout change or an anti-bot page
// served as HTTP 200, and must surface as an error instead of a silently
// empty (and green) run. Filtering down to zero afterwards (popularity
// thresholds) remains a normal empty result.
func (b *baseScraper) finish(posts []Post) ([]Post, error) {
	if len(posts) == 0 {
		return nil, &LayoutError{Community: b.communityName}
	}
	return b.filterPosts(posts), nil
}

// LayoutError 는 «요청은 200 인데 목록이 0행» 을 전송 실패와 구분한다.
//
// ⚠왜 별 타입인가 (2026-10-01): 데이터센터 IP 차단(RST·403·헤더 타임아웃)은 다음
// 실행에 저절로 낫는 일이라 이 fleet 은 부분 실패를 warn 으로 내려 왔다. 그런데
// **구조적 실패는 절대 저절로 낫지 않는다.** 이토랜드가 사이트를 다시 지어
// `/bbs/hit.php` 가 홈으로 308 되기 시작한 뒤, 이 0행 경보는 warn 이라 대시보드
// Recent Errors 에도 안 뜨고 텔레그램도 안 가서 **16일간 하루 ~100건씩 쌓이며 아무도
// 몰랐다**(허브 로그 실측 9/16~10/1). 사람이 셀렉터를 고쳐야 하는 일이므로 부분
// 실패여도 error 로 올린다. main.go 의 OnError 가 이 타입을 보고 등급을 되돌린다.
type LayoutError struct {
	Community string
	Reason    string // 비면 «목록 셀렉터 0행»
}

func (e *LayoutError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("%s: %s", e.Community, e.Reason)
	}
	return fmt.Sprintf("%s: 목록 셀렉터 0행, 레이아웃 변경/안티봇 의심", e.Community)
}

// AllScrapers returns a slice of the active community scrapers.
//
// dvdprime was off from 2026-05-20 to 2026-12-22: dvdprime.com answers GitHub
// Actions' datacenter IPs with HTTP 429 on nearly every run. The bot runs on a
// Korean residential line now, where it answers. Take it out again if the bot
// ever goes back to a datacenter host.
func AllScrapers() []Scraper {
	return []Scraper{
		NewBobaedreamScraper(),
		NewClienScraper(),
		NewCook82Scraper(),
		NewDcinsideScraper(),
		NewDvdprimeScraper(),
		NewEtolandScraper(),
		NewHumorunivScraper(),
		NewInvenScraper(),
		NewMlbparkScraper(),
		NewNatepannScraper(),
		NewPpomppuScraper(),
		NewRuliwebScraper(),
		NewTheqooScraper(),
	}
}
