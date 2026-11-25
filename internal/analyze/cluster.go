package analyze

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Cluster is one group of findings that say the same thing.
type Cluster struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Recurring         bool           `json:"recurring"`
	Count             int            `json:"count"`
	Runs              int            `json:"runs"`
	Changes           int            `json:"changes"`
	Tasks             int            `json:"tasks"`
	FirstSeen         string         `json:"first_seen,omitempty"`
	LastSeen          string         `json:"last_seen,omitempty"`
	Reviewers         map[string]int `json:"reviewers,omitempty"`
	Categories        map[string]int `json:"categories,omitempty"`
	TopPaths          []string       `json:"top_paths,omitempty"`
	TopPackages       []string       `json:"top_packages,omitempty"`
	Quotes            []Quote        `json:"quotes,omitempty"`
	RepeatedNextRound int            `json:"repeated_next_round"`
	Findings          []Finding      `json:"findings,omitempty"`

	members []Finding
}

// Quote is one finding text kept for the reader, with the file it came from.
type Quote struct {
	Text string `json:"text"`
	File string `json:"file"`
}

// buildClusters groups findings by normalized overlap, then names and orders
// them. Finding order never changes the result because every pair is compared
// and the final sort is total.
func buildClusters(findings []Finding, thresholds Thresholds, full bool) []Cluster {
	if len(findings) == 0 {
		return nil
	}
	sorted := append([]Finding(nil), findings...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return findingLess(sorted[i], sorted[j])
	})

	parents := make([]int, len(sorted))
	for i := range parents {
		parents[i] = i
	}
	find := func(index int) int {
		for parents[index] != index {
			parents[index] = parents[parents[index]]
			index = parents[index]
		}
		return index
	}
	union := func(a, b int) {
		rootA, rootB := find(a), find(b)
		if rootA != rootB {
			parents[rootB] = rootA
		}
	}
	for i := range sorted {
		for j := i + 1; j < len(sorted); j++ {
			threshold := thresholds.CrossCategory
			if strings.EqualFold(sorted[i].Category, sorted[j].Category) {
				threshold = thresholds.SameCategory
			}
			if jaccard(sorted[i].tokens, sorted[j].tokens) >= threshold {
				union(i, j)
			}
		}
	}

	groups := make(map[int][]Finding)
	for i, finding := range sorted {
		root := find(i)
		groups[root] = append(groups[root], finding)
	}

	corpus := termCorpus(sorted)
	clusters := make([]Cluster, 0, len(groups))
	for _, members := range groups {
		cluster := newCluster(members, corpus, len(sorted), thresholds, full)
		clusters = append(clusters, cluster)
	}
	sort.SliceStable(clusters, func(i, j int) bool {
		if clusters[i].Recurring != clusters[j].Recurring {
			return clusters[i].Recurring
		}
		if clusters[i].Count != clusters[j].Count {
			return clusters[i].Count > clusters[j].Count
		}
		if clusters[i].LastSeen != clusters[j].LastSeen {
			return clusters[i].LastSeen > clusters[j].LastSeen
		}
		if clusters[i].FirstSeen != clusters[j].FirstSeen {
			return clusters[i].FirstSeen > clusters[j].FirstSeen
		}
		if clusters[i].Name != clusters[j].Name {
			return clusters[i].Name < clusters[j].Name
		}
		return findingLess(clusters[i].members[0], clusters[j].members[0])
	})
	for i := range clusters {
		clusters[i].ID = fmt.Sprintf("cluster-%02d", i+1)
	}
	countRepeats(clusters)
	return clusters
}

// findingLess is the total order that makes clustering independent of input
// order.
func findingLess(a, b Finding) bool {
	switch {
	case a.Run != b.Run:
		return a.Run < b.Run
	case a.File != b.File:
		return a.File < b.File
	case a.Path != b.Path:
		return a.Path < b.Path
	case a.Line != b.Line:
		return a.Line < b.Line
	case a.Rule != b.Rule:
		return a.Rule < b.Rule
	default:
		return a.Fix < b.Fix
	}
}

// newCluster computes one group's facts and name.
func newCluster(members []Finding, corpus map[string]int, total int, thresholds Thresholds, full bool) Cluster {
	cluster := Cluster{
		Count:      len(members),
		Reviewers:  map[string]int{},
		Categories: map[string]int{},
		members:    members,
	}
	runs := map[string]bool{}
	changes := map[string]bool{}
	tasks := map[string]bool{}
	paths := map[string]int{}
	packages := map[string]int{}
	var quotes []Quote
	for _, finding := range members {
		runs[finding.Run] = true
		changes[finding.Change] = true
		tasks[finding.Run+"|"+finding.taskKey] = true
		cluster.Reviewers[valueOr(finding.Reviewer, "unknown")]++
		cluster.Categories[valueOr(finding.Category, "uncategorized")]++
		if finding.Path != "" {
			paths[finding.Path]++
			if dir := path.Dir(finding.Path); dir != "." && dir != "" {
				packages[dir]++
			}
		}
		quotes = append(quotes, Quote{Text: valueOr(finding.Rule, finding.Fix), File: finding.File})
		cluster.FirstSeen = earlier(cluster.FirstSeen, finding.At)
		cluster.LastSeen = later(cluster.LastSeen, finding.At)
	}
	cluster.Runs = len(runs)
	cluster.Changes = len(changes)
	cluster.Tasks = len(tasks)
	cluster.TopPaths = topKeys(paths, topPathLimit)
	cluster.TopPackages = topKeys(packages, topPackageLimit)
	cluster.Quotes = shortestQuotes(quotes, quoteLimit)
	cluster.Name = clusterName(members, corpus, total)
	cluster.Recurring = cluster.Count >= thresholds.MinCount && cluster.Runs >= thresholds.MinRuns
	if full {
		cluster.Findings = append([]Finding(nil), members...)
	}
	return cluster
}

// countRepeats marks findings that came back in the next round of the same
// work unit, which means the worker did not fix them.
func countRepeats(clusters []Cluster) {
	byRound := make(map[string]map[string]bool)
	for _, cluster := range clusters {
		for _, finding := range cluster.members {
			if finding.Round <= 0 {
				continue
			}
			key := roundKey(finding)
			if byRound[key] == nil {
				byRound[key] = map[string]bool{}
			}
			byRound[key][cluster.ID] = true
		}
	}
	for i := range clusters {
		total := 0
		for _, finding := range clusters[i].members {
			if finding.Round <= 0 {
				continue
			}
			next := roundKey(finding, 1)
			if byRound[next][clusters[i].ID] {
				total++
			}
		}
		clusters[i].RepeatedNextRound = total
	}
}

// roundKey names one work unit's round, optionally the next one.
func roundKey(finding Finding, add ...int) string {
	round := finding.Round
	if len(add) > 0 {
		round += add[0]
	}
	return finding.Run + "|" + finding.taskKey + "|" + strconv.Itoa(round)
}

// jaccard is the overlap of two token sets.
func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	intersection := 0
	for token := range a {
		if b[token] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	return float64(intersection) / float64(union)
}

// termCorpus counts how many findings hold each term.
func termCorpus(findings []Finding) map[string]int {
	corpus := make(map[string]int)
	for _, finding := range findings {
		for token := range finding.tokens {
			corpus[token]++
		}
	}
	return corpus
}

// clusterName picks the three terms that are most common inside the cluster and
// rarest in the corpus.
func clusterName(members []Finding, corpus map[string]int, total int) string {
	counts := make(map[string]int)
	for _, member := range members {
		for token := range member.tokens {
			if isPlaceholder(token) {
				continue
			}
			counts[token]++
		}
	}
	type scored struct {
		term  string
		score int
		count int
	}
	terms := make([]scored, 0, len(counts))
	for term, count := range counts {
		terms = append(terms, scored{
			term:  term,
			score: count * (total - corpus[term] + 1),
			count: count,
		})
	}
	sort.Slice(terms, func(i, j int) bool {
		if terms[i].score != terms[j].score {
			return terms[i].score > terms[j].score
		}
		if terms[i].count != terms[j].count {
			return terms[i].count > terms[j].count
		}
		return terms[i].term < terms[j].term
	})
	limit := min(3, len(terms))
	if limit == 0 {
		return "uncategorized"
	}
	words := make([]string, 0, limit)
	for _, term := range terms[:limit] {
		words = append(words, term.term)
	}
	return strings.Join(words, " ")
}

// topKeys returns the highest-count keys, breaking ties by key.
func topKeys(counts map[string]int, limit int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > limit {
		keys = keys[:limit]
	}
	return keys
}

// shortestQuotes keeps the shortest distinct quotes.
func shortestQuotes(quotes []Quote, limit int) []Quote {
	sort.SliceStable(quotes, func(i, j int) bool {
		if len(quotes[i].Text) != len(quotes[j].Text) {
			return len(quotes[i].Text) < len(quotes[j].Text)
		}
		if quotes[i].Text != quotes[j].Text {
			return quotes[i].Text < quotes[j].Text
		}
		return quotes[i].File < quotes[j].File
	})
	kept := make([]Quote, 0, limit)
	seen := make(map[string]bool, len(quotes))
	for _, quote := range quotes {
		if quote.Text == "" {
			continue
		}
		if seen[quote.Text] {
			continue
		}
		seen[quote.Text] = true
		kept = append(kept, quote)
		if len(kept) == limit {
			break
		}
	}
	return kept
}

// earlier returns the smaller non-empty RFC 3339 time.
func earlier(current, candidate string) string {
	if candidate == "" || (current != "" && current <= candidate) {
		return current
	}
	return candidate
}

// later returns the larger non-empty RFC 3339 time.
func later(current, candidate string) string {
	if candidate == "" || current >= candidate {
		return current
	}
	return candidate
}

// valueOr returns fallback for an empty value.
func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
