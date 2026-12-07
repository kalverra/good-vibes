package orchestrate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/diffpacket"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// diffIndexPromptLimit caps the index lines a reviewer prompt carries. Source
// files come first, so the cap cuts generated lines before source ones.
const diffIndexPromptLimit = 250

// writeDiffPacket parses one diff, classifies its files, and writes the packet
// under the run folder at diffs/<stem>/. It also writes the REVIEW.md files that
// apply to the changed paths as rules.md and returns the .Rules block. A git
// attribute read that fails costs one warning, not the review: the other
// classification rules still apply.
func (l *lane) writeDiffPacket(diff, stem string) (diffpacket.Packet, diffpacket.Layout, string, error) {
	packet := diffpacket.Parse(diff)
	attributes, err := l.worktree.Attributes(packet.Paths(), gitx.GeneratedAttributes)
	if err != nil {
		l.r.report("warning: read git attributes for the diff packet: %v", err)
		attributes = nil
	}
	packet.Classify(diffpacket.Classifier{
		Attributes: attributes,
		Project:    l.r.opts.Config.Implement.ReviewGenerated,
		ReadFile: func(rel string) ([]byte, error) {
			file, err := os.Open(filepath.Join(l.worktree.Dir, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			defer func() { _ = file.Close() }()
			// The header rule reads only the first kilobyte, so a huge binary or
			// vendored blob never has to fit in memory.
			buf := make([]byte, diffpacket.HeaderLimit)
			n, err := io.ReadFull(file, buf)
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return buf[:n], nil
		},
	})
	dir := l.runFile(filepath.Join("diffs", stem))
	layout, err := packet.Write(dir)
	if err != nil {
		return diffpacket.Packet{}, diffpacket.Layout{}, "", fmt.Errorf("write diff packet: %w", err)
	}
	rules, err := l.reviewRules(packet.Paths(), layout.Dir)
	if err != nil {
		return diffpacket.Packet{}, diffpacket.Layout{}, "", err
	}
	return packet, layout, rules, nil
}

// diffView is what a reviewer prompt carries about the diff packet: a short
// index and the paths to the patches. It never carries patch text.
type diffView struct {
	Index     string // index lines shown in the prompt
	More      int    // files left out of Index
	Files     int
	Generated int    // files marked generated
	Dir       string // packet directory
	// SourcePath is the joined source patches. GeneratedPath is empty when no
	// file was marked generated.
	SourcePath    string
	GeneratedPath string
	IndexPath     string
	// PromptPath is the saved copy of this prompt.
	PromptPath string
}

// diffViewFor builds the prompt view from a written packet.
func diffViewFor(packet diffpacket.Packet, layout diffpacket.Layout) diffView {
	view := diffView{
		Files:         len(packet.Files),
		Dir:           layout.Dir,
		SourcePath:    layout.Source,
		GeneratedPath: layout.Generated,
		IndexPath:     layout.Index,
	}
	for _, file := range packet.Files {
		if file.Generated != "" {
			view.Generated++
		}
	}
	lines := packet.Index()
	if len(lines) > diffIndexPromptLimit {
		view.More = len(lines) - diffIndexPromptLimit
		lines = lines[:diffIndexPromptLimit]
	}
	view.Index = strings.Join(lines, "\n")
	return view
}
