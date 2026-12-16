package scraper

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var ppomppuVoteRe = regexp.MustCompile(`(\d+)\s*-\s*\d+`)

// PpomppuScraper scrapes 뽐뿌 hot posts (EUC-KR).
type PpomppuScraper struct {
	baseScraper
}

func NewPpomppuScraper() *PpomppuScraper {
	return &PpomppuScraper{
		baseScraper: baseScraper{
			community:     "ppomppu",
			communityName: "뽐뿌",
			baseURL:       "https://www.ppomppu.co.kr",
			encoding:      "euc-kr",
		},
	}
}

func (s *PpomppuScraper) Name() string { return s.communityName }

func (s *PpomppuScraper) FetchBestPosts(client *http.Client) ([]Post, error) {
	doc, err := fetchDocument(client, fmt.Sprintf("%s/hot.php", s.baseURL), s.encoding, s.baseURL)
	if err != nil {
		return nil, err
	}

	var posts []Post
	seen := make(map[string]bool)

	doc.Find("tr.baseList.bbs_new1").Each(func(_ int, row *goquery.Selection) {
		// Skip ad/sponsored categories
		tds := row.Find("td")
		if tds.Length() > 0 {
			cat := strings.TrimSpace(tds.First().Text())
			switch cat {
			case "렌탈업체", "뽐뿌스폰서", "가전견적상담", "휴대폰업체":
				return
			}
		}

		// Find the text-bearing a.baseList-title
		var aTag *goquery.Selection
		row.Find("a.baseList-title").Each(func(_ int, a *goquery.Selection) {
			if strings.TrimSpace(a.Text()) != "" && aTag == nil {
				aTag = a
			}
		})
		if aTag == nil {
			return
		}
		title := strings.TrimSpace(aTag.Text())
		href, exists := aTag.Attr("href")
		if !exists || href == "" || title == "" {
			return
		}

		// Skip AD posts
		if strings.HasPrefix(title, "AD") {
			return
		}

		// Parse votes: "N - N" pattern
		votes := 0
		views := 0
		spaceTds := row.Find("td.baseList-space")
		spaceTds.Each(func(_ int, td *goquery.Selection) {
			text := strings.TrimSpace(td.Text())
			m := ppomppuVoteRe.FindStringSubmatch(text)
			if m != nil && votes == 0 {
				if v, err := strconv.Atoi(m[1]); err == nil {
					votes = v
				}
			}
		})

		// Views: last td.baseList-space
		if spaceTds.Length() > 0 {
			lastTd := spaceTds.Last()
			viewsText := strings.TrimSpace(strings.ReplaceAll(lastTd.Text(), ",", ""))
			if v, err := strconv.Atoi(viewsText); err == nil {
				views = v
			}
		}

		var url string
		if strings.HasPrefix(href, "http") {
			url = href
		} else if strings.HasPrefix(href, "/") {
			url = s.baseURL + href
		} else {
			url = s.baseURL + "/" + href
		}

		// Deduplicate by URL
		if !seen[url] {
			seen[url] = true
			comments := firstInt(row.Find("span.list_comment2").First().Text())
			posts = append(posts, s.makePost(title, url, votes, views, comments))
		}
	})

	if len(posts) == 0 {
		if ppomppuServedBlank(doc) {
			return nil, fmt.Errorf("%s: 빈 응답(본문 0자, 차단 추정)", s.communityName)
		}
		return nil, &LayoutError{Community: s.communityName, Reason: "목록 셀렉터 0행 " + ppomppuPageHint(doc)}
	}
	return s.finish(posts)
}

// ppomppuPageHint 는 0행 회차에 무엇이 왔는지 남긴다. 2026-12-12 부터 GHA 에서 하루
// 몇 회꼴로 0행이 오는데 같은 날 수집은 평소대로라 차단 페이지로 보인다. 그 모양을
// 확인해 보배드림처럼 차단과 레이아웃 변경을 가르기 위한 표본이다.
func ppomppuPageHint(doc *goquery.Document) string {
	title := []rune(strings.Join(strings.Fields(doc.Find("title").First().Text()), " "))
	if len(title) > 40 {
		title = title[:40]
	}
	html, _ := doc.Html()
	return fmt.Sprintf("(제목 «%s», %d자, tr.baseList %d개, table %d개)",
		string(title), len([]rune(html)), doc.Find("tr.baseList").Length(), doc.Find("table").Length())
}

// ppomppuServedBlank 는 본문이 아예 빈 응답이다. 12/16~17 표본 6건이 전부 이 모양
// (파싱 결과 «<html><head></head><body></body></html>» 39자)이고 같은 날 수집은
// 평소대로라 차단으로 본다. 레이아웃이 바뀐 페이지는 비어 있지 않으니 LayoutError 로 남는다.
func ppomppuServedBlank(doc *goquery.Document) bool {
	return doc.Find("body *").Length() == 0 && strings.TrimSpace(doc.Text()) == ""
}
