package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var mediaRoot string
var mediaLimit, accountLimit, totalLimit int64
var uploadBusy = make(chan struct{}, 4)
var uploadWindow struct {
	sync.Mutex
	since time.Time
	count int
}
var blobKey = regexp.MustCompile("^[0-9a-f]{64}$")
var errMediaQuota = errors.New("storage quota")
var errMediaRate = errors.New("storage rate")

func initStorage() error {
	dir := os.Getenv("DIALOG_STORAGE_DIR")
	if dir == "" {
		dir = "dialog-private"
	} else if !filepath.IsAbs(dir) {
		return errors.New("absolute DIALOG_STORAGE_DIR required")
	}
	var e error
	mediaRoot, e = filepath.Abs(dir)
	if e != nil {
		return e
	}
	if static := os.Getenv("STATIC_DIR"); static != "" {
		site, err := filepath.EvalSymlinks(static)
		if err != nil {
			return err
		}
		site, err = filepath.Abs(site)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(site, mediaRoot)
		if err != nil || !(rel == ".." || strings.HasPrefix(rel, "../")) {
			return errors.New("storage must be outside static assets")
		}
	}
	if e = os.MkdirAll(mediaRoot, 0700); e != nil {
		return e
	}
	real, e := filepath.EvalSymlinks(mediaRoot)
	if e != nil || real != mediaRoot {
		return errors.New("storage cannot be a symlink")
	}
	st, e := os.Stat(real)
	if e != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return errors.New("private storage directory required")
	}
	for _, p := range []struct {
		name     string
		def, max int64
		out      *int64
	}{{"DIALOG_FILE_MIB", 25, 100, &mediaLimit}, {"DIALOG_QUOTA_MIB", 250, 1048576, &accountLimit}, {"DIALOG_TOTAL_MIB", 2048, 1048576, &totalLimit}} {
		n := p.def
		if raw := os.Getenv(p.name); raw != "" {
			n, e = strconv.ParseInt(raw, 10, 64)
			if e != nil || n < 1 || n > p.max {
				return fmt.Errorf("invalid %s", p.name)
			}
		}
		*p.out = n << 20
	}
	return nil
}

type upload struct {
	name, mime, key string
	voice           bool
	data            []byte
}

func sniffAttachment(name string, b []byte, avatar, voice bool) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(b) == 0 || !utf8.ValidString(name) || len(name) > 180 || strings.TrimSpace(name) != name || strings.ContainsAny(name, "/\\:*?\"<>|") || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) != -1 {
		return ""
	}
	if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" {
		if voice {
			return ""
		}
		cfg, typ, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || !(ext == "."+typ || ext == ".jpg" && typ == "jpeg") {
			return ""
		}
		if typ == "gif" {
			if !validGIF(b) {
				return ""
			}
		} else if _, _, e = image.Decode(bytes.NewReader(b)); e != nil {
			return ""
		}
		return "image/" + typ
	}
	if avatar {
		return ""
	}
	header := b[:min(len(b), 65536)]
	if ext == ".webm" && bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) && bytes.Contains(header, []byte("webm")) && bytes.Contains(header, []byte("A_OPUS")) && bytes.Contains(header, []byte("OpusHead")) {
		return "audio/webm"
	}
	if ext == ".ogg" && bytes.HasPrefix(b, []byte("OggS\x00")) && bytes.Contains(header, []byte("OpusHead")) {
		return "audio/ogg"
	}
	if voice {
		return ""
	}
	switch ext {
	case ".txt":
		if utf8.Valid(b) && !bytes.ContainsRune(b, 0) && strings.HasPrefix(http.DetectContentType(b), "text/plain") {
			return "text/plain"
		}
	case ".pdf":
		if bytes.HasPrefix(b, []byte("%PDF-")) && bytes.Contains(b[max(0, len(b)-2048):], []byte("%%EOF")) {
			return "application/pdf"
		}
	case ".wav":
		if http.DetectContentType(b) == "audio/wave" && len(b) >= 44 {
			return "audio/wav"
		}
	case ".mp3":
		if http.DetectContentType(b) == "audio/mpeg" && len(b) > 16 {
			return "audio/mpeg"
		}
	}
	return ""
}
func receiveFile(w http.ResponseWriter, r *http.Request, avatar bool) (*upload, bool) {
	select {
	case uploadBusy <- struct{}{}:
		defer func() { <-uploadBusy }()
	default:
		fail(w, 429, "Слишком много загрузок")
		return nil, false
	}
	uploadWindow.Lock()
	if time.Since(uploadWindow.since) >= time.Minute {
		uploadWindow.since = time.Now()
		uploadWindow.count = 0
	}
	uploadWindow.count++
	n := uploadWindow.count
	uploadWindow.Unlock()
	if n > 60 {
		fail(w, 429, "Повторите загрузку через минуту")
		return nil, false
	}
	limit := mediaLimit
	if avatar {
		limit = min(limit, 5<<20)
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+(128<<10))
	mr, e := r.MultipartReader()
	if e != nil {
		fail(w, 400, "Нужна форма с файлом")
		return nil, false
	}
	u := new(upload)
	fields := url.Values{}
	for i := 0; ; i++ {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || i >= 12 {
			fail(w, 400, "Неверная форма загрузки")
			return nil, false
		}
		field := part.FormName()
		if field == "file" && part.FileName() != "" && u.data == nil {
			u.name = part.FileName()
			u.data, err = io.ReadAll(io.LimitReader(part, limit+1))
			if err != nil || int64(len(u.data)) > limit {
				fail(w, 413, "Превышен размер файла")
				return nil, false
			}
		} else if field != "" && field != "file" && part.FileName() == "" && !fields.Has(field) {
			val, err := io.ReadAll(io.LimitReader(part, 16385))
			if err != nil || len(val) > 16384 {
				fail(w, 400, "Неверное поле формы")
				return nil, false
			}
			fields.Set(field, string(val))
		} else {
			fail(w, 400, "Ожидается один файл")
			return nil, false
		}
	}
	r.PostForm = fields
	r.Form = fields
	u.voice = fields.Get("voice") == "true" || fields.Get("voice") == "1"
	u.mime = sniffAttachment(u.name, u.data, avatar, u.voice)
	if u.mime == "" {
		fail(w, 415, "Формат, имя или содержимое файла не поддерживаются")
		return nil, false
	}
	return u, true
}
func (u *upload) discard() {
	if u != nil && u.key != "" {
		_ = os.Remove(filepath.Join(mediaRoot, u.key))
		u.key = ""
	}
}
func (u *upload) save(ctx context.Context, tx *sql.Tx, uid int64) (string, error) {
	// All quota checks and new reservations share a transaction-scoped lock.
	_, e := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(34172931)")
	if e != nil {
		return "", e
	}
	var all, own, rate int64
	e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(size),0),coalesce(sum(size) FILTER (WHERE owner_id=$1),0),count(*) FILTER(WHERE owner_id=$1 AND created_at>clock_timestamp()-interval '1 minute') FROM files", uid).Scan(&all, &own, &rate)
	if e != nil {
		return "", e
	}
	if rate >= 20 {
		return "", errMediaRate
	}
	size := int64(len(u.data))
	if own+size > accountLimit || all+size > totalLimit {
		return "", errMediaQuota
	}
	// Include any uncommitted orphan left by a crash. Never purge it here:
	// an uncertain commit must not destroy a potentially committed upload.
	entries, e := os.ReadDir(mediaRoot)
	if e != nil {
		return "", e
	}
	if len(entries) >= 80000 {
		return "", errMediaQuota
	}
	remaining := totalLimit - size
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || !blobKey.MatchString(entry.Name()) {
			return "", errors.New("unexpected storage entry")
		}
		remaining -= info.Size()
		if remaining < 0 {
			return "", errMediaQuota
		}
	}
	var random [32]byte
	if _, e = rand.Read(random[:]); e != nil {
		return "", e
	}
	key := hex.EncodeToString(random[:])
	_, e = tx.ExecContext(ctx, "INSERT INTO files(key,owner_id,name,mime,size,voice) VALUES($1,$2,$3,$4,$5,$6)", key, uid, u.name, u.mime, size, u.voice)
	if e != nil {
		return "", e
	}
	f, e := os.OpenFile(filepath.Join(mediaRoot, key), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	u.key = key
	if _, e = f.Write(u.data); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		var dir *os.File
		dir, e = os.Open(mediaRoot)
		if e == nil {
			e = dir.Sync()
			dir.Close()
		}
	}
	if e != nil {
		u.discard()
		return "", e
	}
	return key, nil
}
func storageError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, errMediaQuota):
		fail(w, 507, "Лимит хранилища исчерпан")
	case errors.Is(e, errMediaRate):
		fail(w, 429, "Слишком много загрузок за минуту")
	default:
		check(w, e)
	}
}
func (s *server) file(w http.ResponseWriter, r *http.Request, a session) {
	key := r.PathValue("key")
	if !blobKey.MatchString(key) {
		fail(w, 404, "Файл недоступен")
		return
	}
	visible, e := fileVisible(r.Context(), s.db, a.uid, key)
	if !check(w, e) {
		return
	}
	if !visible {
		fail(w, 403, "Файл недоступен")
		return
	}
	var name, typ string
	var size int64
	if !check(w, s.db.QueryRowContext(r.Context(), "SELECT name,mime,size FROM files WHERE key=$1", key).Scan(&name, &typ, &size)) {
		return
	}
	path := filepath.Join(mediaRoot, key)
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() != size {
		fail(w, 404, "Файл недоступен")
		return
	}
	f, e := os.Open(path)
	if e != nil {
		fail(w, 404, "Файл недоступен")
		return
	}
	defer f.Close()
	disposition := "attachment"
	if r.URL.Query().Get("download") != "1" && (strings.HasPrefix(typ, "image/") || strings.HasPrefix(typ, "audio/")) {
		disposition = "inline"
	} else {
		typ = "application/octet-stream"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, time.Time{}, f)
}
