package volume

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

var (
	curVol     = -1
	curVolLock sync.Mutex
)

func SetVolume(volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	// several goroutines call this; the check and the shell call are held
	// together so concurrent changes cannot interleave
	curVolLock.Lock()
	defer curVolLock.Unlock()
	if curVol != volume {
		curVol = volume
		// get current script's directory
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		path := filepath.Dir(exe)
		log.Printf("Setting volume to: %d%%\n", volume)
		return exec.Command(path+"/volume.sh", strconv.Itoa(volume)).Run()
	}
	return nil
}
