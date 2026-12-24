package controller

import (
	"flag"
	"strings"
	"testing"
)

func TestWriteArgs(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		in, want string
		ok       bool
	}{
		{[]string{"hi.txt", "--content", "hello"}, "", "", false},
		{[]string{"hi.txt"}, "", "", false},
		{[]string{"--stdin", "hi.txt"}, "", "", false},
		{[]string{"--content", "hello", "--stdin", "hi.txt"}, "oops", "", false},
		{[]string{"--content", "hello", "hi.txt", "extra"}, "", "", false},
		{[]string{"--content", "hello", "hi.txt"}, "", "hello", true},
		{[]string{"--content=", "hi.txt"}, "", "", true},
		{[]string{"--stdin", "hi.txt"}, "你好", "你好", true},
	} {
		req, err := ParseWrite(flag.NewFlagSet("write", flag.ContinueOnError), tc.args, strings.NewReader(tc.in))
		if (err == nil) != tc.ok || tc.ok && (req.Content != tc.want || req.Path != "hi.txt") {
			t.Errorf("%q => %+v %v", tc.args, req, err)
		}
	}
}

func TestProfileScope(t *testing.T) {
	saved := Profile{Server: "wss://a.test", ServerKey: "old", DeviceID: "123456789", AccessCode: "OLD", TLSPin: "old-pin"}
	for _, other := range []string{"ws://a.test", "wss://a.test:9999", "wss://a.test/b", "wss://b.test"} {
		if p := MergeProfile(saved, Profile{Server: other}, ""); p != (Profile{Server: other}) {
			t.Errorf("inherited credentials: %+v", p)
		}
	}
	if p := MergeProfile(saved, Profile{Server: "wss://a.test/"}, ""); p != saved {
		t.Error("same server lost settings")
	}
	if p := MergeProfile(saved, Profile{Server: "wss://b.test", ServerKey: "new"}, ""); p.ServerKey != "new" || p.TLSPin != "" {
		t.Error("explicit override failed")
	}
}
