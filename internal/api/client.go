package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Credentials interface { Current() (string, string, error); Refresh(context.Context) error }
type Client struct { BaseURL string; OrganizationID string; HTTP *http.Client; Auth Credentials }
type APIError struct { Status int `json:"-"`; Code string `json:"code"`; Message string `json:"message"`; TraceID string `json:"trace_id"`; Retryable bool `json:"retryable"`; Details any `json:"details"`; Advice map[string]any `json:"advice"` }
var sensitiveText=regexp.MustCompile(`(?i)(password|token|secret|authorization|credential)(["']?\s*[:=]\s*["']?)[^"'\s,}]+`)
var bearerText=regexp.MustCompile(`(?i)bearer\s+[a-z0-9._~+/=-]+`)
var signedURL=regexp.MustCompile(`(?i)https?://[^\s]+\?[^\s]+`)
func RedactText(s string)string{s=sensitiveText.ReplaceAllString(s,"$1$2[REDACTED]");s=bearerText.ReplaceAllString(s,"Bearer [REDACTED]");return signedURL.ReplaceAllString(s,"[SIGNED URL REDACTED]")}
func (e *APIError) Error() string { messages:=map[string]string{"EMAIL_VERIFICATION_REQUIRED":"verify your email, then run nixora login again","VERIFICATION_TOKEN_INVALID":"this verification token is invalid or already used; run `nixora whoami` to check email_verified, or request a new link with `nixora resend-verification`","INVALID_CREDENTIALS":"email or password is incorrect","DEVICE_REGISTRATION_INVALID":"CLI device registration is invalid; run nixora login again","ORGANIZATION_SELECTION_REQUIRED":"select an organization by signing in through an account session that has an active organization"};s:=e.Code;if m:=messages[e.Code];m!=""{s=m}else if e.Message!=""{s += ": "+RedactText(e.Message)};if e.TraceID!=""{s += " (trace "+RedactText(e.TraceID)+")"};return s }

func New(base, org string, auth Credentials) *Client {
	return &Client{BaseURL: strings.TrimRight(base, "/"), OrganizationID: org, Auth: auth, HTTP: &http.Client{Timeout: 45*time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { if len(via)>0 && req.URL.Host != via[0].URL.Host { return http.ErrUseLastResponse }; if len(via)>=5 { return errors.New("too many redirects") }; return nil }}}
}

func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any, headers map[string]string) (map[string]any, error) {
	var raw []byte
	var err error
	if body != nil { raw, err = json.Marshal(body); if err != nil { return nil, err } }
	u := c.BaseURL + path
	if len(query)>0 { u += "?" + query.Encode() }
	refreshed:=false
	for attempt:=0; attempt<5; attempt++ {
		req, e := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(raw)); if e != nil { return nil,e }
		req.Header.Set("Accept", "application/json")
		if body != nil { req.Header.Set("Content-Type", "application/json") }
		if c.Auth != nil { token, _, e := c.Auth.Current(); if e == nil && token != "" { req.Header.Set("Authorization", "Bearer "+token) } }
		for k,v := range headers { req.Header.Set(k,v) }
		resp, e := c.HTTP.Do(req); if e != nil { if method==http.MethodGet&&attempt<3{time.Sleep(time.Duration(attempt+1)*time.Second);continue};return nil, NetworkError(e) }
		b, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20)); resp.Body.Close(); if e != nil { return nil,e }
		if (resp.StatusCode==401) && c.Auth!=nil&&!refreshed { if e:=c.Auth.Refresh(ctx); e==nil { refreshed=true;continue } }
		if method==http.MethodGet&&(resp.StatusCode==429||resp.StatusCode==502||resp.StatusCode==503)&&attempt<3{delay:=time.Duration(attempt+1)*time.Second;if v:=resp.Header.Get("Retry-After");v!=""{if seconds,e:=time.ParseDuration(v+"s");e==nil{delay=seconds}else if stamp,e:=http.ParseTime(v);e==nil&&time.Until(stamp)>0{delay=time.Until(stamp)}};select{case <-ctx.Done():return nil,ctx.Err();case <-time.After(delay):};continue}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			var envelope struct { Error APIError `json:"error"`; Detail string `json:"detail"`; TraceID string `json:"trace_id"` }
			_ = json.Unmarshal(b,&envelope); envelope.Error.Status=resp.StatusCode
			if envelope.Error.Code=="" { envelope.Error.Code=envelope.Detail }; if envelope.Error.TraceID=="" { envelope.Error.TraceID=envelope.TraceID };if envelope.Error.Message==""&&envelope.Detail!=""{envelope.Error.Message=envelope.Detail}
			if envelope.Error.Code=="" { envelope.Error.Code=resp.Status }
			return nil,&envelope.Error
		}
		var result map[string]any; if len(b)>0 { if e=json.Unmarshal(b,&result); e!=nil { return nil,e } }
		if data, ok:=result["data"].(map[string]any); ok { if meta,ok:=result["meta"];ok{data["_meta"]=meta};return data,nil }
		return result,nil
	}
	return nil, errors.New("authentication refresh failed")
}

func (c *Client) Get(ctx context.Context, path string, q url.Values) (map[string]any,error) { return c.Do(ctx,http.MethodGet,path,q,nil,nil) }
func (c *Client) Post(ctx context.Context, path string, body any, idem string) (map[string]any,error) { h:=map[string]string{}; if idem!="" { h["Idempotency-Key"]=idem }; return c.Do(ctx,http.MethodPost,path,nil,body,h) }
