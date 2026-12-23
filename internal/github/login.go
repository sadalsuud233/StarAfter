package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/zalando/go-keyring"

	"starafter/internal/local"
)

const verifyURL = "https://github.com/login/device"

// Set by a release maintainer with -ldflags -X. Never ship a client secret.
var ClientID string

func Login(ctx context.Context, lang local.Lang, id string, noOpen bool) error {
	if token := ghToken(ctx); token != "" {
		s, err := authenticate(ctx, client, token)
		if err != nil {
			return err
		}
		fmt.Printf(lang.Text("Using gh account @%s.\n", "正在使用 gh 账号 @%s。\n"), s.user.Login)
		return nil
	}
	if id == "" {
		id = os.Getenv("STARAFTER_CLIENT_ID")
	}
	if id == "" {
		id = ClientID
	}
	if id == "" {
		if _, err := exec.LookPath("gh"); err == nil && !noOpen {
			c := gh(ctx, "auth", "login", "--web", "--hostname", "github.com", "--git-protocol", "https", "--skip-ssh-key")
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			return c.Run()
		}
		return errors.New(lang.Text("Install gh and run gh auth login --web, or supply a GitHub App device-flow client ID with --client-id.", "请安装 gh 并运行 gh auth login --web，或用 --client-id 提供已启用设备流的 GitHub App 客户端 ID。"))
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9._-]{4,100}$`).MatchString(id) {
		return errors.New("invalid client ID")
	}
	token, err := deviceFlow(ctx, client, id, func(code string) {
		fmt.Printf(lang.Text("Open %s and enter %s. Keep the code private.\n", "请打开 %s 并输入 %s，切勿转发此代码。\n"), verifyURL, code)
		if !noOpen {
			openBrowser()
		}
	}, wait)
	if err != nil {
		return err
	}
	s, err := authenticate(ctx, client, token)
	if err != nil {
		return err
	}
	if err = keyring.Set(service, account, token); err != nil {
		return errors.New(lang.Text("No secure credential store. Use gh or configure the OS keyring.", "系统凭据库不可用。请配置系统凭据库或改用 gh。"))
	}
	fmt.Printf(lang.Text("Signed in as @%s.\n", "已登录 @%s。\n"), s.user.Login)
	return nil
}
func Logout() error {
	err := keyring.Delete(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
func openBrowser() {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", verifyURL)
	case "darwin":
		c = exec.Command("/usr/bin/open", verifyURL)
	default:
		if _, ok := os.LookupEnv("WSL_DISTRO_NAME"); ok {
			c = exec.Command("wslview", verifyURL)
		} else {
			c = exec.Command("xdg-open", verifyURL)
		}
	}
	if c.Start() == nil {
		_ = c.Process.Release()
	}
}
func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type deviceReply struct {
	Device   string `json:"device_code"`
	Code     string `json:"user_code"`
	Expires  int    `json:"expires_in"`
	Interval int    `json:"interval"`
	Token    string `json:"access_token"`
	Problem  string `json:"error"`
}

func post(ctx context.Context, h *http.Client, path string, values url.Values) (deviceReply, error) {
	var r deviceReply
	req, err := http.NewRequestWithContext(ctx, "POST", "https://github.com/login/"+path, strings.NewReader(values.Encode()))
	if err != nil {
		return r, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StarAfter")
	res, err := h.Do(req)
	if err != nil {
		return r, errors.New("GitHub device login failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return r, fmt.Errorf("GitHub device login HTTP %d", res.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&r)
	return r, err
}

func deviceFlow(ctx context.Context, h *http.Client, id string, show func(string), sleep func(context.Context, time.Duration) error) (string, error) {
	args := url.Values{"client_id": {id}}
	// GitHub Apps use the user permissions configured in the registration.
	// Legacy OAuth Apps use the public_repo scope to star public repositories.
	if strings.HasPrefix(id, "Ov") {
		args.Set("scope", "public_repo")
	}
	r, err := post(ctx, h, "device/code", args)
	if err != nil {
		return "", err
	}
	if r.Device == "" || r.Expires <= 0 || r.Expires > 3600 || !regexp.MustCompile(`^[A-Za-z0-9-]{4,32}$`).MatchString(r.Code) {
		return "", errors.New("check GitHub App client ID and device flow settings")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(r.Expires)*time.Second)
	defer cancel()
	show(r.Code)
	delay := r.Interval
	if delay < 1 {
		delay = 5
	}
	form := url.Values{"client_id": {id}, "device_code": {r.Device}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}
	for {
		if err = sleep(ctx, time.Duration(delay)*time.Second); err != nil {
			return "", err
		}
		result, err := post(ctx, h, "oauth/access_token", form)
		if err != nil {
			return "", err
		}
		switch result.Problem {
		case "authorization_pending":
			continue
		case "slow_down":
			delay = max(delay+5, result.Interval)
		case "":
			if result.Token == "" {
				return "", errors.New("empty access token")
			}
			return result.Token, nil
		default:
			return "", errors.New("GitHub device login declined or expired")
		}
	}
}
