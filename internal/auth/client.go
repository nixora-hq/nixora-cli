package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/nixora-hq/nixora-cli/internal/api"
)

type Session struct { Client *api.Client; Creds Credentials }
func (s *Session) Current()(string,string,error){ return s.Creds.AccessToken,s.Creds.RefreshToken,nil }
func (s *Session) Refresh(context.Context) error { return errors.New("token refresh is not available without stored refresh credentials") }

func Login(ctx context.Context, base, email, password, deviceName string, sessionOnly bool) (Credentials,error) {
	if sessionOnly { return Credentials{}, errors.New("session-only login is unavailable; set NIXORA_ACCESS_TOKEN for this shell session or configure the operating system credential manager") }
	c:=api.New(base,"",nil)
	device,err:=c.Post(ctx,"/v1/auth/device/start",map[string]any{"client_version":"0.1.0","device_name":deviceName},"")
	if err!=nil{return Credentials{},err}
	deviceID:=fmt.Sprint(device["device_id"]); deviceToken:=fmt.Sprint(device["device_token"])
	data,err:=c.Post(ctx,"/v1/auth/login",map[string]any{"email":email,"password":password,"client_type":"cli","device_id":deviceID,"device_token":deviceToken},"")
	if err!=nil{return Credentials{},err}
	creds:=Credentials{AccessToken:fmt.Sprint(data["access_token"]),RefreshToken:fmt.Sprint(data["refresh_token"]),DeviceID:deviceID,DeviceToken:deviceToken}
	if creds.AccessToken==""||creds.AccessToken=="<nil>" { return Credentials{},errors.New("gateway login response did not include access_token") }
	if err=Put(creds,false); err!=nil{return Credentials{},fmt.Errorf("could not store credentials securely: %w; configure the operating system credential manager or use NIXORA_ACCESS_TOKEN",err)}
	return creds,nil
}

func RefreshToken(ctx context.Context, base string, c *Credentials) error {
	if c.RefreshToken=="" {return errors.New("no refresh token stored; run nixora login")}
	data,err:=api.New(base,"",nil).Post(ctx,"/v1/auth/refresh",map[string]string{"refresh_token":c.RefreshToken},"")
	if err!=nil{return err}
	c.AccessToken=fmt.Sprint(data["access_token"]); c.RefreshToken=fmt.Sprint(data["refresh_token"])
	return Put(*c,false)
}

func Signup(ctx context.Context, base string, payload map[string]any) (map[string]any,error) {
	payload["client_type"]="cli"
	return api.New(base,"",nil).Post(ctx,"/v1/auth/signup",payload,"")
}

func EmailVerify(ctx context.Context, base, token string) (map[string]any,error) { return api.New(base,"",nil).Post(ctx,"/v1/auth/email/verify",map[string]string{"verification_token":token},"") }
func ResendVerification(ctx context.Context, base, email string) (map[string]any,error) { return api.New(base,"",nil).Post(ctx,"/v1/auth/email/resend",map[string]string{"email":email},"") }
func Logout(ctx context.Context, base string, creds Credentials) error {
	c:=api.New(base,"",nil); s:=&Session{Client:c,Creds:creds}; c.Auth=s
	_,err:=c.Post(ctx,"/v1/auth/logout",map[string]any{},""); return err
}
func Query(q url.Values) url.Values { return q }
