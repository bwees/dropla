package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/repositories"
	"app/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const (
	password = "correcthorse"
	content  = "hello"
	index    = "<html>dropla</html>"
)

type instance struct {
	*gussettest.App
	t     *testing.T
	owner *gussettest.Client
}

// start runs the application with an administrator who is signed in.
func start(t *testing.T, change ...func(c *config.Config)) instance {
	t.Helper()
	a := gussettest.New(t, New, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		c.DatabaseDir, c.UploadDir = t.TempDir(), t.TempDir()
		for _, fn := range change {
			fn(c)
		}
	}})
	owner := a.Visitor()
	owner.Post[dtos.UserDto]("/auth/setup", dtos.CreateUserDto{Username: "ann", Password: password})
	return instance{App: a, t: t, owner: owner}
}

func (i instance) send(client *gussettest.Client, method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for n := 0; n < len(header); n += 2 {
		r.Header.Set(header[n], header[n+1])
	}
	return client.Send(r)
}

func (i instance) box() dtos.ShareDto {
	return i.owner.Post[dtos.ShareDto]("/shares/", dtos.CreateShareDto{Title: "Bids", Mode: models.ShareModeUploadBox})
}

func (i instance) upload(name, body string) dtos.CliUploadResultDto {
	i.t.Helper()
	token := i.owner.Post[dtos.AccessTokenCreatedDto]("/tokens/", dtos.CreateAccessTokenDto{Name: "cli"}).Token
	w := i.send(i.Visitor(), "PUT", "/api/cli/upload?name="+name, body, "Authorization", "Bearer "+token)
	if w.Code != http.StatusCreated {
		i.t.Fatalf("upload answers %d %s", w.Code, w.Body)
	}
	var out dtos.CliUploadResultDto
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		i.t.Fatal(err)
	}
	return out
}

func TestAFileFromTheShellReachesAVisitor(t *testing.T) {
	a := start(t)
	uploaded := a.upload("a.html", content)
	share := a.owner.Get[[]dtos.ShareDto]("/shares/", nil)[0]
	visitor := a.Visitor()

	if w := a.send(visitor, "GET", share.Files[0].DownloadPath, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the path of the owner answers %d to a visitor", w.Code)
	}

	w := a.send(visitor, "GET", share.Path+"/f/"+uploaded.FileID, "", "Range", "bytes=1-2")
	if w.Code != http.StatusPartialContent || w.Body.String() != content[1:3] {
		t.Errorf("a range answers %d %q", w.Code, w.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":                 "application/octet-stream",
		"Cross-Origin-Resource-Policy": "cross-origin",
	} {
		if got := w.Header().Get(header); got != want {
			t.Errorf("%s is %q, want %q", header, got, want)
		}
	}

	zip := a.send(visitor, "GET", share.Path+"/all.zip", "")
	if zip.Header().Get("Content-Length") != strconv.Itoa(zip.Body.Len()) {
		t.Errorf("the zip has %d bytes and announces %s", zip.Body.Len(), zip.Header().Get("Content-Length"))
	}
}

func TestATokenOfTheCommandLineIsNotASession(t *testing.T) {
	a := start(t)
	token := a.owner.Post[dtos.AccessTokenCreatedDto]("/tokens/", dtos.CreateAccessTokenDto{Name: "cli"}).Token
	a.Visitor().With("Authorization", "Bearer "+token).Fails("unauthorized", "GET", "/shares/", nil)
}

func TestOnlyAnAdministratorSeesUsers(t *testing.T) {
	a := start(t)
	a.owner.Post[dtos.UserDto]("/users/", dtos.CreateUserDto{Username: "bob", Password: password})
	bob := a.Visitor()
	bob.Post[dtos.UserDto]("/auth/login", dtos.LoginDto{Username: "bob", Password: password})
	bob.Fails("permission_missing", "GET", "/users/", nil)
	bob.Post[gusset.None]("/auth/logout", nil)
	bob.Fails("unauthorized", "GET", "/auth/me", nil)
}

// A resumable upload has no share until it is complete.
func TestAResumedUploadMakesAShare(t *testing.T) {
	a := start(t)
	const half = (len(content) + 1) / 2
	var metadata []string
	for name, value := range map[string]string{"filename": "a.txt", "newShareTitle": "Plans", "uploadSessionId": "s1"} {
		metadata = append(metadata, name+" "+base64.StdEncoding.EncodeToString([]byte(value)))
	}
	created := a.send(a.owner, "POST", "/api/uploads/", "", "Tus-Resumable", "1.0.0", "Upload-Length", strconv.Itoa(len(content)),
		"Upload-Metadata", strings.Join(metadata, ","))
	if created.Code != http.StatusCreated {
		t.Fatalf("the creation answers %d %s", created.Code, created.Body)
	}
	path := created.Header().Get("Location")

	for offset := 0; offset < len(content); offset += half {
		w := a.send(a.Visitor(), "PATCH", path, content[offset:min(offset+half, len(content))], "Tus-Resumable", "1.0.0",
			"Upload-Offset", strconv.Itoa(offset), "Content-Type", "application/offset+octet-stream")
		if w.Code != http.StatusNoContent {
			t.Fatalf("the part at %d answers %d %s", offset, w.Code, w.Body)
		}
	}

	var share dtos.ShareDto
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && share.TotalBytes == 0; time.Sleep(time.Millisecond) {
		if w := a.owner.Do("GET", "/upload-sessions/s1/share", nil); w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &share); err != nil {
				t.Fatal(err)
			}
		}
	}
	if share.Title != "Plans" || share.TotalBytes != int64(len(content)) {
		t.Errorf("the upload made the share %+v", share)
	}
}

func TestAFailedNotificationIsOnTheShare(t *testing.T) {
	a := start(t)
	box := a.box()
	target := "generic://127.0.0.1/hook"
	a.owner.Patch[dtos.ShareDto]("/shares/"+box.ID, dtos.UpdateShareDto{NotifyURL: &target, NotifyEnabled: new(true)})

	if w := a.send(a.Visitor(), "PUT", box.Path+"?name=bid.txt", content); w.Code != http.StatusCreated {
		t.Fatalf("the box answers %d %s", w.Code, w.Body)
	}

	if failed := a.GaveUp(); len(failed) != 1 || failed[0].Attempts != 1 {
		t.Errorf("the notification has these failures: %+v", failed)
	}
	if got := a.owner.Get[dtos.ShareDto]("/shares/"+box.ID, nil).NotifyLastError; !strings.Contains(got, "loopback") {
		t.Errorf("the share shows the error %q", got)
	}
}

func TestTheSweepRunsAtStartup(t *testing.T) {
	dir := t.TempDir()
	keep := func(c *config.Config) { c.DatabaseDir = dir }
	expired := func(client *gussettest.App) []models.Share {
		shares, err := client.Get[*repositories.SharesRepository]().SweepableShares(0)
		if err != nil {
			t.Fatal(err)
		}
		return shares
	}

	t.Run("first process", func(t *testing.T) {
		a := start(t, keep)
		past := time.Now().Add(-365 * 24 * time.Hour)
		if err := a.Get[*repositories.SharesRepository]().Update(a.box().ID, map[string]any{"expires_at": past}); err != nil {
			t.Fatal(err)
		}
		if len(expired(a.App)) != 1 {
			t.Fatal("the share is not expired")
		}
	})

	second := gussettest.New(t, New, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		keep(c)
		c.UploadDir = t.TempDir()
	}})
	second.Settle()
	if len(expired(second)) != 0 {
		t.Error("the share is still there after the start")
	}
}

func TestTheCookieIsSecureBehindEachProxy(t *testing.T) {
	a := start(t)
	proxied := a.Visitor().With("X-Forwarded-Proto", "https")
	for client, want := range map[*gussettest.Client]bool{a.Visitor(): false, proxied: true} {
		w := client.Do("POST", "/auth/login", dtos.LoginDto{Username: "ann", Password: password})
		if got := w.Result().Cookies()[0].Secure; got != want {
			t.Errorf("Secure is %v, want %v", got, want)
		}
	}
}

func TestAPageOfThePublicOriginCanChangeData(t *testing.T) {
	a := start(t, func(c *config.Config) { c.PublicBaseURL = "https://Drop.example.com:443/files" })
	login := `{"username":"ann","password":"` + password + `"}`
	for origin, want := range map[string]int{"https://drop.example.com": http.StatusOK, "https://evil.example.com": http.StatusForbidden} {
		w := a.send(a.Visitor(), "POST", "/api/auth/login", login, "Origin", origin, "Content-Type", "application/json")
		if w.Code != want {
			t.Errorf("a page of %s gets %d, want %d", origin, w.Code, want)
		}
	}
}

func TestAHealthCheckAndALinkPreviewGetThePage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	a := start(t, func(c *config.Config) { c.WebStaticPath = dir })
	for _, path := range []string{"/", a.box().Path} {
		if w := a.send(a.Visitor(), "GET", path, "", "Accept", "*/*"); w.Code != http.StatusOK || w.Body.String() != index {
			t.Errorf("%s answers %d %s", path, w.Code, w.Body)
		}
	}
}

func TestResetPasswordReadsStdin(t *testing.T) {
	a := start(t)
	stdin, stdout, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdout.WriteString("batterystaple\n"); err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() { os.Stdin = old })

	if out, err := a.Command("reset-password", "ann"); err != nil || out != "password reset for ann; all sessions signed out" {
		t.Errorf("the command writes %q, %v", out, err)
	}
	a.owner.Fails("unauthorized", "GET", "/auth/me", nil)
	if _, _, err := a.Get[*services.AuthService]().Login(dtos.LoginDto{Username: "ann", Password: "batterystaple"}); err != nil {
		t.Error(err)
	}
}
