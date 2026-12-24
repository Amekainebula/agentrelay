package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (p Profile) redeem(ctx context.Context, nonce string) (string, error) {
	port, token, ok := strings.Cut(p.grant, ":")
	n, err := strconv.ParseUint(port, 10, 16)
	if !ok || err != nil || n < 1024 || token == "" {
		return "", errors.New("本机接管授权格式无效")
	}
	body, _ := json.Marshal(map[string]string{"server": p.Server, "nonce": nonce})
	req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:"+strconv.Itoa(int(n))+"/api/mcp/redeem", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-AgentRelay-Grant", token)
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", errors.New("无法联系本机 AgentRelay 桌面窗口")
	}
	defer res.Body.Close()
	var reply struct{ ID, Proof string }
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&reply) != nil {
		return "", errors.New("授权已失效、已使用或中继不匹配，请重新授权")
	}
	if nonce == "" {
		return reply.ID, nil
	}
	if reply.Proof == "" {
		return "", errors.New("未获得接管授权")
	}
	return reply.Proof, nil
}
