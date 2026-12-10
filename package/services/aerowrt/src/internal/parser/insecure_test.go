package parser

import "testing"

func TestHy2InsecureVariants(t *testing.T) {
	cases := map[string]bool{
		// HY2 默认跳过证书验证才通 (自签证书): 链接不带 insecure 参数时也为 true,
		// 只有明确写 insecure=0/false 时才关
		"hy2://pw@1.2.3.4:443?sni=a.com#x":                     true,
		"hy2://pw@1.2.3.4:443?insecure=0#x":                    false,
		"hy2://pw@1.2.3.4:443?insecure=1#x":                    true,
		"hysteria2://pw@1.2.3.4:443?allow_insecure=true#x":     true,
		"hysteria2://pw@1.2.3.4:443?skip-cert-verify=true#x":   true,
		"hysteria2://pw@1.2.3.4:443?pinSHA256=AB%3ACD#x":       true,
		"vless://u@1.2.3.4:443?security=tls&allowInsecure=1#x": true,
	}
	for link, want := range cases {
		n, err := ParseNodeLink(link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		if n.Insecure != want {
			t.Errorf("%s: insecure=%v want %v", link, n.Insecure, want)
		}
	}
}
