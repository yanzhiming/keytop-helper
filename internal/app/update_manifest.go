package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

func updateHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("不安全的更新下载跳转")
		}
		return nil
	}}
}

// Both native controls and the web notice use the same bounded, anonymous release request.
func requestUpdate(ctx context.Context, client *http.Client, current, target string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "KeytopHelper/"+current)
	req.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("暂时无法连接更新仓库，请稍后重试")
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		return nil, fmt.Errorf("仓库尚未发布可用的更新")
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新仓库暂不可用（HTTP %d）", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("更新信息下载未完成")
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("更新文件超出大小限制")
	}
	return data, nil
}
