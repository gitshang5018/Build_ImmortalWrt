package core

import (
	"regexp"
	"testing"
)

func TestDohBlockRegexesMangledSuffix(t *testing.T) {
	regexes := dohBlockRegexes([]string{"doh.pub", "dns.google"})
	compiled := make([]*regexp.Regexp, len(regexes))
	for i, r := range regexes {
		compiled[i] = regexp.MustCompile(r)
	}
	match := func(host string) bool {
		for _, re := range compiled {
			if re.MatchString(host) {
				return true
			}
		}
		return false
	}
	// 搜索域无点拼接的畸形域名必须命中
	for _, host := range []string{"doh.pubdefault", "x.doh.pubdefault", "dns.googledefault"} {
		if !match(host) {
			t.Errorf("%s should match doh block regex", host)
		}
	}
	// 正常域名不误伤: 精确域名与子域名由 domain_suffix 处理, 这里不要求命中
	for _, host := range []string{"doh.pub", "www.doh.pub", "doh.pub.example.com", "example.com", "mydoh.pubdefault"} {
		if match(host) {
			t.Errorf("%s should not match doh block regex", host)
		}
	}
}
