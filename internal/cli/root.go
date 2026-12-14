package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func detectProjectRoot(ctx context.Context, explicit string)(string,error){
	if explicit!=""{return filepath.Abs(explicit)}
	cwd,err:=os.Getwd();if err!=nil{return "",err}
	for d:=cwd;;d=filepath.Dir(d){for _,name:=range []string{"nixora.yaml","nixora.yml","nixora.json"}{if _,e:=os.Stat(filepath.Join(d,name));e==nil{return d,nil}};parent:=filepath.Dir(d);if parent==d{break}}
	if git,err:=exec.LookPath("git");err==nil{if b,e:=exec.CommandContext(ctx,git,"rev-parse","--show-toplevel").Output();e==nil{root:=strings.TrimSpace(string(b));if root!=""{return filepath.Abs(root)}}}
	markers:=[]string{"package.json","pyproject.toml","requirements.txt","go.mod","Cargo.toml","Dockerfile"}
	for d:=cwd;;d=filepath.Dir(d){for _,name:=range markers{if _,e:=os.Stat(filepath.Join(d,name));e==nil{return d,nil}};parent:=filepath.Dir(d);if parent==d{break}}
	return cwd,nil
}
