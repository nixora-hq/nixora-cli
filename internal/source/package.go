package source

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Manifest struct { ProjectRoot string `json:"project_root"`; FilesCount int `json:"files_count"`; BundleSizeBytes int64 `json:"bundle_size_bytes"`; ExcludedCount int `json:"excluded_count"`; ChecksumSHA256 string `json:"checksum_sha256"`; IgnoreSources []string `json:"ignore_sources"`; Warnings []string `json:"warnings,omitempty"` }
type Bundle struct { Path string; Manifest Manifest }

var defaults=[]string{".git","node_modules",".venv","venv","env","__pycache__",".pytest_cache",".mypy_cache",".ruff_cache",".cache","dist","build","coverage",".next/cache",".nuxt",".DS_Store","*.log","*.tmp",".env",".env.*",".aws",".ssh",".kube",".docker",".azure",".config/gcloud","credentials","credentials.*",".npmrc",".pypirc",".netrc",".git-credentials","id_rsa","id_ed25519","*.pem","*.key","*.p12","*.pfx",".vscode",".idea","*.swp","*.swo"}

func Build(root string, extra []string) (Bundle,error) {
	abs,err:=filepath.Abs(root);if err!=nil{return Bundle{},err}
	patterns:=append([]string{},defaults...); sources:=[]string{"nixora_defaults"}
	for _,name:=range []string{".gitignore",".dockerignore",".nixoraignore"} { p:=filepath.Join(abs,name); b,e:=os.ReadFile(p);if e==nil {sources=append(sources,name);for _,line:=range strings.Split(string(b),"\n"){line=strings.TrimSpace(line);if line!=""&&!strings.HasPrefix(line,"#"){patterns=append(patterns,line)}}} }
	patterns=append(patterns,extra...)
	f,err:=os.CreateTemp("","nixora-source-*.tar.gz");if err!=nil{return Bundle{},err}; name:=f.Name(); ok:=false;defer func(){f.Close();if !ok{os.Remove(name)}}()
	hash:=sha256.New();mw:=io.MultiWriter(f,hash);gz:=gzip.NewWriter(mw);tw:=tar.NewWriter(gz)
	count,excluded:=0,0;warnings:=[]string{};seen:=map[string]string{}
	err=filepath.WalkDir(abs,func(path string,d os.DirEntry,e error)error{
		if e!=nil{return e};if path==abs{return nil};rel,e:=filepath.Rel(abs,path);if e!=nil{return e};if !filepath.IsLocal(rel){return fmt.Errorf("unsafe project path: %s",rel)};rel=filepath.ToSlash(rel);folded:=strings.ToLower(rel);if previous,ok:=seen[folded];ok&&previous!=rel{return fmt.Errorf("case-insensitive path collision: %s and %s",previous,rel)};seen[folded]=rel
		if skip(rel,patterns) {excluded++;base:=strings.ToLower(filepath.Base(rel));if (base==".env"||strings.HasPrefix(base,".env."))&&len(warnings)<10{warnings=append(warnings,"excluded environment file: "+rel)};if d.IsDir(){return filepath.SkipDir};return nil}
		info,e:=d.Info();if e!=nil{return e};if info.Mode()&os.ModeSymlink!=0 {excluded++;return nil};if !info.Mode().IsRegular()&&!info.IsDir(){excluded++;return nil};if info.Mode().IsRegular()&&info.Size()>25<<20&&len(warnings)<10{warnings=append(warnings,fmt.Sprintf("large file included (%d bytes): %s",info.Size(),rel))}
		hdr,e:=tar.FileInfoHeader(info,"");if e!=nil{return e};hdr.Name=rel;hdr.Mode=int64(info.Mode().Perm()&0755)
		// Stable archive metadata makes identical trees produce identical bytes.
		hdr.ModTime=time.Unix(0,0);hdr.AccessTime=time.Time{};hdr.ChangeTime=time.Time{};hdr.Uid=0;hdr.Gid=0;hdr.Uname="";hdr.Gname=""
		if e=tw.WriteHeader(hdr);e!=nil{return e};if info.Mode().IsRegular(){src,e:=os.Open(path);if e!=nil{return e};_,e=io.Copy(tw,src);src.Close();if e!=nil{return e};count++};return nil
	})
	if err!=nil{return Bundle{},err};if err=tw.Close();err!=nil{return Bundle{},err};if err=gz.Close();err!=nil{return Bundle{},err};if err=f.Close();err!=nil{return Bundle{},err}
	st,err:=os.Stat(name);if err!=nil{return Bundle{},err};if count==0{return Bundle{},fmt.Errorf("no regular project files found under %s",abs)};if st.Size()>100<<20{return Bundle{},fmt.Errorf("bundle size %d exceeds the gateway maximum of 104857600 bytes; add exclusions to .nixoraignore",st.Size())}
	m:=Manifest{ProjectRoot:".",FilesCount:count,BundleSizeBytes:st.Size(),ExcludedCount:excluded,ChecksumSHA256:hex.EncodeToString(hash.Sum(nil)),IgnoreSources:sources,Warnings:warnings}
	ok=true;return Bundle{Path:name,Manifest:m},nil
}

func skip(rel string,patterns []string)bool {
	if protected(rel){return true}
	excluded:=false
	for _,raw:=range patterns {raw=strings.TrimSpace(raw);negate:=strings.HasPrefix(raw,"!");p:=strings.TrimPrefix(raw,"!");p=strings.TrimPrefix(p,"/");if p==""{continue};if strings.HasSuffix(p,"/"){p=strings.TrimSuffix(p,"/")}
		matched,_:=filepath.Match(filepath.FromSlash(p),filepath.FromSlash(rel));matched=matched||rel==p||strings.HasPrefix(rel,p+"/")
		if !strings.Contains(p,"/") {for _,part:=range strings.Split(rel,"/"){x,_:=filepath.Match(p,part);matched=matched||x}}
		if matched{excluded=!negate}
	}
	return excluded
}

func protected(rel string)bool{base:=strings.ToLower(filepath.Base(rel));clean:=filepath.ToSlash(strings.ToLower(rel));return base==".env"||strings.HasPrefix(base,".env.")||base=="credentials"||strings.HasPrefix(base,"credentials.")||strings.HasPrefix(base,"id_rsa")||strings.HasPrefix(base,"id_ed25519")||strings.HasSuffix(base,".pem")||strings.HasSuffix(base,".key")||strings.HasSuffix(base,".p12")||strings.HasSuffix(base,".pfx")||base==".npmrc"||base==".pypirc"||base==".netrc"||base==".git-credentials"||clean==".aws"||strings.HasPrefix(clean,".aws/")||clean==".ssh"||strings.HasPrefix(clean,".ssh/")||clean==".kube"||strings.HasPrefix(clean,".kube/")||clean==".docker"||strings.HasPrefix(clean,".docker/")||clean==".azure"||strings.HasPrefix(clean,".azure/")||clean==".config/gcloud"||strings.HasPrefix(clean,".config/gcloud/")}

func Explain(m Manifest)string{return fmt.Sprintf("Included %d files, excluded %d. Bundle size: %d bytes. SHA-256: %s. Ignore sources: %s",m.FilesCount,m.ExcludedCount,m.BundleSizeBytes,m.ChecksumSHA256,strings.Join(m.IgnoreSources,", "))}
