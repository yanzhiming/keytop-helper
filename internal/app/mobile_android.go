//go:build android

package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
	_ "time/tzdata"
)

var mobileHost struct {
	sync.Mutex
	service *Service
	result  string
	unlock  func()
}

// StartMobile is idempotent across Activity recreation within one process.
func StartMobile(root, timezone string) (string, error) {
	mobileHost.Lock()
	defer mobileHost.Unlock()
	if mobileHost.service != nil {
		return mobileHost.result, nil
	}
	if zone, err := time.LoadLocation(timezone); err == nil {
		time.Local = zone
	}
	if err := os.MkdirAll(filepath.Join(root, "data", "logs"), 0700); err != nil {
		return "", err
	}
	unlock, err := lockRoot(root)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(filepath.Join(root, "data", "logs", time.Now().Format("20060102")+".go.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		unlock()
		return "", err
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		file.Close()
		unlock()
		return "", err
	}
	service := newService(root, log.New(file, "", log.LstdFlags))
	service.mobileToken = hex.EncodeToString(secret[:])
	if err = service.Start(0); err != nil {
		file.Close()
		unlock()
		return "", err
	}
	data, _ := json.Marshal(M{"url": service.snapshot().URL, "token": service.mobileToken, "version": version})
	mobileHost.service, mobileHost.result, mobileHost.unlock = service, string(data), unlock
	// The Android process owns the server, log and lock. They survive Activity
	// recreation; SQLite recovers durable intents if Android kills the process.
	return mobileHost.result, nil
}
