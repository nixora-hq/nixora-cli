package cli

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

func copyClipboard(text string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows": c = exec.Command("clip")
	case "darwin": c = exec.Command("pbcopy")
	default:
		if _,err:=exec.LookPath("wl-copy");err==nil { c=exec.Command("wl-copy") } else if _,err=exec.LookPath("xclip");err==nil { c=exec.Command("xclip","-selection","clipboard") } else { return errors.New("no clipboard utility found") }
	}
	c.Stdin=strings.NewReader(text)
	return c.Run()
}
