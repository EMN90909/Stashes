package stashes

import (
	"database/sql"
 "errors"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func openNeonDatabase() *sql.DB {
	dsn := firstNonEmpty(os.Getenv("NEONBASE_DATABASE_URL"), os.Getenv("DATABASE_URL"))
	if dsn == "" || !strings.HasPrefix(dsn, "postgres") {
		return nil
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil || db.Ping() != nil {
		if db != nil { _ = db.Close() }
		return nil
	}
	return db
}

func (s *Store) fetchNeonCatalogSQL() {
	if s.neonDB == nil { return }
	rows, err := s.neonDB.Query(`
		select p.namespace,p.name,p.license,p.description,p.category,p.repository_url,p.provider,p.owner_github_id,
		       p.owner_auth_id,p.owner_email,p.created_at::text,p.updated_at::text,
		       r.version,r.archive_key,r.archive_integrity,r.entry,r.bytes,r.files,r.yanked,r.published_at::text
		from stashes_packages p
		left join stashes_releases r on r.namespace=p.namespace and r.name=p.name
		order by p.namespace,p.name,r.published_at desc`)
	if err != nil { return }
	defer rows.Close()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.packages = make(map[string]*Package)
	for rows.Next() {
		var namespace, name, license, description, category, repository, provider, owner, created, updated string
		var ownerAuthID, ownerEmail sql.NullString
		var version, archiveKey, integrity, entry, published sql.NullString
		var bytes sql.NullInt64
		var files sql.NullInt64
		var yanked sql.NullBool
		if err := rows.Scan(&namespace,&name,&license,&description,&category,&repository,&provider,&owner,&ownerAuthID,&ownerEmail,&created,&updated,
			&version,&archiveKey,&integrity,&entry,&bytes,&files,&yanked,&published); err != nil { continue }
		key := namespace + "/" + name
		pkg := s.packages[key]
		if pkg == nil {
			pkg = &Package{Namespace:namespace,Name:name,License:license,Description:description,Category:category,
				RepositoryURL:repository,Provider:provider,OwnerGitHub:owner,OwnerAuthID:ownerAuthID.String,OwnerEmail:ownerEmail.String,CreatedAt:created,UpdatedAt:updated}
			s.packages[key] = pkg
		}
		if version.Valid {
			pkg.Releases = append(pkg.Releases, Release{Namespace:namespace,Name:name,Version:version.String,
				ArchiveKey:archiveKey.String,ArchiveIntegrity:integrity.String,Entry:entry.String,Bytes:bytes.Int64,
				Files:int(files.Int64),Yanked:yanked.Bool,PublishedAt:published.String})
		}
		pkg.LatestVersion = pickLatestVersion(pkg.Releases)
	}
}

func (s *Store) publishNeonSQL(in PublishInput, archiveKey string) error {
 if s.neonDB==nil{return errors.New("database unavailable")}
 tx,err:=s.neonDB.Begin();if err!=nil{return err};defer tx.Rollback()
 _,err=tx.Exec(`insert into stashes_packages(namespace,name,license,description,category,repository_url,provider,owner_github_id,owner_auth_id,owner_email)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) on conflict(namespace,name) do nothing`,in.Namespace,in.Name,in.License,in.Description,firstNonEmpty(in.Category,"Libraries"),in.RepositoryURL,in.Provider,in.Actor,in.OwnerAuthID,in.OwnerEmail)
 if err!=nil{return err}
 var owner sql.NullString
 if err=tx.QueryRow(`select owner_auth_id from stashes_packages where namespace=$1 and name=$2 for update`,in.Namespace,in.Name).Scan(&owner);err!=nil{return err}
 if owner.String!=""&&owner.String!=in.OwnerAuthID&&!(in.OwnerAuthID=="publisher:noqeri"&&in.Namespace=="noqeri"){return ErrPackageOwner}
 result,err:=tx.Exec(`insert into stashes_releases(namespace,name,version,archive_key,archive_integrity,entry,bytes,files)
 values($1,$2,$3,$4,$5,$6,$7,$8) on conflict(namespace,name,version) do nothing`,in.Namespace,in.Name,in.Version,archiveKey,in.Pack.Integrity,in.Pack.Entry,in.Pack.Bytes,in.Pack.Files)
 if err!=nil{return err}
 affected,err:=result.RowsAffected();if err!=nil{return err};if affected!=1{return ErrImmutableRelease}
 _,err=tx.Exec(`insert into stashes_release_objects(namespace,name,version,archive_bytes) values($1,$2,$3,$4)`,in.Namespace,in.Name,in.Version,in.Pack.Archive);if err!=nil{return err}
 _,err=tx.Exec(`insert into stashes_publication_events(namespace,name,version,archive_integrity,provider,actor) values($1,$2,$3,$4,$5,$6)`,in.Namespace,in.Name,in.Version,in.Pack.Integrity,in.Provider,in.Actor);if err!=nil{return err}
 return tx.Commit()
}

func (s *Store) readNeonBlob(ns, name, version string) ([]byte, error) {
	if s.neonDB == nil { return nil, os.ErrNotExist }
	var data []byte
	err := s.neonDB.QueryRow(`
		select o.archive_bytes from stashes_release_objects o
		join stashes_releases r using(namespace,name,version)
		where o.namespace=$1 and o.name=$2 and o.version=$3 and not r.yanked`,
		ns,name,version).Scan(&data)
	return data, err
}


func (s *Store) updateNeonMetadata(authID,ns,oldName string,p *Package) error {
 if s.neonDB==nil{return nil}
 result,err:=s.neonDB.Exec(`update stashes_packages set description=$1,updated_at=now() where namespace=$2 and name=$3 and owner_auth_id=$4`,p.Description,ns,oldName,authID)
 if err!=nil{return err};rows,err:=result.RowsAffected();if err!=nil{return err};if rows!=1{return ErrPackageOwner};return nil
}
