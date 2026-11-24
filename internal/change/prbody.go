package change

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

const (
	maxPRMermaidDiagrams = 2
	maxPRNotes           = 3
	maxCaptionLen        = 100
	maxSummaryLen        = 80
)

var (
	inlineCodePattern = regexp.MustCompile("`([^`]+)`")
	orderedListPrefix = regexp.MustCompile(`^\d+[.)]\s+`)
)

// PRBodyLinks holds optional URLs or repo-relative paths for the PR footer.
// Empty fields omit their link.
type PRBodyLinks struct {
	Proposal string
	Design   string
	ADR      string
}

// PRBodyInput supplies the source documents and links used to draft a PR body.
type PRBodyInput struct {
	Slug     string
	ADRBody  string // preferred: full ADR file contents (front matter + body)
	Proposal string // fallback when ADRBody is empty
	Closeout string // optional fallback when ADRBody is empty
	Summary  string // optional fallback when ADRBody is empty
	Links    PRBodyLinks
}

type prSource struct {
	context      string
	decision     string
	overview     string
	consequences string
	phases       string
}

type mermaidDiagram struct {
	caption string
	body    string
}

type detailsBlock struct {
	summary string
	bullets []string
}

// PRTitle extracts the pull request title from the H1 heading of ADRBody,
// falling back to Proposal's H1 heading, then fallback, then in.Slug.
func PRTitle(in PRBodyInput, fallback string) string {
	for _, doc := range []string{in.ADRBody, in.Proposal} {
		if strings.TrimSpace(doc) == "" {
			continue
		}
		_, body, _ := frontmatter.Split([]byte(doc))
		if title := strings.TrimSpace(markdown.Title(string(body))); title != "" {
			return title
		}
	}
	if fb := strings.TrimSpace(fallback); fb != "" {
		return fb
	}
	return strings.TrimSpace(in.Slug)
}

// RenderPRBody drafts a concise, deterministic Markdown PR body from a closed
// ADR or an active change's proposal, close-out, and run summary.
func RenderPRBody(in PRBodyInput) (string, error) {
	src, err := parsePRBodySource(in)
	if err != nil {
		return "", err
	}

	var sections []string

	if intent := buildPRIntent(src.context, src.decision); intent != "" {
		sections = append(sections, "## Intent\n\n"+intent)
	}

	diagrams := extractMermaidDiagrams(src.overview, maxPRMermaidDiagrams)
	if len(diagrams) == 0 {
		diagrams = extractMermaidDiagrams(src.decision, maxPRMermaidDiagrams)
	}
	details, notes := parseConsequences(src.consequences)
	if len(details) == 0 && src.phases != "" {
		details = parseSummaryPhases(src.phases)
	}

	if changes := buildPRChanges(diagrams, details); changes != "" {
		sections = append(sections, "## Changes\n\n"+changes)
	}

	if len(notes) > 0 {
		if len(notes) > maxPRNotes {
			notes = notes[:maxPRNotes]
		}
		var b strings.Builder
		b.WriteString("## Notes\n")
		for _, note := range notes {
			b.WriteString("\n- ")
			b.WriteString(note)
		}
		sections = append(sections, b.String())
	}

	if footer := buildPRFooter(in.Links); footer != "" {
		sections = append(sections, footer)
	}

	if len(sections) == 0 {
		return "", nil
	}
	return strings.Join(sections, "\n\n") + "\n", nil
}

func parsePRBodySource(in PRBodyInput) (prSource, error) {
	if strings.TrimSpace(in.ADRBody) != "" {
		_, body, _ := frontmatter.Split([]byte(in.ADRBody))
		bodyStr := string(body)
		ctx, _ := markdown.SectionBody(bodyStr, SectionContext)
		dec, _ := markdown.SectionBody(bodyStr, SectionDecision)
		over, _ := markdown.SectionBody(bodyStr, SectionOverview)
		cons, _ := markdown.SectionBody(bodyStr, SectionConsequences)
		return prSource{
			context:      ctx,
			decision:     dec,
			overview:     over,
			consequences: cons,
		}, nil
	}

	if strings.TrimSpace(in.Proposal) != "" {
		_, propBody, _ := frontmatter.Split([]byte(in.Proposal))
		propStr := string(propBody)
		ctx, _ := markdown.SectionBody(propStr, SectionContext)
		dec, _ := markdown.SectionBody(propStr, SectionDecision)

		var over, cons, phases string
		if strings.TrimSpace(in.Closeout) != "" {
			_, closeBody, _ := frontmatter.Split([]byte(in.Closeout))
			closeStr := string(closeBody)
			over, _ = markdown.SectionBody(closeStr, SectionOverview)
			cons, _ = markdown.SectionBody(closeStr, SectionConsequences)
		}
		if strings.TrimSpace(in.Summary) != "" {
			_, sumBody, _ := frontmatter.Split([]byte(in.Summary))
			phases, _ = markdown.SectionBody(string(sumBody), SummaryPhasesHeading)
		}
		return prSource{
			context:      ctx,
			decision:     dec,
			overview:     over,
			consequences: cons,
			phases:       phases,
		}, nil
	}

	if in.Slug != "" {
		return prSource{}, fmt.Errorf("change %q has neither ADR nor proposal content", in.Slug)
	}
	return prSource{}, errors.New("PR body requires ADR or proposal content")
}

func buildPRIntent(contextBody, decisionBody string) string {
	ctxPara := extractOpeningParagraph(contextBody, false)
	decPara := extractOpeningParagraph(decisionBody, true)

	ctxSents := splitSentences(ctxPara)
	decSents := splitSentences(decPara)

	var picked []string
	switch {
	case len(ctxSents) > 0 && len(decSents) > 0:
		ctxLimit := min(2, len(ctxSents))
		picked = append(picked, ctxSents[:ctxLimit]...)
		decLimit := min(3-len(picked), len(decSents))
		picked = append(picked, decSents[:decLimit]...)
	case len(ctxSents) > 0:
		picked = append(picked, ctxSents[:min(3, len(ctxSents))]...)
	case len(decSents) > 0:
		picked = append(picked, decSents[:min(3, len(decSents))]...)
	}

	return strings.Join(picked, " ")
}

func extractOpeningParagraph(body string, skipMeta bool) string {
	cleaned := htmlComment.ReplaceAllString(body, "")
	lines := strings.Split(cleaned, "\n")

	var (
		inFence   bool
		fenceChar byte
		fenceLen  int
		para      []string
	)

	flush := func() (string, bool) {
		if len(para) == 0 {
			return "", false
		}
		joined := strings.Join(strings.Fields(strings.Join(para, " ")), " ")
		para = nil
		if joined == "" || (skipMeta && isDecisionMetaParagraph(joined)) {
			return "", false
		}
		return joined, true
	}

	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if inFence {
			if isClosingFence(raw, fenceChar, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, length, _, ok := markdown.FenceLine(raw); ok {
			if len(para) == 1 && len(para[0]) <= maxCaptionLen {
				para = nil
			}
			if p, ok := flush(); ok {
				return p
			}
			inFence = true
			fenceChar, fenceLen = ch, length
			continue
		}
		if trimmed == "" || isHeadingLine(trimmed) || isListLine(trimmed) ||
			strings.HasPrefix(trimmed, ">") || strings.HasPrefix(trimmed, "|") {
			if trimmed == "" && len(para) == 1 && len(para[0]) <= maxCaptionLen && nextNonBlankIsFence(lines, i+1) {
				para = nil
			}
			if p, ok := flush(); ok {
				return p
			}
			continue
		}
		para = append(para, trimmed)
	}
	if p, ok := flush(); ok {
		return p
	}
	return ""
}

func nextNonBlankIsFence(lines []string, start int) bool {
	for i := start; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		_, _, _, ok := markdown.FenceLine(lines[i])
		return ok
	}
	return false
}

func isDecisionMetaParagraph(p string) bool {
	clean := strings.ToLower(strings.TrimSpace(strings.TrimLeft(p, "*")))
	for _, prefix := range []string{
		"why this way",
		"why `",
		"effort is",
		"complexity is",
		"risk is",
		"complexity and risk",
		"this beats",
		"no high-level doc",
	} {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

func isHeadingLine(trimmed string) bool {
	_, _, ok := markdown.ParseHeading(trimmed)
	return ok
}

func isListLine(trimmed string) bool {
	for _, prefix := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return orderedListPrefix.MatchString(trimmed)
}

// splitSentences splits prose into sentences while ignoring dots inside
// inline code spans, filenames/URLs, and common abbreviations.
func splitSentences(p string) []string {
	p = strings.TrimSpace(p)
	if p == "" {
		return nil
	}
	var out []string
	start := 0
	inCode := false
	for i := 0; i < len(p); i++ {
		if p[i] == '`' {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		if p[i] != '.' && p[i] != '!' && p[i] != '?' {
			continue
		}
		end := i + 1
		if end < len(p) && (p[end] == '"' || p[end] == '\'' || p[end] == ')') {
			end++
		}
		if end < len(p) && !unicode.IsSpace(rune(p[end])) {
			continue
		}
		if p[i] == '.' && endsWithAbbreviation(p[:i]) {
			continue
		}
		if s := strings.TrimSpace(p[start:end]); s != "" {
			out = append(out, s)
		}
		start = end
		i = end - 1
	}
	if rest := strings.TrimSpace(p[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func endsWithAbbreviation(prefix string) bool {
	lower := strings.ToLower(prefix)
	for _, abbr := range []string{"e.g", "i.e", "etc", "vs"} {
		if strings.HasSuffix(lower, abbr) {
			pos := len(lower) - len(abbr)
			if pos == 0 || !unicode.IsLetter(rune(lower[pos-1])) {
				return true
			}
		}
	}
	return false
}

func isClosingFence(line string, fenceChar byte, fenceLen int) bool {
	ch, length, rest, ok := markdown.FenceLine(line)
	return ok && ch == fenceChar && length >= fenceLen && rest == ""
}

func extractMermaidDiagrams(sectionBody string, limit int) []mermaidDiagram {
	if strings.TrimSpace(sectionBody) == "" || limit <= 0 {
		return nil
	}
	fences, _ := markdown.Fences(sectionBody)
	lines := strings.Split(sectionBody, "\n")

	var diagrams []mermaidDiagram
	for _, f := range fences {
		if f.Lang != "mermaid" {
			continue
		}
		diagrams = append(diagrams, mermaidDiagram{
			caption: precedingCaption(lines, f.Line),
			body:    f.Body,
		})
		if len(diagrams) >= limit {
			break
		}
	}
	return diagrams
}

func precedingCaption(lines []string, fenceLine int) string {
	idx := fenceLine - 2 // 0-based line immediately above the opening fence
	if idx >= 0 && strings.TrimSpace(lines[idx]) == "" {
		idx--
	}
	if idx < 0 {
		return ""
	}
	cand := strings.TrimSpace(lines[idx])
	if cand == "" || len(cand) > maxCaptionLen {
		return ""
	}
	if isHeadingLine(cand) || isListLine(cand) || strings.HasPrefix(cand, "<!--") {
		return ""
	}
	if _, _, _, isFence := markdown.FenceLine(lines[idx]); isFence {
		return ""
	}
	// Require a blank line (or start of section) above the caption so we don't
	// grab the last line of a multi-line prose paragraph.
	if idx > 0 && strings.TrimSpace(lines[idx-1]) != "" {
		return ""
	}
	return cand
}

func parseConsequences(body string) (details []detailsBlock, notes []string) {
	cleaned := strings.TrimSpace(htmlComment.ReplaceAllString(body, ""))
	if cleaned == "" {
		return nil, nil
	}

	type rawBullet struct {
		text     string
		category string
	}

	var (
		bullets         []rawBullet
		currentCategory string
		inFence         bool
		fenceChar       byte
		fenceLen        int
	)

	appendLine := func(line string) {
		if len(bullets) == 0 {
			return
		}
		last := &bullets[len(bullets)-1]
		last.text = strings.TrimSpace(last.text + " " + line)
	}

	for raw := range strings.SplitSeq(cleaned, "\n") {
		trimmed := strings.TrimSpace(raw)
		if inFence {
			if isClosingFence(raw, fenceChar, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, length, _, ok := markdown.FenceLine(raw); ok {
			inFence = true
			fenceChar, fenceLen = ch, length
			continue
		}
		if trimmed == "" {
			continue
		}
		if cat, ok := parseStandaloneCategory(trimmed); ok {
			currentCategory = cat
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if indent <= 1 && isBulletMarker(trimmed) {
			text := strings.TrimSpace(trimmed[2:])
			if text != "" {
				bullets = append(bullets, rawBullet{text: text, category: currentCategory})
			}
			continue
		}
		if indent >= 2 && isBulletMarker(trimmed) {
			appendLine(strings.TrimSpace(trimmed[2:]))
			continue
		}
		appendLine(trimmed)
	}

	for _, b := range bullets {
		norm := strings.Join(strings.Fields(b.text), " ")
		if strings.EqualFold(norm, "None.") || strings.EqualFold(norm, "None") {
			continue
		}
		cat := b.category
		if inlineCat, ok := detectBulletCategory(norm); ok {
			cat = inlineCat
		}
		if cat == "harder" || cat == "revisit" || cat == "risk" {
			notes = append(notes, norm)
			continue
		}
		summary, detail, collapsible := splitBulletSummary(norm)
		if collapsible {
			details = append(details, detailsBlock{
				summary: summary,
				bullets: []string{detail},
			})
		} else {
			details = append(details, detailsBlock{
				bullets: []string{detail},
			})
		}
	}
	return details, notes
}

func parseStandaloneCategory(trimmed string) (string, bool) {
	if after, ok := strings.CutPrefix(trimmed, "**"); ok {
		rest := after
		before, afterRaw, ok := strings.Cut(rest, "**")
		if !ok {
			return "", false
		}
		after := strings.TrimSpace(afterRaw)
		if after != "" && after != ":" {
			return "", false
		}
		label := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(before, ":")))
		return classifyCategoryLabel(label)
	}
	if before, ok := strings.CutSuffix(trimmed, ":"); ok {
		label := strings.ToLower(strings.TrimSpace(before))
		switch label {
		case "harder", "what got harder",
			"revisit", "what we would revisit",
			"risk", "risks",
			"easier", "what got easier":
			return classifyCategoryLabel(label)
		}
	}
	return "", false
}

func detectBulletCategory(bullet string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(strings.TrimLeft(bullet, "*")))
	for _, prefix := range []string{
		"what got harder:",
		"harder:",
		"what we would revisit:",
		"revisit:",
		"risk:",
		"risks:",
		"what got easier:",
		"easier:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return classifyCategoryLabel(strings.TrimSuffix(prefix, ":"))
		}
	}
	return "", false
}

func classifyCategoryLabel(label string) (string, bool) {
	switch {
	case strings.Contains(label, "harder"):
		return "harder", true
	case strings.Contains(label, "revisit"):
		return "revisit", true
	case strings.Contains(label, "risk"):
		return "risk", true
	case strings.Contains(label, "easier"):
		return "easier", true
	default:
		return "", false
	}
}

func isBulletMarker(trimmed string) bool {
	return strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ")
}

func splitBulletSummary(bullet string) (summary, detail string, collapsible bool) {
	if strings.HasPrefix(bullet, "**") {
		if end := strings.Index(bullet[2:], "**"); end >= 0 {
			lead := strings.TrimSpace(bullet[2 : 2+end])
			rest := strings.TrimSpace(strings.TrimPrefix(bullet[4+end:], ":"))
			cleanLead := strings.TrimRight(lead, ".:")
			lowerLead := strings.ToLower(cleanLead)
			if lowerLead == "what got easier" || lowerLead == "easier" {
				if rest != "" {
					bullet = rest
				}
			} else if cleanLead != "" {
				if rest != "" {
					return cleanLead, rest, true
				}
				return "", bullet, false
			}
		}
	} else {
		lower := strings.ToLower(bullet)
		for _, prefix := range []string{"what got easier:", "easier:"} {
			if strings.HasPrefix(lower, prefix) {
				if rest := strings.TrimSpace(bullet[len(prefix):]); rest != "" {
					bullet = rest
				}
				break
			}
		}
	}

	sents := splitSentences(bullet)
	if len(sents) >= 2 {
		first := strings.TrimSuffix(sents[0], ".")
		if len(first) <= maxSummaryLen {
			return first, strings.Join(sents[1:], " "), true
		}
	}
	return "", bullet, false
}

func parseSummaryPhases(phasesBody string) []detailsBlock {
	if strings.TrimSpace(phasesBody) == "" {
		return nil
	}
	lines := strings.Split(phasesBody, "\n")

	var (
		blocks      []detailsBlock
		curHeading  string
		inDone      bool
		doneLines   []string
		checkedTask []string
	)

	flush := func() {
		if curHeading == "" {
			return
		}
		var bullets []string
		if len(doneLines) > 0 {
			bullets = append(bullets, strings.Join(doneLines, " "))
		} else {
			bullets = append(bullets, checkedTask...)
		}
		if len(bullets) > 0 {
			blocks = append(blocks, detailsBlock{
				summary: curHeading,
				bullets: bullets,
			})
		}
		curHeading = ""
		inDone = false
		doneLines = nil
		checkedTask = nil
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if level, text, ok := markdown.ParseHeading(raw); ok {
			switch level {
			case 3:
				flush()
				curHeading = text
			case 4:
				inDone = strings.EqualFold(text, "Done")
			default:
				inDone = false
			}
			continue
		}
		if curHeading == "" || trimmed == "" {
			continue
		}
		if inDone {
			doneLines = append(doneLines, trimmed)
			continue
		}
		if strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] ") {
			checkedTask = append(checkedTask, strings.TrimSpace(trimmed[6:]))
		}
	}
	flush()
	return blocks
}

func buildPRChanges(diagrams []mermaidDiagram, details []detailsBlock) string {
	var parts []string
	for _, d := range diagrams {
		var b strings.Builder
		if d.caption != "" {
			b.WriteString(d.caption)
			b.WriteByte('\n')
		}
		b.WriteString("```mermaid\n")
		b.WriteString(d.body)
		b.WriteString("\n```")
		parts = append(parts, b.String())
	}
	var plainBullets []string
	flushPlain := func() {
		if len(plainBullets) > 0 {
			parts = append(parts, strings.Join(plainBullets, "\n"))
			plainBullets = nil
		}
	}
	for _, d := range details {
		if d.summary == "" {
			for _, bullet := range d.bullets {
				plainBullets = append(plainBullets, "- "+bullet)
			}
			continue
		}
		flushPlain()
		parts = append(parts, formatDetailsBlock(d))
	}
	flushPlain()
	return strings.Join(parts, "\n\n")
}

func formatDetailsBlock(d detailsBlock) string {
	var b strings.Builder
	b.WriteString("<details>\n<summary>")
	b.WriteString(backticksToHTMLCode(d.summary))
	b.WriteString("</summary>\n\n")
	for _, bullet := range d.bullets {
		b.WriteString("- ")
		b.WriteString(bullet)
		b.WriteByte('\n')
	}
	b.WriteString("\n</details>")
	return b.String()
}

func backticksToHTMLCode(s string) string {
	return inlineCodePattern.ReplaceAllString(s, "<code>$1</code>")
}

func buildPRFooter(links PRBodyLinks) string {
	var parts []string
	if url := strings.TrimSpace(links.Proposal); url != "" {
		parts = append(parts, fmt.Sprintf("[Proposal](%s)", url))
	}
	if url := strings.TrimSpace(links.Design); url != "" {
		parts = append(parts, fmt.Sprintf("[Design](%s)", url))
	}
	if url := strings.TrimSpace(links.ADR); url != "" {
		parts = append(parts, fmt.Sprintf("[ADR](%s)", url))
	}
	if len(parts) == 0 {
		return ""
	}
	return "---\n\n" + strings.Join(parts, " · ")
}
