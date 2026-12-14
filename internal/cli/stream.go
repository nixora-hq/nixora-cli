package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nixora-hq/nixora-cli/internal/api"
	"github.com/nixora-hq/nixora-cli/internal/auth"
	"github.com/nixora-hq/nixora-cli/internal/output"
)

func stream(ctx context.Context,c *api.Client,path string,logs bool,initialCursor ...string)error{
	creds,err:=auth.Get();if err!=nil{return err};deploymentID:=streamDeploymentID(path);if terminalStatus(ctx,c,deploymentID){return nil};cursor:="";if len(initialCursor)>0{cursor=initialCursor[0]}else if logs{cursor="log-0"}else if deploymentID!=""{if d,e:=c.Get(ctx,"/v1/deployments/"+deploymentID,nil);e==nil{if rows,ok:=d["events"].([]any);ok&&len(rows)>0{cursor=fmt.Sprint(mapValue(rows[len(rows)-1])["sequence"])}}}else if strings.Contains(path,"/rollbacks/"){cursor="1"};delay:=time.Second
	for {req,e:=http.NewRequestWithContext(ctx,http.MethodGet,c.BaseURL+path,nil);if e!=nil{return e};req.Header.Set("Accept","text/event-stream");req.Header.Set("Authorization","Bearer "+creds.AccessToken);if cursor!=""{req.Header.Set("Last-Event-ID",cursor)}
		resp,e:=(&http.Client{}).Do(req);if e!=nil{if ctx.Err()!=nil{return ctx.Err()};output.Notice("retry","Stream disconnected — reconnecting in "+delay.String());time.Sleep(delay);if delay<30*time.Second{delay*=2};continue};if resp.StatusCode==401&&c.Auth!=nil{resp.Body.Close();if c.Auth.Refresh(ctx)==nil{creds,_=auth.Get();continue}};if resp.StatusCode==410{resp.Body.Close();cursor="";if terminalStatus(ctx,c,deploymentID){return nil};continue};if resp.StatusCode<200||resp.StatusCode>=300{b,_:=io.ReadAll(io.LimitReader(resp.Body,1<<20));resp.Body.Close();return fmt.Errorf("event stream failed: %s",strings.TrimSpace(string(b)))}
		delay=time.Second;scanner:=bufio.NewScanner(resp.Body);scanner.Buffer(make([]byte,4096),2<<20);id,event:="","";var data strings.Builder
		for scanner.Scan(){line:=scanner.Text();if line==""{if data.Len()>0{payload:=strings.TrimSpace(data.String());duplicate:=id!=""&&id==cursor;if id!=""&&!duplicate{cursor=id};done:=false;if !duplicate{done=renderSSE(deploymentID,event,payload,logs)};data.Reset();id="";event="";if done{resp.Body.Close();return nil}};continue};if strings.HasPrefix(line,":"){continue};k,v,ok:=strings.Cut(line,":");if !ok{continue};v=strings.TrimPrefix(v," ");switch k{case "id":id=v;case "event":event=v;case "data":if data.Len()>0{data.WriteByte('\n')};data.WriteString(v)}}
		streamErr:=scanner.Err();resp.Body.Close();if ctx.Err()!=nil{return ctx.Err()};if terminalStatus(ctx,c,deploymentID){return nil};if streamErr!=nil{time.Sleep(delay);if delay<30*time.Second{delay*=2}}
	}
}

func streamDeploymentID(path string)string{parts:=strings.Split(strings.Trim(path,"/"),"/");if len(parts)>=3&&parts[0]=="v1"&&parts[1]=="deployments"{return parts[2]};return ""}
func terminalStatus(ctx context.Context,c *api.Client,id string)bool{if id==""{return false};d,e:=c.Get(ctx,"/v1/deployments/"+id,nil);if e!=nil{return false};status:=fmt.Sprint(mapValue(d["deployment"])["status"]);return status=="succeeded"||status=="failed"||status=="cancelled"}

// renderSSE prints one live event as a row of the 06.05 event table.
func renderSSE(id,event,raw string,logs bool)bool{
	m:=map[string]any{};_ = json.Unmarshal([]byte(raw),&m)
	if logs{output.LogLine(fmt.Sprint(m["timestamp"]),fmt.Sprint(m["level"]),fmt.Sprint(m["message"]));return false}
	payload:=mapValue(m["payload"])
	ts:=firstStr(m["created_at"],m["timestamp"],m["occurred_at"])
	status:=str(m["to_status"])
	message:=api.RedactText(firstStr(m["message"],payload["message"]))
	if status!=""{
		step:=firstStr(m["step"],payload["step"],status)
		output.EventLine(ts,step,status,message)
		return output.IsTerminalStatus(status)
	}
	if id!=""{output.EventLine(ts,firstStr(m["step"],payload["step"],event),firstStr(m["status"],payload["status"],"running"),firstStr(message,event))}
	return false
}
