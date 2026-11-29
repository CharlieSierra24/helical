package main

import (
	"html"
	"regexp"
	"strings"
)

var (
	reATX    = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	reFence  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	reList   = regexp.MustCompile(`^([ \t]*)([-*+]|\d{1,9}[.)])[ \t]+(.*)$`)
	reQuote  = regexp.MustCompile(`^ {0,3}>[ \t]?(.*)$`)
	reSetext = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	reTblSep = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
)

func isHR(l string) bool {
	t := strings.TrimSpace(l)
	if len(t) < 3 || (t[0] != '-' && t[0] != '*' && t[0] != '_') || len(l)-len(strings.TrimLeft(l, " ")) > 3 {
		return false
	}
	n := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case t[0]:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

func isTableStart(lines []string, i int) bool {
	return i+1 < len(lines) && strings.Contains(lines[i], "|") && reTblSep.MatchString(lines[i+1]) && strings.Contains(lines[i+1], "-")
}

func startsBlock(lines []string, i int) bool {
	l := lines[i]
	return reATX.MatchString(l) || reFence.MatchString(l) || isHR(l) || reQuote.MatchString(l) || reList.MatchString(l) || isTableStart(lines, i)
}

func splitRow(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimPrefix(l, "|")
	l = strings.TrimSuffix(l, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(l); i++ {
		if l[i] == '\\' && i+1 < len(l) && l[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if l[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(l[i])
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

func indentWidth(s string) int {
	w := 0
	for _, c := range s {
		if c == '\t' {
			w += 4
		} else {
			w++
		}
	}
	return w
}

func parseMarkdown(src string, d *docBuilder) {
	src = strings.TrimPrefix(src, "\ufeff")
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines) && !d.bud.truncated; {
		ln := lines[i]
		if strings.TrimSpace(ln) == "" {
			i++
			continue
		}
		if m := reFence.FindStringSubmatch(ln); m != nil {
			fence := m[1]
			var code []string
			i++
			for i < len(lines) && !(strings.HasPrefix(strings.TrimSpace(lines[i]), fence[:3]) && strings.Trim(strings.TrimSpace(lines[i]), string(fence[0])) == "") {
				code = append(code, lines[i])
				i++
			}
			i++ // closing fence
			d.emit(block{K: "code", Text: strings.Join(code, "\n")})
			continue
		}
		if m := reATX.FindStringSubmatch(ln); m != nil {
			d.emit(para("h", len(m[1]), parseInline(m[2])))
			i++
			continue
		}
		if isHR(ln) {
			d.emit(block{K: "hr"})
			i++
			continue
		}
		if reQuote.MatchString(ln) {
			var group []string
			flush := func() {
				if len(group) > 0 {
					d.emit(para("quote", 0, parseInline(strings.Join(group, " "))))
					group = nil
				}
			}
			for i < len(lines) {
				m := reQuote.FindStringSubmatch(lines[i])
				if m == nil {
					break
				}
				if strings.TrimSpace(m[1]) == "" {
					flush()
				} else {
					group = append(group, strings.TrimSpace(m[1]))
				}
				i++
			}
			flush()
			continue
		}
		if isTableStart(lines, i) {
			hdr := splitRow(ln)
			i += 2
			d.startTable()
			emitRow := func(cells []string, bold bool) {
				for _, c := range cells {
					rs := parseInline(c)
					if bold {
						for k := range rs {
							rs[k].B = true
						}
					}
					d.emit(para("p", 0, rs))
					d.endCell()
				}
				d.endRow()
			}
			emitRow(hdr, true)
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && strings.Contains(lines[i], "|") && !d.bud.truncated {
				emitRow(splitRow(lines[i]), false)
				i++
			}
			d.endTable()
			continue
		}
		if m := reList.FindStringSubmatch(ln); m != nil {
			var stack []int
			var text string
			var ord bool
			depth := 0
			have := false
			emit := func() {
				if have {
					if strings.HasPrefix(text, "[ ] ") {
						text = "☐ " + text[4:]
					} else if strings.HasPrefix(text, "[x] ") || strings.HasPrefix(text, "[X] ") {
						text = "☑ " + text[4:]
					}
					d.emit(block{K: "li", L: depth, Ord: ord, Runs: parseInline(text)})
				}
				have = false
			}
			for i < len(lines) && !d.bud.truncated {
				cur := lines[i]
				if strings.TrimSpace(cur) == "" {
					j := i
					for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
						j++
					}
					if j < len(lines) && reList.MatchString(lines[j]) {
						i = j
						continue
					}
					break
				}
				if mm := reList.FindStringSubmatch(cur); mm != nil && !isHR(cur) {
					emit()
					w := indentWidth(mm[1])
					for len(stack) > 0 && stack[len(stack)-1] > w {
						stack = stack[:len(stack)-1]
					}
					if len(stack) == 0 || stack[len(stack)-1] < w {
						stack = append(stack, w)
					}
					depth = len(stack) - 1
					if depth > 6 {
						depth = 6
					}
					ord = mm[2][0] >= '0' && mm[2][0] <= '9'
					text, have = mm[3], true
					i++
					continue
				}
				if !have || (indentWidth(cur) < 2 && startsBlock(lines, i)) {
					break
				}
				if indentWidth(cur) < 2 && !have {
					break
				}
				text += " " + strings.TrimSpace(cur)
				i++
			}
			emit()
			continue
		}
		// paragraph (or setext heading)
		start := i
		var buf []string
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" && (i == start || !startsBlock(lines, i)) {
			if i > start && reSetext.MatchString(lines[i]) {
				break
			}
			buf = append(buf, lines[i])
			i++
		}
		if i < len(lines) && reSetext.MatchString(lines[i]) && len(buf) > 0 {
			lvl := 2
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "=") {
				lvl = 1
			}
			d.emit(para("h", lvl, parseInline(strings.TrimSpace(strings.Join(buf, " ")))))
			i++
			continue
		}
		var sb strings.Builder
		for k, l := range buf {
			if k > 0 {
				if strings.HasSuffix(buf[k-1], "  ") || strings.HasSuffix(buf[k-1], "\\") {
					sb.WriteString("\n")
				} else {
					sb.WriteString(" ")
				}
			}
			sb.WriteString(strings.TrimSpace(strings.TrimSuffix(l, "\\")))
		}
		if i == start { // safety: always make progress
			i++
		}
		d.emit(para("p", 0, parseInline(sb.String())))
	}
}

func isPunct(c byte) bool { return strings.IndexByte("\\`*_{}[]()#+-.!|>~<&\"'", c) >= 0 }

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// parseLink parses [text](url) starting at s[i] == '['.
func parseLink(s string, i int) (text, url string, end int, ok bool) {
	depth := 0
	j := i
	for ; j < len(s); j++ {
		if s[j] == '\\' {
			j++
			continue
		}
		if s[j] == '[' {
			depth++
		} else if s[j] == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
	}
	if j >= len(s) || j+1 >= len(s) || s[j+1] != '(' {
		return
	}
	text = s[i+1 : j]
	k, paren := j+2, 1
	for ; k < len(s); k++ {
		if s[k] == '(' {
			paren++
		} else if s[k] == ')' {
			paren--
			if paren == 0 {
				break
			}
		}
	}
	if k >= len(s) {
		return
	}
	url = strings.TrimSpace(s[j+2 : k])
	if sp := strings.IndexAny(url, " \t"); sp >= 0 {
		url = url[:sp]
	}
	return text, strings.Trim(url, "<>"), k + 1, true
}

func parseInline(s string) []run {
	var rb runBuf
	f := fmtS{}
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && isPunct(s[i+1]):
			rb.sb.WriteByte(s[i+1])
			i += 2
		case c == '`':
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			ticks := s[i:j]
			if k := strings.Index(s[j:], ticks); k >= 0 {
				cf := f
				cf.c = true
				rb.set(cf)
				rb.add(strings.Trim(s[j:j+k], " "))
				rb.set(f)
				i = j + k + len(ticks)
			} else {
				rb.add(ticks)
				i = j
			}
		case c == '!' && i+1 < len(s) && s[i+1] == '[':
			if text, _, end, ok := parseLink(s, i+1); ok {
				inf := f
				inf.i = true
				rb.set(inf)
				rb.add("[image: " + text + "]")
				rb.set(f)
				i = end
			} else {
				rb.sb.WriteByte(c)
				i++
			}
		case c == '[':
			if text, url, end, ok := parseLink(s, i); ok {
				href := safeHref(url)
				rb.flush()
				for _, r := range parseInline(text) {
					r.B, r.I, r.S = r.B || f.b, r.I || f.i, r.S || f.s
					r.Href = href
					rb.addRun(r)
				}
				i = end
			} else {
				rb.sb.WriteByte(c)
				i++
			}
		case c == '<':
			if e := strings.IndexByte(s[i:], '>'); e > 0 {
				inner := s[i+1 : i+e]
				if href := safeHref(inner); href != "" && !strings.ContainsAny(inner, " \t") {
					lf := f
					lf.u = true
					lf.href = href
					rb.set(lf)
					rb.add(inner)
					rb.set(f)
					i += e + 1
					break
				}
			}
			rb.sb.WriteByte(c)
			i++
		case c == '*' || c == '_' || c == '~':
			j := i
			for j < len(s) && s[j] == c {
				j++
			}
			n := j - i
			if c == '~' && n != 2 {
				rb.add(s[i:j])
				i = j
				break
			}
			if n > 3 {
				n = 3
			}
			delim := s[i:j]
			var tb, ti, ts bool
			switch {
			case c == '~':
				ts = true
			case n == 1:
				ti = true
			case n == 2:
				tb = true
			default:
				tb, ti = true, true
			}
			on := (!tb || f.b) && (!ti || f.i) && (!ts || f.s)
			prevSpace := i == 0 || s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\n'
			nextSpace := j >= len(s) || s[j] == ' ' || s[j] == '\t' || s[j] == '\n'
			ok := false
			if on {
				ok = !prevSpace && (c != '_' || j >= len(s) || !isAlnum(s[j]))
			} else {
				ok = !nextSpace && (c != '_' || i == 0 || !isAlnum(s[i-1])) && strings.Contains(s[j:], delim[:n])
			}
			if !ok {
				rb.add(s[i:j])
				i = j
				break
			}
			if tb {
				f.b = !f.b
			}
			if ti {
				f.i = !f.i
			}
			if ts {
				f.s = !f.s
			}
			rb.set(f)
			i = j
		default:
			rb.sb.WriteByte(c)
			i++
		}
	}
	runs := rb.take()
	for k := range runs {
		if !runs[k].C {
			runs[k].T = html.UnescapeString(runs[k].T)
		}
	}
	return runs
}
