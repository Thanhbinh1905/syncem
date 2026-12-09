package manage

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/web"
)

func deviceError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func deviceForm(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != auth.Origin(r) {
		deviceError(w, http.StatusForbidden, "invalid_request")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		deviceError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	if id := r.PostForm.Get("client_id"); id != "" && id != "syncem" {
		deviceError(w, http.StatusBadRequest, "invalid_client")
		return false
	}
	return true
}

func (h *Handler) deviceStart(w http.ResponseWriter, r *http.Request) {
	c := h.ctrl()
	if c == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "control_required", "control_urls": h.urls()})
		return
	}
	if !deviceForm(w, r) {
		return
	}
	view, code, err := c.StartDevice(r.PostForm.Get("client_name"), auth.ClientIP(r))
	if err != nil {
		w.Header().Set("Retry-After", "60")
		deviceError(w, http.StatusTooManyRequests, "slow_down")
		return
	}
	uri := auth.Origin(r) + "/device"
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code": code, "user_code": view.Code, "verification_uri": uri,
		"verification_uri_complete": uri + "?code=" + view.Code,
		"expires_in":                int(control.DeviceWindow.Seconds()), "interval": int(control.DeviceInterval.Seconds()),
	})
}

func (h *Handler) devicePoll(w http.ResponseWriter, r *http.Request) {
	c := h.ctrl()
	if c == nil {
		deviceError(w, http.StatusConflict, "control_required")
		return
	}
	if !deviceForm(w, r) {
		return
	}
	if r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
		deviceError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	code := r.PostForm.Get("device_code")
	if len(code) != 43 {
		deviceError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	tok, problem, err := c.PollDevice(code, auth.ClientIP(r))
	switch {
	case errors.Is(err, control.ErrDeviceRate):
		w.Header().Set("Retry-After", "60")
		deviceError(w, http.StatusTooManyRequests, problem)
	case err != nil:
		deviceError(w, http.StatusInternalServerError, "server_error")
	case problem != "":
		deviceError(w, http.StatusBadRequest, problem)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"access_token": tok.Token, "token_type": "Bearer", "expires": tok.Expires, "expires_in": int(tok.TTL.Seconds())})
	}
}

func (h *Handler) deviceBrowser(w http.ResponseWriter, r *http.Request) bool {
	p := principal(r)
	switch {
	case h.ctrl() == nil:
		respond(w, r, nil, errNotControl)
	case !p.Cookie || p.Session.Kind != policy.KindBrowser:
		respond(w, r, nil, fail(http.StatusForbidden, "device.browserRequired"))
	default:
		return true
	}
	return false
}

func (h *Handler) devicePage(w http.ResponseWriter, r *http.Request) {
	if !h.deviceBrowser(w, r) {
		return
	}
	p, pol := principal(r), h.a.Policy()
	nodes := make([]nodeView, 0, len(pol.Nodes))
	for _, n := range pol.Nodes {
		if pol.Visible(p.User, n.ID, nil) {
			nodes = append(nodes, nodeView{ID: n.ID, Name: n.Name})
		}
	}
	if err := h.pages.Device(w, r, map[string]any{"account": p.User.Name, "nodes": nodes}); err != nil {
		h.log.Error("device approval page", "err", err)
	}
}

func (h *Handler) deviceReview(w http.ResponseWriter, r *http.Request) {
	if !h.deviceBrowser(w, r) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	view, err := h.ctrl().DeviceRequest(req.Code, auth.ClientIP(r))
	if err != nil {
		respond(w, r, nil, deviceApprovalError(err))
		return
	}
	respond(w, r, map[string]any{"code": view.Code, "name": view.Name, "expires": view.Expires.Unix()}, nil)
}

func (h *Handler) deviceDecision(w http.ResponseWriter, r *http.Request) {
	if !h.deviceBrowser(w, r) {
		return
	}
	var req struct {
		Code     string         `json:"code"`
		Mode     string         `json:"mode"`
		Password string         `json:"password"`
		Scopes   []policy.Grant `json:"scopes"`
	}
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	ip := auth.ClientIP(r)
	c := h.ctrl()
	if _, err := c.DeviceRequest(req.Code, ip); err != nil {
		respond(w, r, nil, deviceApprovalError(err))
		return
	}
	decide := func() error {
		return c.DecideDevice(req.Code, principal(r).Session.ID, req.Mode, req.Password, req.Scopes)
	}
	var err error
	if req.Mode == "full" {
		err = h.a.Throttle(ip, decide, control.ErrBadCredentials)
	} else {
		err = decide()
	}
	respond(w, r, nil, deviceApprovalError(err))
}

func deviceApprovalError(err error) error {
	var throttle *auth.ThrottledError
	switch {
	case errors.Is(err, control.ErrDeviceRate):
		return fail(http.StatusTooManyRequests, "errors.rateLimit.other", "60")
	case errors.As(err, &throttle):
		secs := int(throttle.Wait.Seconds()) + 1
		return fail(http.StatusTooManyRequests, web.Plural("errors.rateLimit", secs), strconv.Itoa(secs))
	}
	return err
}
