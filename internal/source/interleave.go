package source

import (
	"context"
	"errors"
	"fmt"

	"github.com/bc1qwerty/txid-bot-framework/pkg/core"
)

// InterleavingSource fetches items from multiple sub-sources and merges
// them in round-robin order rather than concatenation. This prevents a
// single chatty community from monopolizing the dispatch slots and
// preserves the per-community fairness the pre-framework bot enforced.
//
// Sub-source failures are non-fatal: errors are joined and returned
// alongside whatever items came back, mirroring core.MultiSource so the
// Runner can dispatch partial results.
type InterleavingSource struct {
	Sources []core.Source
	// MaxPerSource caps how many items each sub-source contributes per
	// fetch. 0 means no per-source cap (use the framework's global
	// MaxItemsPerPoll instead).
	MaxPerSource int
	// IsSeen reports whether an item was already dispatched. When set, seen
	// items are dropped BEFORE the MaxPerSource cut.
	//
	// ⚠ 이것 없이 자르면 «지금 가장 뜨거운 N개» 만 후보가 된다. 그 N개가 이미 보낸
	//   글이면 그 아래의 새 글은 영영 차례가 오지 않는다. 2026-11-17 실측: 웃긴대학은
	//   기준 통과 20건인데 11일간 0건(주간 베스트라 상위 3개가 안 바뀐다), MLB파크는
	//   통과 19건에 하루 4건, 인벤·네이트판은 기준을 낮춰도 건수가 그대로였다.
	//   판정 오류는 «안 본 글» 로 친다(러너가 한 번 더 걸러 준다).
	IsSeen func(id string) (bool, error)
	// DupTitle reports whether a post with this title key (TitleKey) was
	// already sent on an earlier run. Such items are dropped before the
	// MaxPerSource cut, like seen ones.
	DupTitle func(titleKey string, it core.Item) bool
	// Streak is told each sub-source's outcome and returns its failures in a
	// row, this poll included. When set, a partial failure whose every failed
	// source is below RoutineStreak is marked Routine.
	Streak func(name string, failed bool) int
}

// RoutineStreak is the number of polls in a row a community has to fail before
// the failure is worth a warning: at one poll every 15 minutes, 45 minutes dark.
const RoutineStreak = 3

func NewInterleavingSource(sources ...core.Source) *InterleavingSource {
	return &InterleavingSource{Sources: sources}
}

// Name returns a stable identifier so bot_seen keys remain consistent
// regardless of sub-source ordering changes.
func (s *InterleavingSource) Name() string {
	return "best-archive-interleaved"
}

// Fetch pulls from each sub-source then interleaves: pick #0 from each
// in order, then #1 from each, etc. Sub-sources that ran out keep being
// skipped until the longest queue is drained.
func (s *InterleavingSource) Fetch(ctx context.Context) ([]core.Item, error) {
	buckets := make([][]core.Item, 0, len(s.Sources))
	var errs []error
	maxLen := 0
	// Posts the communities returned, counted before the seen filter. A quiet run
	// where the healthy communities had nothing new is not a total failure.
	fetched := 0
	routine := s.Streak != nil

	for _, src := range s.Sources {
		items, err := src.Fetch(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("source %s: %w", src.Name(), err))
		}
		if s.Streak != nil && s.Streak(src.Name(), err != nil) >= RoutineStreak {
			routine = false
		}
		fetched += len(items)
		if s.IsSeen != nil || s.DupTitle != nil {
			fresh := make([]core.Item, 0, len(items))
			for _, it := range items {
				if s.IsSeen != nil {
					if seen, serr := s.IsSeen(it.ID); serr == nil && seen {
						continue
					}
				}
				if s.DupTitle != nil {
					if key := TitleKey(it.Title); key != "" && s.DupTitle(key, it) {
						continue
					}
				}
				fresh = append(fresh, it)
			}
			items = fresh
		}
		if s.MaxPerSource > 0 && len(items) > s.MaxPerSource {
			items = items[:s.MaxPerSource]
		}
		buckets = append(buckets, items)
		if len(items) > maxLen {
			maxLen = len(items)
		}
	}

	out := make([]core.Item, 0)
	seenTitle := make(map[string]bool)
	for i := 0; i < maxLen; i++ {
		for _, b := range buckets {
			if i >= len(b) {
				continue
			}
			// Drop exact cross-posts: the identical headline appearing in
			// more than one community collapses to its first (highest
			// round-robin priority = hottest) occurrence.
			if key := TitleKey(b[i].Title); key != "" {
				if seenTitle[key] {
					continue
				}
				seenTitle[key] = true
			}
			out = append(out, b[i])
		}
	}

	if len(errs) > 0 {
		joined := errors.Join(errs...)
		// Korean community sites block GitHub Actions' datacenter IPs
		// intermittently (RST during handshake, header timeout), and the
		// in-run retries reuse the same blocked IP so they cannot help. As
		// long as some other community still returned posts, the run is
		// degraded rather than broken, flag it so the caller can log it
		// below error level instead of paging on routine upstream blocking.
		// Until 2026-12-18 this looked at the unseen posts only: at night, a few
		// routine timeouts plus nothing new elsewhere paged as a total failure.
		if fetched > 0 {
			return out, &PartialFetchError{Err: joined, Routine: routine}
		}
		return out, &TotalFetchError{Err: joined}
	}
	return out, nil
}

// PartialFetchError wraps sub-source failures that occurred on a fetch which
// still produced items.
type PartialFetchError struct {
	Err error
	// Routine: no failed community has been failing for RoutineStreak polls in
	// a row yet. The next poll usually picks its posts up.
	Routine bool
}

func (e *PartialFetchError) Error() string { return e.Err.Error() }

func (e *PartialFetchError) Unwrap() error { return e.Err }

// TotalFetchError wraps sub-source failures on a fetch where no community
// returned any post (seen or not). The run delivered nothing, so the caller must fail the
// process (nonzero exit) instead of ending green, otherwise the GHA
// failure alert and the consecutive-failure guard never see it.
type TotalFetchError struct {
	Err error
}

func (e *TotalFetchError) Error() string { return e.Err.Error() }

func (e *TotalFetchError) Unwrap() error { return e.Err }
