package math

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// InlineNode represents a \(...\) math expression.
type InlineNode struct {
	ast.BaseInline
	TeX      string
	Line     int
	Source   string
	Unclosed bool
}

// BlockNode represents a \[...\] display-math expression.
type BlockNode struct {
	ast.BaseBlock
	TeX      string
	Line     int
	Source   string
	Unclosed bool
	closed   bool
}

// Diagnostic describes a recoverable KaTeX parse error included in the PDF.
type Diagnostic struct {
	Line    int    `json:"line"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

var (
	KindInline = ast.NewNodeKind("CMDRMathInline")
	KindBlock  = ast.NewNodeKind("CMDRMathBlock")
)

func (n *InlineNode) Kind() ast.NodeKind { return KindInline }
func (n *InlineNode) Text([]byte) []byte { return []byte(n.TeX) }
func (n *InlineNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"TeX": n.TeX}, nil)
}

func (n *BlockNode) Kind() ast.NodeKind { return KindBlock }
func (n *BlockNode) Text([]byte) []byte { return []byte(n.TeX) }
func (n *BlockNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"TeX": n.TeX}, nil)
}

type mathExtension struct{}

// Extension returns the shared Goldmark math extension used by Quick and Book.
func Extension() goldmark.Extender { return mathExtension{} }

func (mathExtension) Extend(markdown goldmark.Markdown) {
	markdown.Parser().AddOptions(
		parser.WithInlineParsers(util.Prioritized(&inlineParser{}, 150)),
		parser.WithBlockParsers(util.Prioritized(&blockParser{}, 650)),
	)
	markdown.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(&nodeRenderer{}, 500)))
}

type inlineParser struct{}

func (*inlineParser) Trigger() []byte { return []byte{'\\'} }

func (*inlineParser) Parse(_ ast.Node, reader text.Reader, _ parser.Context) ast.Node {
	line, startSegment := reader.PeekLine()
	if len(line) < 2 || line[0] != '\\' || line[1] != '(' {
		return nil
	}

	startLine, startPosition := reader.Position()
	startOffset := startSegment.Start
	reader.Advance(2)
	var tex strings.Builder
	firstLine := true
	for {
		current, segment := reader.PeekLine()
		if current == nil {
			reader.SetPosition(startLine, startPosition)
			return nil
		}
		for i := 0; i+1 < len(current); i++ {
			if current[i] == '\\' && current[i+1] == ')' && !escapedAt(current, i) {
				tex.Write(current[:i])
				reader.Advance(i + 2)
				return &InlineNode{TeX: strings.TrimSpace(tex.String()), Line: lineAt(reader.Source(), startOffset)}
			}
		}
		if !firstLine {
			tex.WriteByte('\n')
		}
		tex.Write(current)
		firstLine = false
		if segment.Stop >= len(reader.Source()) {
			reader.AdvanceToEOL()
			return &InlineNode{TeX: strings.TrimSpace(tex.String()), Line: lineAt(reader.Source(), startOffset), Unclosed: true}
		}
		reader.AdvanceLine()
	}
}

type blockParser struct{}

func (*blockParser) Trigger() []byte { return []byte{'\\'} }

func (*blockParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent+2 > len(line) || line[indent] != '\\' || line[indent+1] != '[' {
		return nil, parser.NoChildren
	}

	startOffset := segment.Start + indent
	content := line[indent+2:]
	end := findDelimiter(content, `\]`)
	node := &BlockNode{Line: lineAt(reader.Source(), startOffset)}
	if end >= 0 {
		node.TeX = strings.TrimSpace(string(content[:end]))
		if strings.TrimSpace(string(content[end+2:])) != "" {
			return nil, parser.NoChildren
		}
		node.closed = true
	} else {
		node.TeX = strings.TrimSpace(string(content))
	}
	node.SetPos(startOffset)
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}

func (*blockParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	mathNode := node.(*BlockNode)
	if mathNode.closed {
		return parser.Close
	}
	line, segment := reader.PeekLine()
	if line == nil {
		mathNode.Unclosed = true
		return parser.Close
	}
	content := line
	if len(content) >= 2 && content[0] == '\\' && content[1] == '[' {
		content = content[2:]
	}
	if end := findDelimiter(content, `\]`); end >= 0 {
		appendBlockText(mathNode, content[:end])
		mathNode.closed = true
		reader.AdvanceToEOL()
		return parser.Continue | parser.NoChildren
	}
	appendBlockText(mathNode, trimLineEnding(content))
	if segment.Stop >= len(reader.Source()) {
		mathNode.Unclosed = true
		return parser.Close
	}
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (*blockParser) Close(node ast.Node, _ text.Reader, _ parser.Context) {
	mathNode := node.(*BlockNode)
	if !mathNode.closed {
		mathNode.Unclosed = true
	}
}
func (*blockParser) CanInterruptParagraph() bool { return true }
func (*blockParser) CanAcceptIndentedLine() bool { return false }

func appendBlockText(node *BlockNode, content []byte) {
	if node.TeX != "" {
		node.TeX += "\n"
	}
	node.TeX += strings.TrimSpace(string(content))
}

func trimLineEnding(line []byte) []byte { return bytes.TrimRight(line, "\r\n") }

func findDelimiter(source []byte, delimiter string) int {
	delim := []byte(delimiter)
	for i := 0; i+len(delim) <= len(source); i++ {
		if bytes.Equal(source[i:i+len(delim)], delim) && !escapedAt(source, i) {
			return i
		}
	}
	return -1
}

func escapedAt(source []byte, offset int) bool {
	count := 0
	for i := offset - 1; i >= 0 && source[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

func lineAt(source []byte, offset int) int {
	if offset < 0 {
		return 1
	}
	return bytes.Count(source[:min(offset, len(source))], []byte{'\n'}) + 1
}

type nodeRenderer struct{}

func (*nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindInline, renderInline)
	reg.Register(KindBlock, renderBlock)
}

func renderInline(writer util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	mathNode := node.(*InlineNode)
	_, err := fmt.Fprintf(writer, `<span class="cmdr-math-inline" data-cmdr-math="inline" data-line="%d" data-source="%s" data-tex="%s"`, mathNode.Line, stdhtml.EscapeString(mathNode.Source), stdhtml.EscapeString(mathNode.TeX))
	if err != nil {
		return ast.WalkStop, err
	}
	if mathNode.Unclosed {
		if _, err := fmt.Fprint(writer, ` data-unclosed="true"`); err != nil {
			return ast.WalkStop, err
		}
	}
	_, err = fmt.Fprintf(writer, `>%s</span>`, stdhtml.EscapeString(mathNode.TeX))
	return ast.WalkSkipChildren, err
}

func renderBlock(writer util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	mathNode := node.(*BlockNode)
	_, err := fmt.Fprintf(writer, `<div class="cmdr-math-block" data-cmdr-math="block" data-line="%d" data-source="%s" data-tex="%s"`, mathNode.Line, stdhtml.EscapeString(mathNode.Source), stdhtml.EscapeString(mathNode.TeX))
	if err != nil {
		return ast.WalkStop, err
	}
	if mathNode.Unclosed {
		if _, err := fmt.Fprint(writer, ` data-unclosed="true"`); err != nil {
			return ast.WalkStop, err
		}
	}
	_, err = fmt.Fprintf(writer, `>%s</div>`+"\n", stdhtml.EscapeString(mathNode.TeX))
	return ast.WalkSkipChildren, err
}
