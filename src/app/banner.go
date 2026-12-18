package app

import "strings"

// Banner text uses ASCII and full-width Chinese characters only.
func bannerWidth(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 127 {
			n++
		}
	}
	return n
}

func startupBanner(version, local, lan string, initial, color bool) string {
	paint := func(code, s string) string {
		if !color || s == "" {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	title := "播了吗 " + version
	width := max(44, bannerWidth(title)+4)
	var b strings.Builder
	rule := func(left, right string) {
		b.WriteString(paint("36", left+strings.Repeat("─", width)+right) + "\n")
	}
	row := func(label, value, code string) {
		edge := paint("36", "│")
		b.WriteString(edge + "  " + label + paint(code, value) + strings.Repeat(" ", width-2-bannerWidth(label+value)) + edge + "\n")
	}
	rule("╭", "╮")
	row("", title, "1;35")
	row("", "", "")
	row("本机访问：", "http://"+local, "1;32")
	if lan != "" {
		row("内网访问：", "http://"+lan, "1;32")
	}
	if initial {
		row("首次登录：", "admin / password（请尽快修改）", "1;33")
	}
	row("", "", "")
	row("", "按 Ctrl+C 停止服务", "36")
	rule("╰", "╯")
	return b.String()
}
