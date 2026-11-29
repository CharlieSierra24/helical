package main

import (
	"regexp"
	"strings"
	"unicode/utf16"
)

var cp1252 = [32]rune{0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178}

func cpRune(b byte) rune {
	if b >= 0x80 && b < 0xA0 {
		return cp1252[b-0x80]
	}
	return rune(b)
}

// Destinations whose content is never document text.
var rtfSkipDest = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "pict": true, "header": true, "footer": true,
	"headerl": true, "headerr": true, "headerf": true, "footerl": true, "footerr": true, "footerf": true, "footnote": true,
	"listtable": true, "listoverridetable": true, "rsidtbl": true, "generator": true, "themedata": true, "datastore": true,
	"colorschememapping": true, "latentstyles": true, "xmlnstbl": true, "operator": true, "revtbl": true, "fldinst": true,
	"bkmkstart": true, "bkmkend": true, "object": true, "objdata": true, "shp": true, "shpinst": true, "nonshppict": true,
	"private": true, "mmathPr": true, "pgptbl": true, "falt": true, "panose": true,
}

var reListMarker = regexp.MustCompile(`^[0-9ivxIVXa-zA-Z]{1,4}[.)]$`)

type rtfState struct {
	b, i, u, s bool
	skip, lt   bool // skip: inside a destination to ignore; lt: inside list-marker text
	uc         int
}

func parseRTF(data []byte, d *docBuilder) {
	var (
		stack       []rtfState
		cur         = rtfState{uc: 1}
		rb          runBuf
		outline     = -1
		isList      bool
		ilvl        int
		listText    strings.Builder
		pendingHigh rune
		skipChars   int
		inRow       bool
	)
	resetPara := func() { outline, isList, ilvl = -1, false, 0 }
	emitText := func(r rune) {
		if cur.skip {
			return
		}
		if skipChars > 0 {
			skipChars--
			return
		}
		if cur.lt {
			listText.WriteRune(r)
			return
		}
		rb.set(fmtS{b: cur.b, i: cur.i, u: cur.u, s: cur.s})
		rb.sb.WriteRune(r)
	}
	finishPara := func() {
		runs := trimRuns(rb.take())
		lt := strings.TrimSpace(listText.String())
		listText.Reset()
		if runsBlank(runs) {
			resetPara()
			return
		}
		if !inRow && len(d.tables) > 0 {
			d.endTable()
		}
		switch {
		case outline >= 0:
			l := outline + 1
			if l > 6 {
				l = 6
			}
			d.emit(para("h", l, runs))
		case isList || lt != "":
			d.emit(block{K: "li", L: ilvl, Ord: reListMarker.MatchString(lt), Runs: runs})
		default:
			d.emit(para("p", 0, runs))
		}
		resetPara()
	}
	resetPara()
	n := len(data)
	for p := 0; p < n && !d.bud.truncated; {
		c := data[p]
		switch c {
		case '{':
			stack = append(stack, cur)
			p++
		case '}':
			if m := len(stack); m > 0 {
				cur = stack[m-1]
				stack = stack[:m-1]
			}
			p++
		case '\r', '\n':
			p++
		case '\\':
			p++
			if p >= n {
				break
			}
			e := data[p]
			switch {
			case e == '\'':
				if p+2 < n {
					hv := func(b byte) int {
						switch {
						case b >= '0' && b <= '9':
							return int(b - '0')
						case b >= 'a' && b <= 'f':
							return int(b-'a') + 10
						case b >= 'A' && b <= 'F':
							return int(b-'A') + 10
						}
						return -1
					}
					a, b := hv(data[p+1]), hv(data[p+2])
					if a >= 0 && b >= 0 {
						emitText(cpRune(byte(a<<4 | b)))
						p += 3
						break
					}
				}
				p++
			case e == '\\' || e == '{' || e == '}':
				emitText(rune(e))
				p++
			case e == '~':
				emitText(0xA0)
				p++
			case e == '_':
				emitText(0x2011)
				p++
			case e == '-':
				p++
			case e == '*':
				cur.skip = true
				p++
			case e == '\n' || e == '\r':
				finishPara()
				p++
			case (e >= 'a' && e <= 'z') || (e >= 'A' && e <= 'Z'):
				q := p
				for q < n && ((data[q] >= 'a' && data[q] <= 'z') || (data[q] >= 'A' && data[q] <= 'Z')) {
					q++
				}
				word := string(data[p:q])
				param, hasParam := 0, false
				if q < n && (data[q] == '-' || (data[q] >= '0' && data[q] <= '9')) {
					neg := false
					if data[q] == '-' {
						neg = true
						q++
					}
					v := 0
					for q < n && data[q] >= '0' && data[q] <= '9' {
						if v < 1<<24 {
							v = v*10 + int(data[q]-'0')
						}
						q++
						hasParam = true
					}
					if neg {
						v = -v
					}
					param = v
				}
				if q < n && data[q] == ' ' {
					q++
				}
				p = q
				flag := !hasParam || param != 0
				switch word {
				case "par", "sect":
					if !cur.skip {
						finishPara()
					}
				case "pard":
					resetPara()
				case "plain":
					cur.b, cur.i, cur.u, cur.s = false, false, false, false
				case "line":
					emitText('\n')
				case "tab":
					emitText('\t')
				case "b":
					cur.b = flag
				case "i":
					cur.i = flag
				case "ul", "uld", "uldb", "ulw":
					cur.u = flag
				case "ulnone":
					cur.u = false
				case "strike", "striked":
					cur.s = flag
				case "uc":
					cur.uc = param
				case "u":
					if param < 0 {
						param += 65536
					}
					r := rune(param)
					switch {
					case utf16.IsSurrogate(r) && r < 0xDC00:
						pendingHigh = r
					case utf16.IsSurrogate(r) && pendingHigh != 0:
						emitText(utf16.DecodeRune(pendingHigh, r))
						pendingHigh = 0
					default:
						emitText(r)
					}
					if !cur.skip {
						skipChars = cur.uc
					}
				case "outlinelevel":
					outline = param
				case "ls":
					isList = true
				case "ilvl":
					ilvl = param
				case "trowd":
					if !inRow {
						inRow = true
						if len(d.tables) == 0 {
							d.startTable()
						}
					}
				case "cell":
					finishPara()
					d.endCell()
				case "row":
					finishPara()
					d.endRow()
					inRow = false
				case "ldblquote":
					emitText('“')
				case "rdblquote":
					emitText('”')
				case "lquote":
					emitText('‘')
				case "rquote":
					emitText('’')
				case "endash":
					emitText('–')
				case "emdash":
					emitText('—')
				case "bullet":
					emitText('•')
				case "emspace", "enspace", "qmspace":
					emitText(' ')
				case "listtext", "pntext":
					cur.lt = true
				default:
					if rtfSkipDest[word] {
						cur.skip = true
					}
				}
			default:
				p++
			}
		default:
			if c < 32 {
				p++
				break
			}
			emitText(cpRune(c))
			p++
		}
	}
	finishPara()
	for len(d.tables) > 0 {
		d.endTable()
	}
}
