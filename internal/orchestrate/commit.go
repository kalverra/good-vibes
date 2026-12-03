package orchestrate

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/provenance"
)

// Commit groupings for replay.
const (
	PerTask   = "task"
	PerPhase  = "phase"
	PerSquash = "squash"
)

const (
	maxSubjectRunes  = 72
	maxTaskTextRunes = 60
	bodyWrapWidth    = 72
)

// CommitPlans turns a run's checkpoints into the commits a replay should write.
// The grouping is task (one per checkpoint), phase (one per phase, using the
// last tree), or squash (one commit with the final tree). A nil changed skips
// path classification and leaves every commit to its note.
func CommitPlans(run *Run, per string, changed ChangedPaths) ([]gitx.CommitPlan, error) {
	if run == nil {
		return nil, errors.New("build commit plans: nil run")
	}
	if len(run.Checkpoints) == 0 {
		return nil, fmt.Errorf("run %s has no checkpoints", run.ID)
	}
	pathTypes := classifyCheckpoints(run, changed)
	switch per {
	case PerTask:
		return taskPlans(run, pathTypes), nil
	case PerPhase:
		return phasePlans(run, pathTypes)
	case PerSquash:
		return squashPlans(run, pathTypes), nil
	default:
		return nil, fmt.Errorf(
			"unknown commit grouping %q: use %s, %s, or %s",
			per,
			PerTask,
			PerPhase,
			PerSquash,
		)
	}
}

// classifyCheckpoints returns the path type for each checkpoint, diffing each
// tree against the one before it and starting from the run's base. A missing
// tree or a diff error leaves that checkpoint without a path type, so a replay
// never fails over classification.
func classifyCheckpoints(run *Run, changed ChangedPaths) []CommitType {
	types := make([]CommitType, len(run.Checkpoints))
	if changed == nil {
		return types
	}
	from := run.Base
	for i, checkpoint := range run.Checkpoints {
		if checkpoint.Tree == "" {
			continue
		}
		paths, err := changed(from, checkpoint.Tree)
		if err == nil {
			types[i] = ClassifyPaths(paths)
		}
		from = checkpoint.Tree
	}
	return types
}

// taskPlans writes one commit per approved task. The final gate and auto-close
// checkpoints each get their own commit without a Phase trailer.
func taskPlans(run *Run, pathTypes []CommitType) []gitx.CommitPlan {
	plans := make([]gitx.CommitPlan, 0, len(run.Checkpoints))
	for i, checkpoint := range run.Checkpoints {
		var message string
		switch {
		case checkpoint.Close:
			message = closeCommitMessage(run, checkpoint, pathTypes[i])
		case checkpoint.Final:
			message = finalCommitMessage(run, checkpoint, pathTypes[i])
		default:
			message = taskCommitMessage(run, checkpoint, pathTypes[i])
		}
		plans = append(plans, gitx.CommitPlan{
			Tree:    checkpoint.Tree,
			Date:    checkpoint.At,
			Message: message,
		})
	}
	return plans
}

func taskCommitMessage(run *Run, checkpoint Checkpoint, pathType CommitType) string {
	subject, overflow := resolveSubject(checkpoint)
	subject = applyTypeChoice(subject, pathType)
	body := strings.TrimSpace(checkpoint.CommitBody)
	if body == "" {
		body = overflow
	}
	return formattedCommit(
		subject,
		body,
		formatTrailers(run, checkpoint.Phase, checkpoint.PhaseName, []Checkpoint{checkpoint}),
	)
}

// finalCommitMessage formats the commit written for a final-gate checkpoint.
func finalCommitMessage(run *Run, checkpoint Checkpoint, pathType CommitType) string {
	subject := normalizeSubject(checkpoint.CommitSubject)
	if subject == "" {
		subject = normalizeSubject("Address final gate findings for " + run.Slug)
	}
	subject = applyTypeChoice(subject, pathType)
	return formattedCommit(subject, checkpoint.CommitBody, formatTrailers(run, 0, "", nil))
}

// closeCommitMessage formats the commit written for an auto-close checkpoint.
func closeCommitMessage(run *Run, checkpoint Checkpoint, pathType CommitType) string {
	subject := normalizeSubject(checkpoint.CommitSubject)
	if subject == "" {
		subject = normalizeSubject("docs: close " + run.Slug + " into ADR")
	}
	subject = applyTypeChoice(subject, pathType)
	return formattedCommit(subject, checkpoint.CommitBody, formatTrailers(run, 0, "", nil))
}

// applyTypeChoice gives a subject the type its diff or its note calls for. The
// note's revert always wins, because a revert names intent that no path can
// show. A path type otherwise wins over the note's type, and the note's type
// stands when the paths do not settle on one.
func applyTypeChoice(subject string, pathType CommitType) string {
	header := ParseHeader(subject)
	kind := chooseCommitType(header.Type, pathType)
	if kind == header.Type {
		return subject
	}
	header.Type = kind
	header.Description = truncateDescription(header.Description, maxSubjectRunes-header.prefixRunes())
	return header.String()
}

// chooseCommitType picks the commit type from the note's type and the type its
// changed paths imply.
func chooseCommitType(noteType, pathType CommitType) CommitType {
	if noteType == CommitRevert {
		return noteType
	}
	if pathType != "" {
		return pathType
	}
	return noteType
}

// effectiveHeaders returns each checkpoint's header with its path type applied,
// so a phase or squash aggregate can read the type a commit will actually carry.
func effectiveHeaders(run *Run, pathTypes []CommitType) []Header {
	headers := make([]Header, len(run.Checkpoints))
	for i, checkpoint := range run.Checkpoints {
		subject, _ := resolveSubject(checkpoint)
		header := ParseHeader(subject)
		if i < len(pathTypes) {
			header.Type = chooseCommitType(header.Type, pathTypes[i])
		}
		headers[i] = header
	}
	return headers
}

// typeSignificance ranks the commit types from most to least significant for an
// aggregate. A higher rank wins when constituents disagree.
var typeSignificance = map[CommitType]int{
	CommitFeat:     10,
	CommitFix:      9,
	CommitPerf:     8,
	CommitRefactor: 7,
	CommitRevert:   6,
	CommitBuild:    5,
	CommitCI:       4,
	CommitTest:     3,
	CommitDocs:     2,
	CommitChore:    1,
}

// aggregateHeader combines the headers of one commit's constituents. It returns
// the most significant type, the scope every constituent shares, and breaking
// when any constituent breaks. One untyped constituent leaves the whole
// aggregate untyped, because it could be the feature the others hide.
func aggregateHeader(headers []Header, breaking bool) Header {
	aggregate := Header{Breaking: breaking}
	if len(headers) == 0 {
		return Header{}
	}
	scope := ""
	scopeShared := true
	for i, header := range headers {
		if header.Type == "" {
			return Header{}
		}
		if aggregate.Type == "" || typeSignificance[header.Type] > typeSignificance[aggregate.Type] {
			aggregate.Type = header.Type
		}
		aggregate.Breaking = aggregate.Breaking || header.Breaking
		if i == 0 {
			scope = header.Scope
			scopeShared = scope != ""
			continue
		}
		if header.Scope != scope || header.Scope == "" {
			scopeShared = false
		}
	}
	if scopeShared {
		aggregate.Scope = scope
	}
	return aggregate
}

// RunHeader returns the header a squash commit for run would carry: the most
// significant type across its checkpoints, the scope they share, and a breaking
// marker when any constituent breaks. It skips the auto-close checkpoint, as the
// squash aggregate does. A run with no typed constituents returns the empty
// header, so callers keep their untyped title.
func RunHeader(run *Run, changed ChangedPaths) Header {
	if run == nil || len(run.Checkpoints) == 0 {
		return Header{}
	}
	aggregate, _ := squashAggregate(run, classifyCheckpoints(run, changed))
	return aggregate
}

// squashAggregate returns the header a squash commit would carry and the
// breaking footers lifted from its constituents. It skips the auto-close
// checkpoint, which is always docs and never raises the result. One untyped
// constituent leaves the aggregate untyped.
func squashAggregate(run *Run, pathTypes []CommitType) (Header, []string) {
	effective := effectiveHeaders(run, pathTypes)
	_, breaking := liftBreakingChanges(run.Checkpoints)
	headers := make([]Header, 0, len(effective))
	for i, checkpoint := range run.Checkpoints {
		if checkpoint.Close {
			continue
		}
		headers = append(headers, effective[i])
	}
	return aggregateHeader(headers, len(breaking) > 0), breaking
}

// markAggregateBreaking adds the breaking marker when the aggregate has no type
// to carry it and any constituent breaks, so an untyped aggregate still records
// the break in its subject.
func markAggregateBreaking(subject string, aggregate Header, breaking []string, checkpoints []Checkpoint) string {
	if aggregate.Type != "" {
		return subject
	}
	if len(breaking) == 0 && !hasBreakingSubject(checkpoints) {
		return subject
	}
	return markBreaking(subject)
}

// applyAggregate gives a synthesized subject the aggregate type, scope, and
// breaking marker while keeping the subject's own description.
func applyAggregate(subject string, aggregate Header) string {
	if aggregate.Type == "" {
		return subject
	}
	header := ParseHeader(subject)
	header.Type = aggregate.Type
	header.Scope = aggregate.Scope
	header.Breaking = header.Breaking || aggregate.Breaking
	header.Description = truncateDescription(header.Description, maxSubjectRunes-header.prefixRunes())
	return header.String()
}

// formattedCommit writes one checkpoint's commit, lifting any breaking-change
// paragraphs out of its body into the footer block above the provenance
// trailers and marking the header when one is present.
func formattedCommit(subject, body, trailers string) string {
	body, breaking := splitBreakingChanges(body)
	if len(breaking) > 0 {
		subject = markBreaking(subject)
	}
	return assembleCommitMessage(subject, wrapBody(body), breaking, trailers)
}

// phasePlans writes one commit per phase, using that phase's last tree.
func phasePlans(run *Run, pathTypes []CommitType) ([]gitx.CommitPlan, error) {
	effective := effectiveHeaders(run, pathTypes)
	var plans []gitx.CommitPlan
	phase := 0
	var checkpoints []Checkpoint
	var headers []Header
	var tree string
	var name string
	var date string
	flush := func() {
		if phase == 0 {
			return
		}
		cleaned, breaking := liftBreakingChanges(checkpoints)
		subject := normalizeSubject(cleanPhaseName(phase, name))
		if subject == "" {
			subject = normalizeSubject(fmt.Sprintf("Phase %d of %s", phase, run.Slug))
		}
		aggregate := aggregateHeader(headers, len(breaking) > 0)
		subject = applyAggregate(subject, aggregate)
		subject = markAggregateBreaking(subject, aggregate, breaking, checkpoints)
		bullets := phaseBullets(cleaned)
		plans = append(plans, gitx.CommitPlan{
			Tree: tree,
			Date: date,
			Message: assembleCommitMessage(
				subject,
				wrapBody(strings.Join(bullets, "\n")),
				breaking,
				formatTrailers(run, phase, name, checkpoints),
			),
		})
	}
	for i, checkpoint := range run.Checkpoints {
		if checkpoint.Phase < phase {
			return nil, fmt.Errorf(
				"checkpoint %s is out of order: phase %d after phase %d",
				checkpoint.Name,
				checkpoint.Phase,
				phase,
			)
		}
		if checkpoint.Final || checkpoint.Close {
			// The gate fix and auto-close are not phase tasks, so each gets its
			// own commit instead of folding into the last phase.
			flush()
			message := finalCommitMessage(run, checkpoint, pathTypes[i])
			if checkpoint.Close {
				message = closeCommitMessage(run, checkpoint, pathTypes[i])
			}
			plans = append(plans, gitx.CommitPlan{
				Tree:    checkpoint.Tree,
				Date:    checkpoint.At,
				Message: message,
			})
			phase = 0
			name = ""
			checkpoints = nil
			headers = nil
			tree = ""
			date = ""
			continue
		}
		if checkpoint.Phase != phase {
			flush()
			phase = checkpoint.Phase
			name = checkpoint.PhaseName
			checkpoints = nil
			headers = nil
		}
		checkpoints = append(checkpoints, checkpoint)
		headers = append(headers, effective[i])
		tree = checkpoint.Tree
		date = checkpoint.At
	}
	flush()
	return plans, nil
}

// squashPlans writes one commit for the whole run. Its type comes from every
// checkpoint except the close, which is always docs and never raises the result.
func squashPlans(run *Run, pathTypes []CommitType) []gitx.CommitPlan {
	last := run.Checkpoints[len(run.Checkpoints)-1]
	cleaned, _ := liftBreakingChanges(run.Checkpoints)
	subject := normalizeSubject(run.Title)
	if subject == "" {
		subject = normalizeSubject("Complete " + run.Slug)
	}
	aggregate, breaking := squashAggregate(run, pathTypes)
	subject = applyAggregate(subject, aggregate)
	subject = markAggregateBreaking(subject, aggregate, breaking, run.Checkpoints)

	var sections []string
	var finalBullets []string
	var closeBullets []string
	phase := 0
	var name string
	var phaseCheckpoints []Checkpoint
	flush := func() {
		if phase == 0 {
			return
		}
		cleanedName := cleanPhaseName(phase, name)
		heading := fmt.Sprintf("Phase %d", phase)
		if cleanedName != "" {
			heading = fmt.Sprintf("Phase %d: %s", phase, cleanedName)
		}
		bullets := phaseBullets(phaseCheckpoints)
		sections = append(sections, heading+"\n"+wrapBody(strings.Join(bullets, "\n")))
	}

	for _, checkpoint := range cleaned {
		if checkpoint.Close {
			bullet := "- Close: " + checkpoint.CommitBody
			closeBullets = append(closeBullets, wrapBody(bullet))
			continue
		}
		if checkpoint.Final {
			finalSub := normalizeSubject(checkpoint.CommitSubject)
			if finalSub == "" {
				finalSub = normalizeSubject("Address final gate findings for " + run.Slug)
			}
			bullet := "- Final gate: " + finalSub
			if why := firstSentence(checkpoint.CommitBody); why != "" {
				bullet += ": " + why
			}
			finalBullets = append(finalBullets, wrapBody(bullet))
			continue
		}
		if checkpoint.Phase != phase {
			flush()
			phase = checkpoint.Phase
			name = checkpoint.PhaseName
			phaseCheckpoints = nil
		}
		phaseCheckpoints = append(phaseCheckpoints, checkpoint)
	}
	flush()
	sections = append(sections, finalBullets...)
	sections = append(sections, closeBullets...)

	return []gitx.CommitPlan{{
		Tree: last.Tree,
		Date: last.At,
		Message: assembleCommitMessage(
			subject,
			strings.Join(sections, "\n\n"),
			breaking,
			formatTrailers(run, 0, "", run.Checkpoints),
		),
	}}
}

func resolveSubject(checkpoint Checkpoint) (subject, overflowBody string) {
	if s := normalizeSubject(checkpoint.CommitSubject); s != "" {
		return s, ""
	}
	return fallbackSubject(checkpoint.Message)
}

func phaseBullets(checkpoints []Checkpoint) []string {
	bullets := make([]string, 0, len(checkpoints))
	for _, cp := range checkpoints {
		if lines, ok := bulletLines(cp.CommitBody); ok {
			bullets = append(bullets, lines...)
			continue
		}
		bullets = append(bullets, taskBullet(cp))
	}
	return bullets
}

func bulletLines(body string) ([]string, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, false
	}
	raw := strings.Split(trimmed, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		if !strings.HasPrefix(s, "- ") && !strings.HasPrefix(s, "* ") {
			return nil, false
		}
		lines = append(lines, s)
	}
	if len(lines) == 0 {
		return nil, false
	}
	return lines, true
}

func taskBullet(cp Checkpoint) string {
	sub, _ := resolveSubject(cp)
	if sub == "" {
		sub = "Complete task"
	}
	if why := firstSentence(cp.CommitBody); why != "" {
		return "- " + sub + ": " + why
	}
	return "- " + sub
}

// cleanPhaseName strips repeated "Phase <N>:" prefixes (case-insensitive) and
// surrounding whitespace so phase subjects and trailers never duplicate them.
func cleanPhaseName(phase int, name string) string {
	s := strings.TrimSpace(name)
	if phase <= 0 || s == "" {
		return s
	}
	prefix := fmt.Sprintf("phase %d", phase)
	for {
		lower := strings.ToLower(s)
		if !strings.HasPrefix(lower, prefix) {
			break
		}
		rest := s[len(prefix):]
		trimmed := strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(trimmed, ":") {
			break
		}
		s = strings.TrimSpace(trimmed[1:])
	}
	return s
}

// normalizeSubject turns raw subject text into a single-line subject: no
// backticks, no trailing punctuation, a normalized Conventional Commits header
// when the text carries one, a capitalized description otherwise, and a
// description capped so the whole subject fits in 72 runes.
func normalizeSubject(raw string) string {
	header := normalizedHeader(raw)
	header.Description = truncateDescription(header.Description, maxSubjectRunes-header.prefixRunes())
	return header.String()
}

func normalizedHeader(raw string) Header {
	s := strings.ReplaceAll(raw, "`", "")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimRight(s, ".;:")
	s = strings.TrimSpace(s)
	header := ParseHeader(s)
	if header.Type == "" {
		header.Description = capitalizeFirst(header.Description)
	}
	return header
}

func capitalizeFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// truncateDescription caps the description on a word boundary so the header and
// description together fit budget runes, ending a cut description with "...".
// The header is never cut, so a budget too small for a stub leaves the
// description whole.
func truncateDescription(desc string, budget int) string {
	runes := []rune(desc)
	if len(runes) <= budget {
		return desc
	}
	if budget < 4 {
		return desc
	}
	cut := budget - 3
	if idx := lastSpaceAtOrBefore(runes, cut); idx > 0 {
		cut = idx
	}
	return strings.TrimRight(string(runes[:cut]), " .,:;") + "..."
}

func normalizeSubjectUnbounded(raw string) string {
	return normalizedHeader(raw).String()
}

// markBreaking sets the breaking marker on an already-normalized subject and
// recaps its description, since the marker lengthens the header. An untyped
// subject has nothing to mark, so it comes back unchanged.
func markBreaking(subject string) string {
	header := ParseHeader(subject)
	if header.Type == "" {
		return subject
	}
	header.Breaking = true
	header.Description = truncateDescription(header.Description, maxSubjectRunes-header.prefixRunes())
	return header.String()
}

// breakingTokens are the two spellings the Conventional Commits spec accepts for
// a breaking-change footer.
var breakingTokens = []string{"BREAKING CHANGE:", "BREAKING-CHANGE:"}

// splitBreakingChanges removes every paragraph that starts with a
// breaking-change token from body. It returns the remaining body and one footer
// line per breaking paragraph, in first-seen order and deduplicated. A footer
// joins the paragraph's lines with spaces so wrapping cannot separate the token
// from its text. A token inside a fenced code block stays in the body.
func splitBreakingChanges(body string) (string, []string) {
	normalized := strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if normalized == "" {
		return "", nil
	}

	var kept []string
	var breaking []string
	seen := make(map[string]bool)
	var para []string
	inFence := false
	fenceMarker := ""

	flush := func() {
		if len(para) == 0 {
			return
		}
		text := strings.Join(para, "\n")
		para = nil
		value, ok := breakingValue(text)
		if !ok {
			kept = append(kept, text)
			return
		}
		if seen[value] {
			return
		}
		seen[value] = true
		breaking = append(breaking, "BREAKING CHANGE: "+value)
	}

	for line := range strings.SplitSeq(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if inFence {
			para = append(para, line)
			if strings.HasPrefix(trimmed, fenceMarker) {
				flush()
				inFence = false
				fenceMarker = ""
			}
			continue
		}
		if marker := fencePrefix(line); marker != "" {
			flush()
			inFence = true
			fenceMarker = marker
			para = append(para, line)
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		para = append(para, line)
	}
	flush()

	return strings.Join(kept, "\n\n"), breaking
}

// breakingValue reads the text after a breaking-change token on the paragraph's
// first line. An empty value is prose, not a footer.
func breakingValue(paragraph string) (string, bool) {
	cleaned := strings.Join(strings.Fields(paragraph), " ")
	for _, token := range breakingTokens {
		rest, ok := strings.CutPrefix(cleaned, token)
		if !ok {
			continue
		}
		value := strings.TrimSpace(rest)
		if value == "" {
			return "", false
		}
		return value, true
	}
	return "", false
}

// liftBreakingChanges returns copies of checkpoints whose bodies no longer hold
// breaking-change paragraphs, plus the deduped footer lines across all of them.
func liftBreakingChanges(checkpoints []Checkpoint) ([]Checkpoint, []string) {
	cleaned := make([]Checkpoint, len(checkpoints))
	seen := make(map[string]bool)
	var breaking []string
	for i, checkpoint := range checkpoints {
		body, footers := splitBreakingChanges(checkpoint.CommitBody)
		checkpoint.CommitBody = body
		cleaned[i] = checkpoint
		for _, footer := range footers {
			if seen[footer] {
				continue
			}
			seen[footer] = true
			breaking = append(breaking, footer)
		}
	}
	return cleaned, breaking
}

// hasBreakingSubject reports whether any checkpoint's subject already carries a
// breaking marker.
func hasBreakingSubject(checkpoints []Checkpoint) bool {
	for _, checkpoint := range checkpoints {
		subject, _ := resolveSubject(checkpoint)
		if ParseHeader(subject).Breaking {
			return true
		}
	}
	return false
}

func lastSpaceAtOrBefore(runes []rune, limit int) int {
	if limit >= len(runes) {
		limit = len(runes) - 1
	}
	for i := limit; i > 0; i-- {
		if runes[i] == ' ' {
			return i
		}
	}
	return -1
}

// fallbackSubject derives a normalized subject from a raw checkpoint Message
// when CommitSubject is empty. If the message had additional sentences or was
// truncated, the cleaned full message is returned as overflowBody.
func fallbackSubject(message string) (subject, overflowBody string) {
	cleaned := strings.Join(strings.Fields(message), " ")
	if cleaned == "" {
		return "", ""
	}
	candidate := cleaned
	hasMoreSentences := false
	if before, after, ok := strings.Cut(cleaned, ". "); ok {
		candidate = before
		hasMoreSentences = strings.TrimSpace(after) != ""
	}
	subject = normalizeSubject(candidate)
	unbounded := normalizeSubjectUnbounded(candidate)
	truncated := utf8.RuneCountInString(unbounded) > maxSubjectRunes
	if hasMoreSentences || truncated {
		overflowBody = cleaned
	}
	return subject, overflowBody
}

func firstSentence(text string) string {
	cleaned := strings.Join(strings.Fields(text), " ")
	if cleaned == "" {
		return ""
	}
	if idx := strings.Index(cleaned, ". "); idx >= 0 {
		return strings.TrimSpace(cleaned[:idx+1])
	}
	return cleaned
}

// wrapBody wraps prose paragraphs and markdown list items at bodyWrapWidth (72)
// columns while preserving fenced code blocks, indented code blocks, and long
// tokens.
func wrapBody(body string) string {
	width := bodyWrapWidth
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		return ""
	}

	type block struct {
		fenced bool
		lines  []string
	}
	var blocks []block
	var cur []string
	inFence := false
	fenceMarker := ""

	flushPara := func() {
		if len(cur) > 0 {
			blocks = append(blocks, block{lines: cur})
			cur = nil
		}
	}

	for line := range strings.SplitSeq(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if inFence {
			cur = append(cur, line)
			if strings.HasPrefix(trimmed, fenceMarker) {
				blocks = append(blocks, block{fenced: true, lines: cur})
				cur = nil
				inFence = false
				fenceMarker = ""
			}
			continue
		}
		if marker := fencePrefix(line); marker != "" {
			flushPara()
			inFence = true
			fenceMarker = marker
			cur = append(cur, line)
			continue
		}
		if trimmed == "" {
			flushPara()
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		blocks = append(blocks, block{fenced: inFence, lines: cur})
	}

	formatted := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b.fenced || allIndentedCode(b.lines) {
			formatted = append(formatted, strings.Join(b.lines, "\n"))
			continue
		}
		if isListBlock(b.lines) {
			formatted = append(formatted, wrapListBlock(b.lines, width))
			continue
		}
		formatted = append(formatted, wrapTokens(strings.Join(b.lines, " "), "", "", width))
	}
	return strings.Join(formatted, "\n\n")
}

func fencePrefix(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return ""
	}
	if strings.HasPrefix(trimmed, "```") {
		return "```"
	}
	if strings.HasPrefix(trimmed, "~~~") {
		return "~~~"
	}
	return ""
}

func allIndentedCode(lines []string) bool {
	for _, line := range lines {
		if !strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "\t") {
			return false
		}
	}
	return true
}

func isListBlock(lines []string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			return true
		}
	}
	return false
}

func wrapListBlock(lines []string, width int) string {
	type item struct {
		prefix string
		text   string
	}
	var items []item
	for _, line := range lines {
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			items = append(items, item{
				prefix: line[:2],
				text:   strings.TrimSpace(line[2:]),
			})
			continue
		}
		if len(items) == 0 {
			items = append(items, item{text: strings.TrimSpace(line)})
			continue
		}
		items[len(items)-1].text += " " + strings.TrimSpace(line)
	}

	out := make([]string, 0, len(items))
	for _, it := range items {
		cont := ""
		if it.prefix != "" {
			cont = "  "
		}
		out = append(out, wrapTokens(it.text, it.prefix, cont, width))
	}
	return strings.Join(out, "\n")
}

func wrapTokens(text, firstPrefix, contPrefix string, width int) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return strings.TrimRight(firstPrefix, " ")
	}
	var lines []string
	line := firstPrefix
	lineLen := utf8.RuneCountInString(firstPrefix)
	contLen := utf8.RuneCountInString(contPrefix)
	started := false

	for _, word := range words {
		wlen := utf8.RuneCountInString(word)
		if !started {
			line += word
			lineLen += wlen
			started = true
			continue
		}
		if lineLen+1+wlen <= width {
			line += " " + word
			lineLen += 1 + wlen
			continue
		}
		lines = append(lines, line)
		line = contPrefix + word
		lineLen = contLen + wlen
	}
	lines = append(lines, line)
	return strings.Join(lines, "\n")
}

// formatTrailers builds the change provenance git interpret-trailers reads.
// Phase is omitted when phase <= 0 (squash and final-gate commits), and Tasks
// holds one entry per constituent checkpoint with a task number.
func formatTrailers(run *Run, phase int, phaseName string, checkpoints []Checkpoint) string {
	trailers := provenance.Trailers{
		Changes: []string{run.Slug},
		ADRs:    []string{run.ADRPath},
		Tasks:   taskTrailers(checkpoints),
		Tickets: run.Tickets,
	}
	if phase > 0 {
		cleaned := strings.Join(strings.Fields(cleanPhaseName(phase, phaseName)), " ")
		if cleaned != "" {
			trailers.Phases = []string{fmt.Sprintf("%d (%s)", phase, cleaned)}
		} else {
			trailers.Phases = []string{strconv.Itoa(phase)}
		}
	}
	return provenance.Format(trailers)
}

// taskTrailers lists the task checkpoints among checkpoints. The final gate and
// auto-close write their own checkpoints with no task number, so they add none.
func taskTrailers(checkpoints []Checkpoint) []provenance.Task {
	tasks := make([]provenance.Task, 0, len(checkpoints))
	for _, checkpoint := range checkpoints {
		if checkpoint.Task <= 0 || checkpoint.Final || checkpoint.Close {
			continue
		}
		tasks = append(tasks, provenance.Task{
			Number: checkpoint.Task,
			Text:   taskTrailerText(checkpoint.Message),
		})
	}
	return tasks
}

// taskTrailerText turns task text into a short trailer value: one line, no
// backticks, the first sentence only, capped at maxTaskTextRunes on a word
// boundary so the task survives after the design is deleted.
func taskTrailerText(message string) string {
	cleaned := strings.ReplaceAll(message, "`", "")
	cleaned = firstSentence(cleaned)
	cleaned = strings.TrimRight(cleaned, " .;:")
	runes := []rune(cleaned)
	if len(runes) <= maxTaskTextRunes {
		return cleaned
	}
	cut := maxTaskTextRunes - 3
	if idx := lastSpaceAtOrBefore(runes, cut); idx > 0 {
		cut = idx
	}
	return strings.TrimRight(string(runes[:cut]), " .,:;") + "..."
}

// assembleCommitMessage places the subject, body, and a final block holding the
// breaking-change footers above the provenance trailers. The footer lines share
// the trailer block so a reader sees every fact about the change in one place.
func assembleCommitMessage(subject, body string, breaking []string, trailers string) string {
	var parts []string
	if subject != "" {
		parts = append(parts, subject)
	}
	if body != "" {
		parts = append(parts, body)
	}
	if footer := footerBlock(breaking, trailers); footer != "" {
		parts = append(parts, footer)
	}
	if len(parts) == 0 {
		return "\n"
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// footerBlock joins the breaking-change footers and the provenance trailers into
// one block, dropping empty pieces.
func footerBlock(breaking []string, trailers string) string {
	lines := make([]string, 0, len(breaking)+1)
	for _, footer := range breaking {
		if footer != "" {
			lines = append(lines, footer)
		}
	}
	if trailers != "" {
		lines = append(lines, trailers)
	}
	return strings.Join(lines, "\n")
}
