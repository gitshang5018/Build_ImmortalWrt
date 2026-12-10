package core

import "testing"

func TestSplitEarlyData(t *testing.T) {
	cases := []struct {
		in, path, hdr string
		ed            int
	}{
		{"/ws", "/ws", "", 0},
		{"/ws?ed=2048", "/ws", "Sec-WebSocket-Protocol", 2048},
		{"/ws?ed=2560&eh=X-Ed", "/ws", "X-Ed", 2560},
		{"/ws?a=1&ed=2048", "/ws?a=1", "Sec-WebSocket-Protocol", 2048},
		{"/?ed=2048", "/", "Sec-WebSocket-Protocol", 2048},
	}
	for _, c := range cases {
		p, ed, h := splitEarlyData(c.in)
		if p != c.path || ed != c.ed || h != c.hdr {
			t.Errorf("%s => %s %d %s", c.in, p, ed, h)
		}
	}
}
