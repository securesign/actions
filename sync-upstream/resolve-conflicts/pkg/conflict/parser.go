package conflict

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

type Block struct {
	Ours        string
	Theirs      string
	OursLabel   string
	TheirsLabel string
}

func (b Block) ReEmit() string {
	var out strings.Builder
	out.WriteString("<<<<<<< " + b.OursLabel)
	if b.Ours != "" {
		out.WriteString("\n" + b.Ours)
	}
	out.WriteString("\n=======")
	if b.Theirs != "" {
		out.WriteString("\n" + b.Theirs)
	}
	out.WriteString("\n>>>>>>> " + b.TheirsLabel)
	return out.String()
}

type File struct {
	Sections           []Section
	strayClosingMarker bool
}

type Section struct {
	Text     string
	Conflict *Block
	raw      string
	ending   string
}

func Parse(r io.Reader) (*File, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, bufio.MaxScanTokenSize), 1024*1024)
	scanner.Split(scanRawLines)
	var f File
	var current, rawBlock, ours, theirs strings.Builder
	var oursLabel string
	inOurs, inBase, inTheirs := false, false, false

	for scanner.Scan() {
		raw := scanner.Text()
		line := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")

		switch {
		case strings.HasPrefix(line, "<<<<<<< "):
			if inOurs || inTheirs {
				return nil, errors.New("nested conflict markers")
			}
			f.Sections = append(f.Sections, Section{Text: normalizedText(current.String()), raw: current.String()})
			current.Reset()
			rawBlock.Reset()
			rawBlock.WriteString(raw)
			ours.Reset()
			theirs.Reset()
			oursLabel = strings.TrimPrefix(line, "<<<<<<< ")
			inOurs, inBase, inTheirs = true, false, false

		case strings.HasPrefix(line, "||||||| ") && (inOurs || inTheirs):
			if inBase || inTheirs {
				return nil, errors.New("unexpected conflict base marker")
			}
			rawBlock.WriteString(raw)
			inBase = true

		case line == "=======" && (inOurs || inTheirs):
			if inTheirs {
				return nil, errors.New("duplicate conflict separator")
			}
			rawBlock.WriteString(raw)
			inOurs, inBase, inTheirs = false, false, true

		case (inOurs || inTheirs) && strings.HasPrefix(line, ">>>>>>> "):
			if !inTheirs {
				return nil, errors.New("unexpected closing conflict marker")
			}
			rawBlock.WriteString(raw)
			f.Sections = append(f.Sections, Section{
				raw:    rawBlock.String(),
				ending: strings.TrimPrefix(raw, line),
				Conflict: &Block{
					Ours:        normalizedText(ours.String()),
					Theirs:      normalizedText(theirs.String()),
					OursLabel:   oursLabel,
					TheirsLabel: strings.TrimPrefix(line, ">>>>>>> "),
				},
			})
			inTheirs = false

		case inOurs:
			rawBlock.WriteString(raw)
			if !inBase {
				ours.WriteString(raw)
			}

		case inTheirs:
			rawBlock.WriteString(raw)
			theirs.WriteString(raw)

		default:
			if strings.HasPrefix(line, ">>>>>>> ") {
				f.strayClosingMarker = true
			}
			current.WriteString(raw)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if inOurs || inTheirs {
		return nil, errors.New("incomplete conflict markers")
	}
	if current.Len() > 0 {
		f.Sections = append(f.Sections, Section{Text: normalizedText(current.String()), raw: current.String()})
	}
	return &f, nil
}

func scanRawLines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	n, _, err := bufio.ScanLines(data, atEOF)
	if n == 0 || err != nil {
		return n, nil, err
	}
	return n, data[:n], nil
}

func normalizedText(raw string) string {
	return strings.TrimSuffix(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
}

func (f *File) HasConflicts() bool {
	for _, s := range f.Sections {
		if s.Conflict != nil {
			return true
		}
	}
	return false
}

func (f *File) Conflicts() []Block {
	var blocks []Block
	for _, s := range f.Sections {
		if s.Conflict != nil {
			blocks = append(blocks, *s.Conflict)
		}
	}
	return blocks
}

func (f *File) Render(resolver func(Block) string) string {
	var out strings.Builder
	first := true
	for _, s := range f.Sections {
		if s.Conflict != nil {
			resolved := resolver(*s.Conflict)
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(resolved)
			first = false
		} else if s.Text != "" {
			if !first {
				out.WriteByte('\n')
			}
			out.WriteString(s.Text)
			first = false
		}
	}
	out.WriteByte('\n')
	return out.String()
}
