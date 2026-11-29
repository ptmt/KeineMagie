package main

import (
 "bytes"
 "fmt"
 "net/http/httptest"
 "os"
 "path/filepath"
 "syscall"
 "testing"
 "time"
)

func TestCoachCameraLockedForeignStoreDoesNotDelayHealthyOwner(t *testing.T) {
 f := newAssessmentFixture(t)
 foreign := f.cfg.coachStore("locked-foreign")
 if err := foreign.transaction(true, func(*coachData) error { return nil }); err != nil { t.Fatal(err) }
 lock, err := os.OpenFile(foreign.lock.path+".lock", os.O_RDWR, 0600)
 if err != nil { t.Fatal(err) }; defer lock.Close()
 if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil { t.Fatal(err) }
 defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
 done := make(chan int, 1)
 go func() {
  r := httptest.NewRequest("GET", "/v1/learning/coach", nil)
  r.Header.Set("Authorization", "Bearer "+f.token)
  w := httptest.NewRecorder(); f.h.ServeHTTP(w,r); done <- w.Code
 }()
 select {
 case code := <-done: if code != 200 { t.Fatal(code) }
 case <-time.After(time.Second):
  syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
  <-done
  t.Fatal("healthy owner waited for a foreign store lock")
 }
}

func TestCoachCameraForeignSweepMakesBoundedProgress(t *testing.T) {
 f := newAssessmentFixture(t)
 var paths []string
 for i:=0;i<5;i++ {
  s:=f.cfg.coachStore(fmt.Sprintf("abandoned-%d",i))
  if err:=s.transaction(true,func(d *coachData) error {
   d.Turns=append(d.Turns,coachTurn{ID:"expired",State:"failed",Image:&coachImage{Data:"expired-private",Expires:time.Now().Add(-time.Hour)}});return nil
  });err!=nil {t.Fatal(err)}
  paths=append(paths,s.lock.path)
 }
 remaining:=func() int { n:=0;for _,p:=range paths {b,err:=os.ReadFile(p);if err!=nil {t.Fatal(err)};if bytes.Contains(b,[]byte("expired-private")){n++}};return n }
 if err:=f.cfg.sweepPrivateCoachImages(f.owner);err!=nil {t.Fatal(err)}
 if remaining()==0 {t.Fatal("one healthy request scanned every foreign conversation")}
 entries,err:=os.ReadDir(filepath.Dir(paths[0]));if err!=nil {t.Fatal(err)}
 for range len(entries)*2 {if err:=f.cfg.sweepPrivateCoachImages(f.owner);err!=nil {t.Fatal(err)}}
 if remaining()!=0 {t.Fatal("bounded maintenance did not eventually reclaim foreign pixels")}
}
