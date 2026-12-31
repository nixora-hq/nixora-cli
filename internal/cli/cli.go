package cli

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nixora-hq/nixora-cli/internal/api"
	"github.com/nixora-hq/nixora-cli/internal/auth"
	"github.com/nixora-hq/nixora-cli/internal/config"
	"github.com/nixora-hq/nixora-cli/internal/output"
	"github.com/nixora-hq/nixora-cli/internal/source"
	"github.com/nixora-hq/nixora-cli/internal/update"
	"golang.org/x/term"
)

type ExitError struct { Code int; Message string }
func (e *ExitError) Error() string { return e.Message }
type settings struct { cfg config.Config; configFile, apiURL, org, format string; noInput, noColor bool }
type tokenAuth struct { base string; creds auth.Credentials }
func (t *tokenAuth) Current()(string,string,error){return t.creds.AccessToken,t.creds.RefreshToken,nil}
func (t *tokenAuth) Refresh(ctx context.Context)error{err:=auth.RefreshToken(ctx,t.base,&t.creds);if err!=nil{_ = auth.Clear()};return err}

func Execute(ctx context.Context) error { update.CleanUp();return execute(ctx,os.Args[1:]) }
func execute(ctx context.Context,args []string)error {
	if len(args)==0{help();return nil}
	cmd:="";var cmdArgs []string;var rawGlobals []string
	for i:=0;i<len(args);i++ { if args[i]=="--help"||args[i]=="-h" {help();return nil};if cmd==""&&!strings.HasPrefix(args[i],"--"){cmd=args[i];continue};if cmd==""{rawGlobals=append(rawGlobals,args[i]);name,_,has:=strings.Cut(strings.TrimPrefix(args[i],"--"),"=");if !has&&name!="no-input"&&name!="no-color"&&name!="quiet"&&i+1<len(args){i++;rawGlobals=append(rawGlobals,args[i])};continue};cmdArgs=append(cmdArgs,args[i]) }
	if cmd==""{help();return nil};if cmd=="version"{return versionCommand(rawGlobals)};if cmd=="update"{return updateCommand(ctx,rawGlobals,cmdArgs)}
	s,pre,err:=globals(rawGlobals);if err!=nil{return &ExitError{2,err.Error()}};tail,rest,err:=globals(cmdArgs);if err!=nil{return &ExitError{2,err.Error()}};s=mergeSettings(s,tail);rest=append(pre,rest...)
	if s.noColor{_ = os.Setenv("NO_COLOR","1")}
	if s.apiURL!=""{output.HideGateway(s.apiURL)};if v:=os.Getenv("NIXORA_API_URL");v!=""{output.HideGateway(v)};s.cfg,err=config.Load(s.configFile);output.HideGateway(s.cfg.APIURL);if err!=nil{return err};s.configFile=config.ActiveConfigPath(s.configFile);if s.apiURL!=""{s.cfg.APIURL=s.apiURL};output.HideGateway(s.cfg.APIURL);if s.org!=""{s.cfg.OrganizationID=s.org};if s.org==""{s.org=s.cfg.OrganizationID}
	switch cmd {
	case "signup":return signup(ctx,rest,s)
	case "login":return login(ctx,rest,s)
	case "verify-email":return verifyEmail(ctx,rest,s)
	case "resend-verification":return resendVerification(ctx,rest,s)
	case "logout":return logout(ctx,s)
	case "whoami":return whoami(ctx,s)
	case "org":return organization(ctx,rest,s)
	case "init":return initProject(ctx,rest,s)
	case "workload":return workload(ctx,rest,s)
	case "deploy":return deployCommand(ctx,rest,s)
	case "deployment":return deployment(ctx,rest,s)
	case "status":return statusCommand(ctx,rest,s)
	case "logs":return logs(ctx,rest,s)
	case "explain":return explainV2(ctx,rest,s)
	case "rollback":return rollback(ctx,rest,s)
	case "source":return sourceStatus(ctx,rest,s)
	case "preflight":return preflight(ctx,rest,s)
	case "doctor":return doctor(ctx,s)
	case "approval":return approval(ctx,rest,s)
	case "completion":return completion(rest)
	default:return &ExitError{2,"unknown command `"+cmd+"`; run `nixora --help`"}
	}
}

func mergeSettings(a,b settings)settings{if b.configFile!=""{a.configFile=b.configFile};if b.apiURL!=""{a.apiURL=b.apiURL};if b.org!=""{a.org=b.org};if b.format!="human"{a.format=b.format};a.noInput=a.noInput||b.noInput;a.noColor=a.noColor||b.noColor;return a}

func globals(args []string)(settings,[]string,error){s:=settings{format:"human"};rest:=[]string{};for i:=0;i<len(args);i++{a:=args[i];if !strings.HasPrefix(a,"--"){rest=append(rest,args[i:]...);break};n,v,ok:=strings.Cut(strings.TrimPrefix(a,"--"),"=");if !ok{if n=="no-input"{s.noInput=true;continue};if n=="no-color"{s.noColor=true;continue};if n=="quiet"{continue};if n!="config"&&n!="api-url"&&n!="org"&&n!="output"{rest=append(rest,args[i:]...);break};if i+1>=len(args){return s,nil,fmt.Errorf("--%s needs a value",n)};i++;v=args[i]};switch n{case "config":s.configFile=v;case "api-url":s.apiURL=v;case "org":s.org=v;case "output":s.format=v;case "no-input":s.noInput=v!="false";case "no-color":s.noColor=true}};if s.format=="table"{s.format="human"};if s.format!="human"&&s.format!="json"&&s.format!="yaml"{return s,rest,errors.New("--output must be table, json, or yaml")};return s,rest,nil}
func client(s settings)(*api.Client,error){c,e:=auth.Get();if e!=nil{return nil,errors.New("not logged in; run `nixora login`")};tokenOrg:=tokenOrganization(c.AccessToken);if s.org!=""&&tokenOrg!=""&&s.org!=tokenOrg{return nil,errors.New("the selected organization differs from this session; the gateway has no organization-switch endpoint, so log in to a session authorized for the desired organization")};a:=&tokenAuth{base:s.cfg.APIURL,creds:c};return api.New(s.cfg.APIURL,tokenOrg,a),nil}
func sessionClient(s settings)(*api.Client,error){c,e:=auth.Get();if e!=nil{return nil,errors.New("not logged in; run `nixora login`")};return api.New(s.cfg.APIURL,"",&tokenAuth{base:s.cfg.APIURL,creds:c}),nil}
func tokenOrganization(token string)string{parts:=strings.Split(token,".");if len(parts)<2{return ""};b,e:=base64.RawURLEncoding.DecodeString(parts[1]);if e!=nil{return ""};m:=map[string]any{};if json.Unmarshal(b,&m)!=nil{return ""};v,ok:=m["urn:nixora:organization_id"];if !ok{return ""};return fmt.Sprint(v)}
func emit(s settings,v any)error{if s.format=="json"{return output.JSON(v)};if s.format=="yaml"{return output.YAML(v)};m,ok:=v.(map[string]any);if !ok{b,_:=json.Marshal(v);_ = json.Unmarshal(b,&m)};return humanView(m)}
// stdin is shared so buffered input is not lost between prompts.
var stdin=bufio.NewReader(os.Stdin)
func prompt(label string,secret,noInput bool)(string,error){if noInput{return "",fmt.Errorf("%s is required in --no-input mode",label)};if strings.HasSuffix(label,"[y/N]"){output.Confirm(strings.TrimSpace(strings.TrimSuffix(label,"[y/N]")))}else{output.PromptWith(label,secret&&term.IsTerminal(int(os.Stdin.Fd())))};if secret&&term.IsTerminal(int(os.Stdin.Fd())){b,e:=term.ReadPassword(int(os.Stdin.Fd()));fmt.Fprintln(os.Stderr);return string(b),e};v,e:=stdin.ReadString('\n');return strings.TrimSpace(v),e}
// requireField returns a non-empty value from the flag or an interactive
// prompt, re-asking until one is given; --no-input fails naming the flag.
func requireField(v,flagName,label string,noInput bool)(string,error){v=strings.TrimSpace(v);if v!=""{return v,nil};if noInput{return "",&ExitError{2,"missing required value: --"+flagName+" (--no-input is set, so nixora won't prompt)"}};for{x,e:=prompt(label,false,false);if e!=nil{if errors.Is(e,io.EOF)&&strings.TrimSpace(x)==""{return "",&ExitError{2,"missing required value: --"+flagName}};if !errors.Is(e,io.EOF){return "",e}};if x=strings.TrimSpace(x);x!=""{return x,nil};output.PromptError("A value is required.")}}
func need(v,env,label string,secret,noInput bool)(string,error){if v!=""{return v,nil};if x:=os.Getenv(env);x!=""{return x,nil};return prompt(label,secret,noInput)}
func newID()string{b:=make([]byte,16);if _,e:=rand.Read(b);e!=nil{return fmt.Sprint(time.Now().UnixNano())};return hex.EncodeToString(b)}

func signup(ctx context.Context,args []string,s settings)error{
        f:=flag.NewFlagSet("signup",flag.ContinueOnError);f.SetOutput(io.Discard);email:=f.String("email","","");name:=f.String("name","","");orgName:=f.String("organization-name","","");slug:=f.String("organization-slug","","");ref:=f.String("referral-code","","");terms:=f.Bool("accept-terms",false,"");if e:=f.Parse(args);e!=nil{return e}
	var e error;*email,e=need(*email,"NIXORA_EMAIL","Email",false,s.noInput);if e!=nil{return e};*name,e=need(*name,"NIXORA_NAME","Full name",false,s.noInput);if e!=nil{return e};password,e:=need("","NIXORA_PASSWORD","Password (minimum 12 characters)",true,s.noInput);if e!=nil{return e}
        invite:=os.Getenv("NIXORA_INVITATION_TOKEN");if invite==""&&*orgName==""{if s.noInput{return errors.New("set NIXORA_INVITATION_TOKEN or provide organization name and slug")};invite,e=prompt("Invitation token (press Enter to create an organization)",true,false);if e!=nil{return e}};if invite==""{*orgName,e=need(*orgName,"NIXORA_ORGANIZATION_NAME","Organization name",false,s.noInput);if e!=nil{return e};*slug,e=need(*slug,"NIXORA_ORGANIZATION_SLUG","Organization slug",false,s.noInput);if e!=nil{return e}}else if *orgName!=""||*slug!=""{return errors.New("choose either invitation token or organization name and slug")};if invite!=""&&*ref!=""{return errors.New("referral code cannot be combined with an organization invitation")}
	if !*terms{if s.noInput{return errors.New("terms acceptance required; pass --accept-terms after reviewing them")};answer,e:=prompt("Accept the Nixora terms? [y/N]",false,false);if e!=nil{return e};if strings.ToLower(answer)!="y"&&strings.ToLower(answer)!="yes"{return errors.New("signup cancelled")}}
        body:=map[string]any{"email":*email,"password":password,"name":*name,"accept_terms":true,"client_type":"cli"};if invite!=""{body["invitation_token"]=invite}else{body["organization"]=map[string]string{"name":*orgName,"slug":*slug}};if *ref!=""{body["referral_code"]=*ref}
	d,e:=api.New(s.cfg.APIURL,"",nil).Post(ctx,"/v1/auth/signup",body,"");if e!=nil{return e};if s.format=="json"{return output.JSON(d)};if s.format=="yaml"{return output.YAML(d)};output.Message("success","Account created for "+*email,"We sent a verification email. Confirm it, then run `nixora login`.");fmt.Println();output.Next(output.NextStep{Command:"nixora verify-email",Description:"paste the token from the email"},output.NextStep{Command:"nixora resend-verification",Description:"send the email again"});return nil
}

func login(ctx context.Context,args []string,s settings)error{
	f:=flag.NewFlagSet("login",flag.ContinueOnError);f.SetOutput(io.Discard);email:=f.String("email","","");device:=f.String("device-name","","");if e:=f.Parse(args);e!=nil{return e};var e error;*email,e=need(*email,"NIXORA_EMAIL","Email",false,s.noInput);if e!=nil{return e};password,e:=need("","NIXORA_PASSWORD","Password",true,s.noInput);if e!=nil{return e};if *device==""{*device,_=os.Hostname()}
	base:=api.New(s.cfg.APIURL,"",nil);d,e:=base.Post(ctx,"/v1/auth/device/start",map[string]string{"client_version":"0.1.0","device_name":*device},"");if e!=nil{return e};deviceID:=fmt.Sprint(d["device_id"]);deviceToken:=fmt.Sprint(d["device_token"])
	d,e=base.Post(ctx,"/v1/auth/login",map[string]any{"email":*email,"password":password,"client_type":"cli","device_id":deviceID,"device_token":deviceToken},"");if e!=nil{return e};user:=mapValue(d["user"]);access:=fmt.Sprint(d["access_token"]);tokenOrg:=tokenOrganization(access);if s.org!=""&&tokenOrg!=""&&s.org!=tokenOrg{return errors.New("the gateway selected a different organization for this login; organization switching is not supported by the current API")};creds:=auth.Credentials{AccessToken:access,RefreshToken:fmt.Sprint(d["refresh_token"]),DeviceID:deviceID,DeviceToken:deviceToken,OrganizationID:tokenOrg,UserID:fmt.Sprint(user["id"])};if creds.AccessToken==""||creds.AccessToken=="<nil>"{return errors.New("login response did not include access token")};if e=auth.Put(creds,false);e!=nil{return fmt.Errorf("secure credential storage unavailable: %w (no plaintext token fallback is enabled)",e)};if tokenOrg!=""{s.cfg.OrganizationID=tokenOrg};if e=config.Save(s.configFile,s.cfg);e!=nil{return fmt.Errorf("credentials were stored but CLI config could not be saved: %w",e)};if s.format=="human"{loginSuccess(d,tokenOrg);return nil};return emit(s,map[string]any{"authenticated":true,"organization_id":tokenOrg,"credential_store":"operating_system"})
}

func verifyEmail(ctx context.Context,args []string,s settings)error{if len(args)>0{return errors.New("do not pass verification tokens as command arguments; run nixora verify-email and paste it at the secure prompt or set NIXORA_VERIFICATION_TOKEN")};token,e:=need("","NIXORA_VERIFICATION_TOKEN","Email verification token",true,s.noInput);if e!=nil{return e};d,e:=api.New(s.cfg.APIURL,"",nil).Post(ctx,"/v1/auth/email/verify",map[string]string{"verification_token":token},"");if e!=nil{return e};if s.format=="human"{output.Notice("success","Email verified.");output.Next(output.NextStep{Command:"nixora login",Description:"start a CLI session"});return nil};return emit(s,d)}
func resendVerification(ctx context.Context,args []string,s settings)error{email:="";if len(args)>0{email=args[0]};email,e:=need(email,"NIXORA_EMAIL","Account email",false,s.noInput);if e!=nil{return e};d,e:=api.New(s.cfg.APIURL,"",nil).Post(ctx,"/v1/auth/email/resend",map[string]string{"email":email},"");if e!=nil{return e};if s.format=="human"{output.Notice("info","If verification is available for this account, an email has been sent.");return nil};return emit(s,d)}

func logout(ctx context.Context,s settings)error{c,e:=auth.Get();if e!=nil{return e};a:=api.New(s.cfg.APIURL,"",&tokenAuth{base:s.cfg.APIURL,creds:c});_,remote:=a.Do(ctx,http.MethodPost,"/v1/auth/logout",url.Values{"user_id":{c.UserID}},nil,nil);local:=auth.Clear();if remote!=nil{output.Notice("warning","Remote sign-out failed; local credentials were cleared.")}else if local==nil&&s.format=="human"{output.Notice("success","Signed out. Local credentials were cleared.")};if local!=nil{return local};if s.format!="human"{return emit(s,map[string]any{"logged_out":true,"remote_logout_succeeded":remote==nil})};return nil}
func whoami(ctx context.Context,s settings)error{creds,e:=auth.Get();if e!=nil{return errors.New("not logged in; run nixora login")};return getAndEmit(ctx,s,"/v1/auth/me",url.Values{"user_id":{creds.UserID}})}
func organization(ctx context.Context,args []string,s settings)error{if len(args)==0||args[0]=="list"{c,e:=sessionClient(s);if e!=nil{return e};d,e:=c.Get(ctx,"/v1/organizations",nil);if e!=nil{return e};return emit(s,d)};if args[0]=="use"{return errors.New("the gateway currently has no organization-switch endpoint; `org use` is unavailable. The active organization is fixed in the login session")};return errors.New("usage: nixora org list | nixora org use <organization-id>")}
func getAndEmit(ctx context.Context,s settings,path string,q url.Values)error{c,e:=client(s);if e!=nil{return e};d,e:=c.Get(ctx,path,q);if e!=nil{return e};return emit(s,d)}
func statusCommand(ctx context.Context,args []string,s settings)error{id:="";watch:=false;for _,a:=range args{if a=="--watch"{watch=true}else if !strings.HasPrefix(a,"--"){id=a}};c,e:=client(s);if e!=nil{return e};if id==""{if s.cfg.WorkloadID==""{return errors.New("deployment ID required, or configure a workload with nixora init")};q:=url.Values{"workload_id":{s.cfg.WorkloadID},"limit":{"1"}};page,e:=c.Get(ctx,"/v1/deployments",q);if e!=nil{return e};rows,_:=page["deployments"].([]any);if len(rows)==0{return errors.New("no deployments found for the configured workload")};id=fmt.Sprint(mapValue(rows[0])["id"])};path:="/v1/deployments/"+id;if !watch{d,e:=c.Get(ctx,path,nil);if e!=nil{return e};return emit(s,d)};if s.format=="human"{d,e:=c.Get(ctx,path,nil);if e!=nil{return e};if e=emit(s,d);e!=nil{return e}}else if _,e=c.Get(ctx,path,nil);e!=nil{return e};if s.format=="human"{fmt.Println();output.EventHeader()};if e=stream(ctx,c,path+"/stream",false);e!=nil{return e};d,e:=c.Get(ctx,path,nil);if e!=nil{return e};if s.format=="human"{deploymentSummary(d);return nil};return emit(s,d)}
func who(ctx context.Context,s settings)error{return getAndEmit(ctx,s,"/v1/auth/me",nil)}
func initProject(ctx context.Context,args []string,s settings)error{
	f:=flag.NewFlagSet("init",flag.ContinueOnError);f.SetOutput(io.Discard);name:=f.String("name","","");typ:=f.String("type","","");env:=f.String("environment","","");provider:=f.String("provider","cloudflare","");runtime:=f.String("runtime-target","","");rootArg:=f.String("project-root","","");if e:=f.Parse(args);e!=nil{return e}
	// Reject a bad --environment before asking for anything else.
	if strings.TrimSpace(*env)!=""{v,e:=parseEnvironment(*env);if e!=nil{return e};*env=v}
	// Ask in a fixed order; environment has no default and must be chosen explicitly.
	for _,field:=range []struct{flag,label string;value *string}{{"name","Workload name",name},{"type","Workload type",typ},{"environment","",env},{"runtime-target","Runtime target",runtime}}{var v string;var e error;if field.flag=="environment"{v,e=requireEnvironment(*field.value,s.noInput)}else{v,e=requireField(*field.value,field.flag,field.label,s.noInput)};if e!=nil{return e};*field.value=v}
	c,e:=client(s);if e!=nil{return e};finish:=func(string,string){};if s.format=="human"{finish=output.StartSpinner("Resolving workload "+*name+"…")};d,e:=c.Post(ctx,"/v1/workloads/resolve",map[string]any{"name":*name,"type":*typ,"environment":*env,"provider":*provider,"runtime_target":*runtime,"create_if_missing":true},newID());if e!=nil{finish("error","Couldn't resolve workload "+*name);return e};w:=mapValue(d["workload"]);s.cfg.WorkloadID=fmt.Sprint(w["id"]);s.cfg.WorkloadName=*name;s.cfg.Type=*typ;s.cfg.Environment=*env;s.cfg.Provider=*provider;s.cfg.RuntimeTarget=*runtime;if s.org!=""{s.cfg.OrganizationID=s.org};root,e:=detectProjectRoot(ctx,*rootArg);if e!=nil{return e};configPath:=config.ProjectConfigPath(root);if e=config.Save(configPath,s.cfg);e!=nil{return e};if s.format=="human"{verb:="Found";if d["created"]==true{verb="Created"};detail:="";if rev:=str(w["config_revision"]);rev!=""{detail=" · config revision "+rev};finish("success",verb+" `"+*name+"` ("+s.cfg.WorkloadID+")"+detail);output.Step("success","Wrote "+configPath+" (non-secret settings only)");fmt.Println();output.Next(output.NextStep{Command:"nixora deploy --dry-run",Description:"preview what will be uploaded"})}else{return emit(s,d)};return nil
}

func workload(ctx context.Context,args []string,s settings)error{if len(args)==0{return errors.New("usage: nixora workload <list|show|configure|archive|unarchive|delete>")};switch args[0]{case "list":return getAndEmit(ctx,s,"/v1/workloads",nil);case "show":id:=s.cfg.WorkloadID;if len(args)>1{id=args[1]};if id==""{return errors.New("workload ID required; run nixora init")};return getAndEmit(ctx,s,"/v1/workloads/"+id,nil);case "configure":return configureWorkload(ctx,args[1:],s);case "archive":return archiveWorkload(ctx,args[1:],s);case "unarchive":return unarchiveWorkload(ctx,args[1:],s);case "delete":return deleteWorkload(ctx,args[1:],s)};return errors.New("supported workload subcommands: list, show, configure, archive, unarchive, delete")}
func workloadID(args []string,s settings)(string,error){if len(args)>0&&!strings.HasPrefix(args[0],"-"){return args[0],nil};if s.cfg.WorkloadID==""{return "",errors.New("workload ID required; run nixora init")};return s.cfg.WorkloadID,nil}
func configureWorkload(ctx context.Context,args []string,s settings)error{id,e:=workloadID(args,s);if e!=nil{return e};offset:=0;if len(args)>0&&!strings.HasPrefix(args[0],"-"){offset=1};f:=flag.NewFlagSet("workload configure",flag.ContinueOnError);f.SetOutput(io.Discard);name:=f.String("name","","");typ:=f.String("type","","");env:=f.String("environment","","");provider:=f.String("provider","","");runtime:=f.String("runtime-target","","");revision:=f.Int("expected-config-revision",0,"");if e=f.Parse(args[offset:]);e!=nil{return e};body:=map[string]any{};if *name!=""{body["name"]=*name};configChanged:=false;for k,v:=range map[string]*string{"type":typ,"environment":env,"provider":provider,"runtime_target":runtime}{if *v!=""{body[k]=*v;configChanged=true}};if configChanged{if *revision==0{d,e:=getWorkload(ctx,s,id);if e!=nil{return e};*revision=intValue(mapValue(d["workload"])["config_revision"])};body["expected_config_revision"]=*revision};if len(body)==0{return errors.New("provide at least one workload field to update")};c,e:=client(s);if e!=nil{return e};d,e:=c.Do(ctx,http.MethodPatch,"/v1/workloads/"+id,nil,body,map[string]string{"Idempotency-Key":newID()});if e!=nil{return e};return emit(s,d)}
func getWorkload(ctx context.Context,s settings,id string)(map[string]any,error){c,e:=client(s);if e!=nil{return nil,e};return c.Get(ctx,"/v1/workloads/"+id,nil)}
func intValue(v any)int{switch n:=v.(type){case float64:return int(n);case int:return n};return 0}
func deployment(ctx context.Context,args []string,s settings)error{if len(args)==0{return errors.New("usage: nixora deployment <list|show|step>")};switch args[0]{case "list":q:=url.Values{};if s.cfg.WorkloadID!=""{q.Set("workload_id",s.cfg.WorkloadID)};return getAndEmit(ctx,s,"/v1/deployments",q);case "show":if len(args)<2{return errors.New("deployment ID required")};return getAndEmit(ctx,s,"/v1/deployments/"+args[1],nil);case "step":if len(args)<3{return errors.New("usage: nixora deployment step <deployment> <step>")};return getAndEmit(ctx,s,"/v1/deployments/"+args[1]+"/steps/"+args[2],nil)};return errors.New("supported deployment subcommands: list, show, step")}
func explain(ctx context.Context,args []string,s settings)error{if len(args)==0{return errors.New("usage: nixora explain <deployment> [--for-ai]")};id:=args[0];forAI:=false;for _,a:=range args[1:]{if a=="--for-ai"{forAI=true}};c,e:=client(s);if e!=nil{return e};d,e:=c.Get(ctx,"/v1/deployments/"+id,nil);if e!=nil{return e};dep:=mapValue(d["deployment"]);failure:=map[string]any{};if events,ok:=d["events"].([]any);ok{for i:=len(events)-1;i>=0;i--{ev:=mapValue(events[i]);if ev["to_status"]=="failed"{failure=mapValue(ev["payload"]);break}}};if er,ok:=dep["error"].(map[string]any);ok{failure=er};advice:=mapValue(failure["advice"]);ctxMap:=map[string]any{"deployment_id":id,"status":dep["status"],"workload_id":dep["workload_id"],"config_revision":dep["config_revision"],"source_fingerprint":dep["source_fingerprint"],"failed_step":failure["step"],"error_code":failure["code"],"message":failure["message"],"advice":advice,"trace_id":dep["trace_id"]};if forAI{b,_:=json.MarshalIndent(ctxMap,"","  ");text:=output.Scrub("Nixora deployment context\n\n"+string(b)+"\n\nCredentials and source file contents are intentionally omitted.\n");fmt.Print(text);if copyClipboard(text)==nil{output.Notice("success","Copied incident context to the clipboard. Credentials and source contents are omitted.")}else{output.Notice("warning","Clipboard unavailable — the context is printed above.")};return nil};if len(advice)==0{fmt.Fprintln(os.Stderr,"No structured knowledge-base advice is attached.")};if s.format=="human"{for _,k:=range []string{"title","explanation","likely_causes","fix_steps","retry_guidance","support_guidance"}{if v,ok:=advice[k];ok{fmt.Printf("%s: %v\n",k,v)}};fmt.Printf("deployment: %s\nstatus: %v\nerror: %v\ntrace: %v\nNext: nixora logs %s\n",id,dep["status"],failure["code"],dep["trace_id"],id);return nil};return emit(s,map[string]any{"context":ctxMap,"next_commands":[]string{"nixora status "+id,"nixora logs "+id}})}
func explainV2(ctx context.Context,args []string,s settings)error{
	if len(args)==0{return errors.New("usage: nixora explain <deployment> [--for-ai] [--include-logs]")}
	id,forAI,includeLogs:=args[0],false,false
	for _,a:=range args[1:]{if a=="--for-ai"{forAI=true};if a=="--include-logs"{includeLogs=true}}
	c,e:=client(s);if e!=nil{return e};data,e:=c.Get(ctx,"/v1/deployments/"+id,nil);if e!=nil{return e}
	dep:=mapValue(data["deployment"]);snapshot:=mapValue(dep["snapshot"]);failure:=map[string]any{"code":dep["failure_code"]}
	if events,ok:=data["events"].([]any);ok{for i:=len(events)-1;i>=0;i--{ev:=mapValue(events[i]);if ev["to_status"]=="failed"{for k,v:=range mapValue(ev["payload"]){failure[k]=v};break}}}
	if result,ok:=dep["result"].(map[string]any);ok{for k,v:=range result{if failure[k]==nil{failure[k]=v}}}
	for _,stepName:=range []string{"analyzer","planner","builder","client_bundle_secret_scan","release_diff","cloudflare_deployer","health_verifier"}{stepData,err:=c.Get(ctx,"/v1/deployments/"+id+"/steps/"+stepName,nil);if err!=nil{continue};step:=mapValue(stepData["step"]);stepError:=mapValue(step["error"]);if len(stepError)>0{failure["step"]=stepName;for k,v:=range stepError{if failure[k]==nil{failure[k]=v}};if len(mapValue(failure["advice"]))==0{failure["advice"]=stepError["advice"]};break}}
	advice:=mapValue(failure["advice"]);trace:=mapValue(data["_meta"])["trace_id"]
		contextData:=map[string]any{"deployment_id":id,"workload_id":dep["workload_id"],"status":dep["status"],"created_at":dep["created_at"],"updated_at":dep["updated_at"],"config_revision":dep["config_revision"],"provider":snapshot["provider"],"runtime":snapshot["runtime"],"environment":snapshot["environment"],"source_fingerprint":dep["source_fingerprint"],"failed_step":failure["step"],"error_code":failure["code"],"message":api.RedactText(fmt.Sprint(failure["message"])),"advice":advice,"trace_id":trace}
		if includeLogs{q:=url.Values{"limit":{"20"}};if logs,err:=c.Get(ctx,"/v1/deployments/"+id+"/logs",q);err==nil{if rows,ok:=logs["logs"].([]any);ok{safeRows:=make([]any,0,len(rows));for _,row:=range rows{entry:=mapValue(row);if message,ok:=entry["message"].(string);ok{if len(message)>1200{message=message[:1200]+"…"};entry["message"]=api.RedactText(message)};safeRows=append(safeRows,entry)};contextData["recent_logs"]=safeRows}}}
	if forAI{b,_:=json.MarshalIndent(contextData,"","  ");text:=output.Scrub("Nixora deployment context\n\n"+string(b)+"\n\nCredentials and source file contents are intentionally omitted.\n");fmt.Print(text);if copyClipboard(text)==nil{output.Notice("success","Copied incident context to the clipboard. Credentials and source contents are omitted.")}else{output.Notice("warning","Clipboard unavailable — the context is printed above.")};return nil}
	if s.format!="human"{return emit(s,map[string]any{"context":contextData,"next_commands":[]string{"nixora status "+id,"nixora logs "+id}})}
	explainView(id,contextData,advice);return nil
}
func deployCommand(ctx context.Context,args []string,s settings)error{if s.cfg.WorkloadID==""{for _,a:=range args{if a=="--dry-run"{s.cfg.WorkloadID="local-preview";break}}};return deployV2(ctx,args,s)}
func mapValue(v any)map[string]any{m,_:=v.(map[string]any);if m==nil{return map[string]any{}};return m}
func completion(args []string)error{if len(args)==0{return errors.New("usage: nixora completion <bash|zsh|fish|powershell>")};commands:="signup verify-email resend-verification login logout whoami org init workload deploy deployment status logs explain rollback source preflight approval doctor version update completion";switch args[0]{case "bash":fmt.Printf("_nixora() { COMPREPLY=( $(compgen -W '%s' -- \"${COMP_WORDS[COMP_CWORD]}\") ); }\ncomplete -F _nixora nixora\n",commands);case "zsh":fmt.Printf("#compdef nixora\n_arguments '*:command:(%s)'\n",commands);case "fish":for _,c:=range strings.Fields(commands){fmt.Printf("complete -c nixora -f -a '%s'\n",c)};case "powershell":fmt.Println("Register-ArgumentCompleter -CommandName nixora -ScriptBlock { param($wordToComplete) '"+strings.ReplaceAll(commands," ","','")+"' | Where-Object { $_ -like \"$wordToComplete*\" } }");default:return errors.New("supported shells: bash, zsh, fish, powershell")};return nil}

func deploy(ctx context.Context,args []string,s settings)error{f:=flag.NewFlagSet("deploy",flag.ContinueOnError);f.SetOutput(io.Discard);root:=f.String("project-root",".","");dry:=f.Bool("dry-run",false,"");if e:=f.Parse(args);e!=nil{return e};if s.cfg.WorkloadID==""{return errors.New("no workload configured; run nixora init")};bundle,e:=source.Build(*root,nil);if e!=nil{return e};defer os.Remove(bundle.Path);fmt.Fprintln(os.Stderr,source.Explain(bundle.Manifest));if *dry{return nil};c,e:=client(s);if e!=nil{return e};st,e:=os.Stat(bundle.Path);if e!=nil{return e};payload:=map[string]any{"workload_id":s.cfg.WorkloadID,"filename":filepath.Base(bundle.Path),"content_type":"application/gzip","size_bytes":st.Size(),"checksum_sha256":bundle.Manifest.ChecksumSHA256,"project_root":".","manifest":map[string]any{"project_root":".","files_count":bundle.Manifest.FilesCount,"bundle_size_bytes":bundle.Manifest.BundleSizeBytes,"excluded_count":bundle.Manifest.ExcludedCount,"checksum_sha256":bundle.Manifest.ChecksumSHA256,"ignore_sources":bundle.Manifest.IgnoreSources},"cli":map[string]string{"version":"0.1.0","project_root":"."}};created,e:=c.Post(ctx,"/v1/source-bundles",payload,newID());if e!=nil{return e};id:=fmt.Sprint(created["source_bundle_id"]);if e=uploadBundle(ctx,c.BaseURL,id,bundle.Path,s.org);e!=nil{return e};if _,e=c.Post(ctx,"/v1/source-bundles/"+id+"/complete",map[string]any{},newID());e!=nil{return e};var status map[string]any;for i:=0;i<60;i++{status,e=c.Get(ctx,"/v1/source-bundles/"+id,nil);if e!=nil{return e};sb:=mapValue(status["source_bundle"]);stt:=fmt.Sprint(sb["status"]);if stt=="verified"{break};if stt=="rejected"||stt=="quarantined"||stt=="cancelled"{return fmt.Errorf("source verification %s (%v)",stt,sb["failure_code"])};time.Sleep(time.Second)};if mapValue(status["source_bundle"])["status"]!="verified"{return fmt.Errorf("source verification pending; check `nixora source status %s`",id)};if s.cfg.Type=="frontend_app"&&s.cfg.Provider=="cloudflare"{return fmt.Errorf("workload requires preflight; run `nixora preflight %s` before deploying",id)};d,e:=c.Post(ctx,"/v1/deployments",map[string]any{"workload_id":s.cfg.WorkloadID,"source_bundle_id":id,"options":map[string]any{}},newID());if e!=nil{return e};return emit(s,d)}


func rollback(ctx context.Context,args []string,s settings)error{if len(args)<2{return errors.New("usage: nixora rollback <source-deployment> <target-deployment> --reason <text> --confirm")};f:=flag.NewFlagSet("rollback",flag.ContinueOnError);f.SetOutput(io.Discard);reason:=f.String("reason","","");confirm:=f.Bool("confirm",false,"");if e:=f.Parse(args[2:]);e!=nil{return e};if !*confirm{return errors.New("rollback requires --confirm after reviewing source and target")};if *reason==""{return errors.New("rollback requires --reason")};c,e:=client(s);if e!=nil{return e};d,e:=c.Post(ctx,"/v1/deployments/"+args[0]+"/rollback",map[string]any{"target_deployment_id":args[1],"reason":*reason,"confirm":true,"client":map[string]string{"type":"cli","version":"0.1.0"}},newID());if e!=nil{return e};rollbackID:=fmt.Sprint(mapValue(d["rollback"])["id"]);if rollbackID!=""&&rollbackID!="<nil>"{if s.format=="human"{output.Step("success","Rollback "+rollbackID+" accepted · waiting for completion")};if e=stream(ctx,c,"/v1/rollbacks/"+rollbackID+"/stream",false);e!=nil{return e};d,e=c.Get(ctx,"/v1/rollbacks/"+rollbackID,nil);if e!=nil{return e}};return emit(s,d)}
func sourceStatus(ctx context.Context,args []string,s settings)error{if len(args)<2||args[0]!="status"{return errors.New("usage: nixora source status <bundle-id>")};return getAndEmit(ctx,s,"/v1/source-bundles/"+args[1],nil)}
func preflight(ctx context.Context,args []string,s settings)error{
	if len(args)<1{return errors.New("usage: nixora preflight <source-bundle-id>")}
	c,e:=client(s);if e!=nil{return e}
	d,e:=c.Post(ctx,"/v1/preflights",map[string]any{"workload_id":s.cfg.WorkloadID,"source_bundle_id":args[0],"options":map[string]any{}},"");if e!=nil{return e}
	id:=fmt.Sprint(mapValue(d["preflight"])["id"]);if id==""||id=="<nil>"{return emit(s,d)}
	finish:=output.StartSpinner("Running deployment preflight")
	completed:=false
	defer func(){if !completed{finish("warning","Preflight stopped before a final result.")}}()
	q:=url.Values{"source_bundle_id":{args[0]}};var latest map[string]any
	for i:=0;i<120;i++{latest,e=c.Get(ctx,"/v1/preflights/"+id,q);if e!=nil{return e};p:=mapValue(latest["preflight"]);status:=fmt.Sprint(p["status"]);if status=="succeeded"||status=="failed"||status=="stale"{break};select{case <-ctx.Done():return ctx.Err();case <-time.After(time.Second):}}
	if e=emit(s,latest);e!=nil{return e}
	p:=mapValue(latest["preflight"]);report:=mapValue(p["report"])
	if report["status"]=="blocking"{completed=true;finish("error","Preflight found blocking checks.");return &ExitError{5,fmt.Sprintf("preflight %s found blocking checks",id)}}
	if p["status"]!="succeeded"{completed=true;finish("warning","Preflight is not ready yet.");return fmt.Errorf("preflight %s is still %v; check it again before deployment",id,p["status"])}
	completed=true;finish("success","Preflight passed");return nil
}
func approval(ctx context.Context,args []string,s settings)error{if len(args)<2{return errors.New("usage: nixora approval list <deployment> | nixora approval decide <deployment> --approve|--reject --confirm [--reason text]")};c,e:=client(s);if e!=nil{return e};switch args[0]{case "list":return getAndEmit(ctx,s,"/v1/deployments/"+args[1]+"/approvals",nil);case "decide":f:=flag.NewFlagSet("approval decide",flag.ContinueOnError);f.SetOutput(io.Discard);approve:=f.Bool("approve",false,"");reject:=f.Bool("reject",false,"");confirm:=f.Bool("confirm",false,"");reason:=f.String("reason","","");if e=f.Parse(args[2:]);e!=nil{return e};if *approve==*reject{return errors.New("choose exactly one of --approve or --reject")};if !*confirm{return errors.New("approval decision requires --confirm after reviewing the request")};if *reject&&*reason==""{return errors.New("--reason is required when rejecting")};decision:="approve";if *reject{decision="reject"};d,e:=c.Post(ctx,"/v1/deployments/"+args[1]+"/approvals",map[string]any{"decision":decision,"reason":*reason},newID());if e!=nil{return e};return emit(s,d);default:return errors.New("usage: nixora approval list <deployment> | nixora approval decide <deployment>")}}
func doctor(ctx context.Context,s settings)error{
	m:=map[string]any{"config_schema":s.cfg.SchemaVersion,"config_valid":true}
	finish:=func(string,string){};if s.format=="human"{finish=output.StartSpinner("Checking the Nixora gateway…")}
	gateway:=check{label:"Gateway reachable"}
	req,e:=http.NewRequestWithContext(ctx,http.MethodGet,strings.TrimRight(s.cfg.APIURL,"/")+"/v1/readyz",nil)
	if e==nil{var r *http.Response;r,e=(&http.Client{Timeout:10*time.Second}).Do(req);if e==nil{r.Body.Close();m["api_reachable"]=r.StatusCode==200;m["api_status"]=r.Status;gateway.ok=r.StatusCode==200;if !gateway.ok{gateway.label="Gateway not ready";gateway.detail=r.Status}}}
	if e!=nil{e=api.NetworkError(e);m["api_reachable"]=false;m["api_error"]=e.Error();gateway.label="Gateway unreachable";gateway.detail=strings.Trim(strings.TrimPrefix(e.Error(),"can't reach the Nixora gateway "),"()")}
	finish("","")
	creds,e:=auth.Get();m["credential_store_available"]=e==nil;if e!=nil{m["auth_state"]="not_logged_in"}
	if s.format!="human"{return emit(s,m)}
	signedIn:=check{ok:e==nil,label:"Signed in",detail:"session in "+credentialStoreName()}
	if e!=nil{signedIn=check{warn:true,label:"Not signed in",detail:"run nixora login"}}else if creds.OrganizationID!=""{signedIn.detail+=" · org "+creds.OrganizationID}
	project:=check{ok:true,label:"Config",detail:fmt.Sprintf("%s · schema %d",s.configFile,s.cfg.SchemaVersion)}
	workloadCheck:=check{ok:true,label:"Workload",detail:firstStr(s.cfg.WorkloadName,s.cfg.WorkloadID)}
	if s.cfg.WorkloadID==""{workloadCheck=check{warn:true,label:"No workload configured",detail:"run nixora init in your project"}}
	doctorView([]check{{ok:true,label:"nixora "+Version,detail:runtime.GOOS+"/"+runtime.GOARCH},gateway,signedIn,project,workloadCheck})
	return nil
}
