package app

import (
	"regexp"
	"strings"
	"testing"
)

func TestStartupBanner(t *testing.T) {
	for _, first := range []bool{true, false} {
		for _, lan := range []string{"", "192.168.255.255:65535"} {
			show := func(color bool) string { return startupBanner("v1.2.3", "127.0.0.1:17321", lan, first, color) }
			plain, styled := show(false), show(true)
			if strings.Contains(plain, "首次登录：admin / password（请尽快修改）") != first || strings.Contains(plain, "admin") != first || strings.Contains(plain, "password") != first || strings.Contains(plain, "内网访问") != (lan != "") {
				t.Fatal(plain)
			}
			if styled == plain || regexp.MustCompile("\x1b\\[[0-9;]+m").ReplaceAllString(styled, "") != plain {
				t.Fatal("color formatting")
			}
			for _, line := range strings.Split(strings.TrimSpace(plain), "\n") {
				if strings.HasPrefix(line, "│") && bannerWidth(strings.Trim(line, "│")) != 44 {
					t.Fatal(line)
				}
			}
		}
	}
}
