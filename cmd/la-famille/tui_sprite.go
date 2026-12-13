package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type act int

const (
	raoul act = iota
	skater
	maestro
	janitor
)

var acts = [...]struct {
	name, trick, highlight, body, shade string
}{
	raoul:   {"Raoul(s)", "Hat toss", "157", "48", "36"},
	skater:  {"Skater", "Kickflip", "159", "45", "32"},
	maestro: {"Maestro", "Crescendo", "229", "215", "202"},
	janitor: {"Janitor", "Bubble bath", "225", "177", "99"},
}

const (
	spriteWidth  = 47
	spriteHeight = 32
	trickFrames  = 16
)

type performance struct {
	act    act
	frame  int
	trick  int
	paused bool
}

// Each row is one pixel high. Mirroring the left arms lets each side wave
// independently without maintaining two sets of drawings.
type sprite [spriteHeight][spriteWidth]byte

func (s *sprite) stamp(x, y, direction int, rows ...string) {
	for i, row := range rows {
		for j := range len(row) {
			px, py := x+direction*j, y+i
			if row[j] != '.' && px >= 0 && px < spriteWidth && py >= 0 && py < spriteHeight {
				s[py][px] = row[j]
			}
		}
	}
}

func (p performance) pixels() sprite {
	var s sprite
	t := p.frame
	wave := [...]int{0, 0, 1, 1, 1, 0, 0, -1, -1, -1}
	lift := min(3, p.trick, trickFrames-p.trick)
	x, y := spriteWidth/2, 2+wave[t/2%len(wave)]
	if p.act == skater {
		x += wave[t%len(wave)]
		y = 1 - min(1, lift)
	}
	p.effects(&s)
	for _, side := range []int{1, -1} {
		beat := wave[(t+3+side*2)%len(wave)]
		tip := y + 8 + beat - lift/2
		s.stamp(x-20*side, tip, side,
			"..llgg", ".lggggd", "lggd.ggd", "ggd..ddd",
			"ggd", "gggd", ".ggggdd", "..ggggggggggg", "....ddgggggggg")
		s.stamp(x-20*side, y+17, side,
			"............dgggggggg",
			".........dggggggggggg",
			"..gg...dggggggggggggg",
			".gg...dggg..dgggdggg",
			".ggd.dgggd..gggd.ggg",
			"..ggggggd..gggd..ggg",
			"...dddd...gggd...ggg",
			"......gg..gggd...ggg",
			"......ggggggd.gg.ggg",
			".......dddd...gggggd",
			"...............dddd")
		if side == -1 && p.act == maestro {
			for k := range 7 {
				s.stamp(x+15+k, tip+1-k+beat*k/3, 1, "ww")
			}
		}
	}
	s.stamp(x-9, y+5, 1,
		"....ddddddddddd....",
		"..dllllggggggggdd..",
		".dllggggggggggggdd.",
		".dlgggggggggggggdd.",
		"dggyyyyygggggggggdd",
		"dgywwwwwygggwwwwgdd",
		"dgywwwhhygggwwhhgdd",
		"dgywwhhhygggwhhhgdd",
		"dgywwwwwygggwwwwgdd",
		"dygyyyyygggggggggdd",
		".yggppgghggghgppdd.",
		".ydgggggghhhggggdd.",
		".y.dgggggggggggdd..",
		"..y.ddggggggggdd...")
	if t%43 == 19 || p.trick > 0 {
		s.stamp(x+3, y+10, 1, "gggg", "ghhg", "hggg", "gggg")
	}
	switch p.act {
	case skater:
		s.stamp(x-6, y+1, 1, "....ppppppp", "..ppyyyyppppp", ".pppyppypppppp",
			".ppppyyppppppp", "ppppppppppppppppppp")
		if lift == 3 {
			s.stamp(x-10, 28, 1, "yyyyyyyyyyyyyyyyyyyyy", "..hh.............hh..")
		} else {
			s.stamp(x-14, 28, 1,
				"pp.........................pp", ".ppppppppppppppppppppppppppp.",
				".....yyy.............yyy.....", ".....vvv.............vvv.....")
		}
	case janitor:
		s.stamp(x-7, y+2, 1, "....bbbbbbb", "..bwwbbbbbbbb", ".bwwbbbbbbbbbb", "bbbbbbbbbbbbbbb")
		s.stamp(x-19, y+6, 1, ".yy", ".yy", ".yy", ".yy", ".yy", ".yy", ".yy",
			".yy", ".yy", "pppp", "yyyy", "yyyy", "y.yy")
	default:
		hatY := y
		if p.act == raoul {
			hatY = max(0, y-lift)
		} else {
			s.stamp(x-3, y+18, 1, "pp...pp", "pppvppp", "pp...pp")
		}
		s.stamp(x-7, hatY, 1,
			"..vvvvvvvvvvv..", "..vLhhhhhhhhv..", "..vLhhhhhhhhv..",
			"..vLhhhhhhhhv..", "..pppppppppyp..", "vvvvvvvvvvvvvvv")
	}
	return s
}

func (p performance) effects(s *sprite) {
	n := 6
	if p.trick > 0 {
		n = 16
	}
	for i := range n {
		x := 1 + (i*7)%12
		if i%2 == 1 {
			x = spriteWidth - 4 - x
		}
		y := (i*13 + 31 - p.frame%32) % 32
		switch p.act {
		case maestro:
			s.stamp(x, y, 1, "..yy", "..y.", "..y.", "yyy.", "yy..")
		case janitor:
			s.stamp(x, y, 1, ".ww.", "w..b", "b..b", ".bb.")
		case skater:
			s.stamp((i*11+46-p.frame%47)%47, 28+i%4, 1, "bbb")
		default:
			if (i+p.frame/3)%3 == 0 {
				s.stamp(x, y, 1, ".y.", "ywy", ".y.")
			} else {
				s.stamp(x, y, 1, "p")
			}
		}
	}
}

// A foreground/background pair packs two square pixels into a terminal cell.
// A transparent half uses the terminal's own background, including light themes.
func (p performance) pixelArt(scale int) string {
	a := acts[p.act]
	colors := map[byte]string{
		'g': a.body, 'd': a.shade, 'l': a.highlight, 'v': "105", 'L': "147",
		'h': "234", 'w': "231", 'y': "221", 'p': "205", 'b': "81",
	}
	profile := lipgloss.ColorProfile()
	pixels := p.pixels()
	var out strings.Builder
	for y := 0; y < spriteHeight; y += 2 / scale {
		if y > 0 {
			out.WriteByte('\n')
		}
		top, bottom := pixels[y], pixels[y+2/scale-1]
		for x := 0; x < spriteWidth; {
			end := x + 1
			for end < spriteWidth && top[end] == top[x] && bottom[end] == bottom[x] {
				end++
			}
			fg, bg := top[x], bottom[x]
			glyph := "▀"
			switch {
			case fg == 0 && bg == 0:
				glyph = " "
			case fg == bg:
				glyph, bg = "█", 0
			case fg == 0:
				glyph, fg, bg = "▄", bg, 0
			}
			run := strings.Repeat(glyph, scale*(end-x))
			if fg != 0 {
				style := profile.String().Foreground(profile.Color(colors[fg]))
				if bg != 0 {
					style = style.Background(profile.Color(colors[bg]))
				}
				run = style.Styled(run)
			}
			out.WriteString(run)
			x = end
		}
	}
	return out.String()
}
