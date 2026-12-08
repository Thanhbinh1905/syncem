package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Identity struct {
	Node        string   `json:"node"`
	Cluster     string   `json:"cluster"`
	Control     string   `json:"control"`
	ControlURLs []string `json:"control_urls"`
}

func (c *Client) Identity(ctx context.Context) (Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Server()+"/__syncem/ping", nil)
	if err != nil {
		return Identity{}, err
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return Identity{}, err
	}
	defer res.Body.Close()
	var id Identity
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&id) != nil || id.Node == "" || id.Cluster == "" {
		return Identity{}, errors.New("address did not identify itself as a syncem node")
	}
	return id, nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

type DeviceStart struct {
	Code        string `json:"device_code"`
	UserCode    string `json:"user_code"`
	URL         string `json:"verification_uri"`
	CompleteURL string `json:"verification_uri_complete"`
	ExpiresIn   int    `json:"expires_in"`
	Interval    int    `json:"interval"`
}

type DeviceError struct {
	Code       string
	RetryAfter time.Duration
}

func (e *DeviceError) Error() string {
	switch e.Code {
	case "access_denied":
		return "sign-in was denied in the browser"
	case "expired_token":
		return "the sign-in code expired; run syncem login again"
	case "slow_down":
		return "too many sign-in requests; wait a minute and try again"
	default:
		return "the control could not complete device sign-in"
	}
}

var userCode = regexp.MustCompile(`^[A-Z2-9]{4}-[A-Z2-9]{4}$`)

func (c *Client) StartDevice(ctx context.Context, name string) (DeviceStart, error) {
	var out DeviceStart
	if err := c.deviceRequest(ctx, "start", url.Values{"client_name": {name}}, &out); err != nil {
		return DeviceStart{}, err
	}
	if len(out.Code) != 43 || !userCode.MatchString(out.UserCode) || out.ExpiresIn <= 0 || out.ExpiresIn > 600 || out.Interval <= 0 || out.Interval > out.ExpiresIn || !c.verificationURL(out.URL) || (out.CompleteURL != "" && !c.verificationURL(out.CompleteURL)) {
		return DeviceStart{}, errors.New("the control returned invalid device sign-in details")
	}
	return out, nil
}

func (c *Client) verificationURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == c.base.Scheme && strings.EqualFold(u.Host, c.base.Host) && u.User == nil && u.Path == "/device"
}

func (c *Client) PollDevice(ctx context.Context, code string) (string, error) {
	var out struct {
		Token string `json:"access_token"`
	}
	err := c.deviceRequest(ctx, "poll", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {code}}, &out)
	if err == nil && out.Token == "" {
		err = errors.New("the control did not return an access token")
	}
	return out.Token, err
}

func (c *Client) deviceRequest(ctx context.Context, endpoint string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form.Set("client_id", "syncem")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Server()+"/api/device/"+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Syncem", "1")
	res, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(io.LimitReader(res.Body, 16384))
	if res.StatusCode != http.StatusOK {
		var failure struct{ Error string }
		if dec.Decode(&failure) != nil || failure.Error == "" {
			return fmt.Errorf("device sign-in: HTTP %d", res.StatusCode)
		}
		seconds, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return &DeviceError{Code: failure.Error, RetryAfter: time.Duration(min(seconds, 600)) * time.Second}
	}
	if err := dec.Decode(out); err != nil {
		return errors.New("the control returned an unreadable device sign-in response")
	}
	return nil
}
