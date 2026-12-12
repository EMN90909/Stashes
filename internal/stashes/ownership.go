package stashes

import (
  "fmt"
  "strings"
  "time"
)

func (s *Store) UserPackages(authID string) []*Package {
  s.mu.RLock(); defer s.mu.RUnlock()
  out:=make([]*Package,0)
  for _,p:=range s.packages { if p.OwnerAuthID==authID { cp:=*p; out=append(out,&cp) } }
  return out
}

func (s *Store) UpdatePackageMetadata(authID, ns, name, newName, description, version string) (*Package,error) {
  s.mu.Lock(); defer s.mu.Unlock()
  key:=ns+"/"+name; p,ok:=s.packages[key]; if !ok || p.OwnerAuthID!=authID { return nil,fmt.Errorf("package not found or not owned by this account") }
  if strings.TrimSpace(newName)!="" && newName!=name {return nil,ErrImmutableRelease}
  if strings.TrimSpace(version)!="" && version!=p.LatestVersion {return nil,ErrImmutableRelease}
  cp0:=*p;p=&cp0
  if strings.TrimSpace(description)!="" {p.Description=strings.TrimSpace(description)}
  p.UpdatedAt=nowUTC()
  if s.neonDB!=nil {if err:=s.updateNeonMetadata(authID,ns,name,p);err!=nil{return nil,err}}
  s.packages[key]=p; if s.neonDB==nil {if err:=s.saveLocked();err!=nil{return nil,err}}
  cp:=*p; return &cp,nil
}
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
